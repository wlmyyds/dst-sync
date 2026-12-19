package ui

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"dst-sync/internal/diagnose"
	"dst-sync/internal/scan"
	"dst-sync/internal/snapshot"
)

// 直接检验桌面应用收到后台扫描结果后的状态，测试不写入剪贴板和游戏目录。
func waitResult(t *testing.T, a *app) {
	t.Helper()
	select {
	case r := <-a.results:
		a.apply(r)
	case <-time.After(5 * time.Second):
		t.Fatal("检查结果未及时返回")
	}
}

func TestAutomaticRecheck(t *testing.T) {
	home := t.TempDir()
	put := func(name string, data []byte) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(name), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	src := filepath.Join(home, "朋友清单.json")
	a := app{results: make(chan result, 8), host: scan.Report{Name: "私人房间"}}
	list := snapshot.Snapshot{Schema: 1, App: "322330", Basis: "live", Started: "2026-12-10T00:00:00Z", Build: "765779", Mods: []snapshot.Mod{{ID: "42", Version: "1"}}}
	if err := scan.WriteList(src, list); err != nil {
		t.Fatal(err)
	}
	a.openFile(src)
	waitResult(t, &a)
	if !a.player || a.source != src || len(a.input.Mods) != 1 || a.guest.Name != "" {
		t.Fatal("未选择游戏位置前应保留清单")
	}
	apps := filepath.Join(home, "steamapps")
	path := filepath.Join(apps, "appmanifest_322330.acf")
	put(path, []byte(`"installdir" "测试 游戏"`))
	put(filepath.Join(apps, "common", "测试 游戏", "version.txt"), []byte("765779"))
	a.openFile(path)
	waitResult(t, &a)
	if a.guest.Issues != 1 || a.guest.Label != "离线对照" || a.guest.Rows[0].Status != "未找到" {
		t.Fatalf("未显示缺失 %+v", a.guest)
	}
	a.activate("watch")
	waitResult(t, &a)
	if !a.watching || a.polling {
		t.Fatal("复查开关未正确更新")
	}
	put(filepath.Join(a.paths.Workshop, "42", "modinfo.lua"), []byte("version='1'"))
	a.proc(0, 0x113, recheckTimer, 0)
	waitResult(t, &a)
	if a.guest.Issues != 0 || a.lastChecked == "" {
		t.Fatal("下载后未更新")
	}
	put(src, []byte("{"))
	a.recheck()
	waitResult(t, &a)
	if a.stale == "" || a.input.Mods[0].Version != "1" || !strings.Contains(a.reportText(), "上一次") {
		t.Fatal("损坏清单不应覆盖上份结果")
	}
	list.Mods[0].Version = "2"
	b, err := snapshot.Encode(list)
	if err != nil {
		t.Fatal(err)
	}
	put(src, b)
	a.recheck()
	waitResult(t, &a)
	if a.stale != "" || a.guest.Issues != 1 || a.guest.Rows[0].Left != "2" || a.guest.Rows[0].Right != "1" {
		t.Fatal("清单恢复后未复查")
	}
	a.activate("row0")
	a.recheck()
	if a.polling || a.modal != "detail" {
		t.Fatal("查看详情期间应暂停复查")
	}
	a.activate("dismiss")
	a.recheck()
	r := <-a.results
	a.activate("host")
	a.apply(r)
	if a.watching || a.player || a.polling || a.current().Name != "私人房间" {
		t.Fatal("过期结果覆盖了房主界面")
	}
	a.activate("player")
	a.openFile(filepath.Join(home, "损坏.json"))
	waitResult(t, &a)
	if !a.bad || a.source != src || a.input.Mods[0].Version != "2" {
		t.Fatal("无效导入覆盖了旧清单")
	}
	if s := a.reportText(); strings.Contains(s, "私人房间") || strings.Contains(s, home) || !strings.Contains(s, "42  版本不同") {
		t.Fatal(s)
	}
}

func TestDesktopActions(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer startup()()
	if err := kernel.NewProc("RtlMoveMemory").Find(); err != nil {
		t.Fatal(err)
	}
	a := app{host: scan.Report{Name: "测试", Required: 1, Issues: 1}}
	a.initCanvas(1)
	defer a.dispose()
	for i := range 7 {
		a.host.Rows = append(a.host.Rows, scan.Row{ID: string(rune('1' + i)), Name: "测试", Role: "服务端", Status: "一致"})
	}
	a.host.Rows[6] = scan.Row{ID: "7", Name: "中文 ABC", Role: "联机必需", Warning: true, Status: "版本不同"}
	click := func(id string) {
		t.Helper()
		a.paint()
		for _, it := range a.actions {
			if it.id == id {
				hit := a.target(it.x+it.w/2, it.y+it.h/2)
				if hit != id {
					t.Fatalf("%s 命中 %s", id, hit)
				}
				a.activate(hit)
				return
			}
		}
		t.Fatalf("按钮 %s 不存在", id)
	}
	click("next")
	click("row6")
	if a.row.ID != "7" || a.modal != "detail" {
		t.Fatal("详情选择错误")
	}
	a.paint()
	if a.target(410, 30) != "" {
		t.Fatal("弹层后面仍能点击")
	}
	a.key(27)
	click("filter2")
	if a.page != 0 || len(a.filtered()) != 1 || a.filtered()[0] != 6 {
		t.Fatal("差异筛选错误")
	}
	click("filter1")
	click("search")
	for _, c := range "中文 abc" {
		a.proc(0, 0x102, uintptr(c), 0)
	}
	if len(a.filtered()) != 1 {
		t.Fatal("名称搜索失败")
	}
	a.key(8)
	if a.query != "中文 ab" {
		t.Fatal(a.query)
	}
	click("clear")
	click("filter0")
	click("paths")
	click("dismiss")
	click("player")
	click("host")
	if a.player || a.filter != 0 || a.query != "" || a.modal != "" {
		t.Fatal("角色切换未清理界面状态")
	}
	a.logs = []diagnose.Attempt{{Code: "download"}, {Code: "passed"}}
	a.modal = "log"
	a.logIndex = 1
	click("logprev")
	if a.attempt().Code != "download" {
		t.Error("上次诊断未切换")
	}
	click("lognext")
	if a.attempt().Code != "passed" {
		t.Error("最新诊断未切换")
	}
}

func TestManualServerChoice(t *testing.T) {
	a := app{player: true, results: make(chan result, 8)}
	a.activate("host")
	waitResult(t, &a)
	if a.player || a.host.Name != "" || !a.bad {
		t.Fatal("手选房主模式时必须允许选择存档")
	}
}

// 模拟其他电脑：没有本地存档，先导入清单，再选择游戏文件夹并记住位置
func TestFolderSelectionRemembered(t *testing.T) {
	home := t.TempDir()
	put := func(name, data string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(name), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	src := filepath.Join(home, "房主清单.json")
	list := snapshot.Snapshot{Schema: 1, App: "322330", Basis: "lastSession", Started: "2026-12-10T12:00:00Z", Build: "765779", Mods: []snapshot.Mod{{ID: "42", Version: "1"}}}
	if err := scan.WriteList(src, list); err != nil {
		t.Fatal(err)
	}
	var saved []scan.Settings
	a := app{results: make(chan result, 8)}
	a.store = func(s scan.Settings) error {
		saved = append(saved, s)
		return nil
	}
	a.openFile(src)
	waitResult(t, &a)
	if !a.player || a.paths.Game != "" || a.input.Mods == nil || a.guest.Name != "" {
		t.Fatal("未识别游戏前应先保留导入的清单")
	}

	lib := filepath.Join(home, "Steam 游戏库")
	apps := filepath.Join(lib, "steamapps")
	game := filepath.Join(apps, "common", "Don't Starve Together")
	put(filepath.Join(game, "version.txt"), "765779")
	put(filepath.Join(game, "data", "scripts.zip"), "")
	put(filepath.Join(game, "mods", "readme.txt"), "")
	put(filepath.Join(game, "bin64", "dontstarve_steam_x64.exe"), "")
	put(filepath.Join(apps, "workshop", "content", "322330", "42", "modinfo.lua"), "version='1' all_clients_require_mod=true")

	// 拖入游戏文件夹后立即核对并记住路径
	a.openFile(game)
	waitResult(t, &a)
	if a.guest.Name == "" || len(a.guest.Rows) != 1 || a.guest.Rows[0].Status != "一致" || a.guest.Issues != 0 {
		t.Fatalf("选择游戏文件夹后未完成核对 %+v", a.guest)
	}
	if a.paths.Game != game || a.paths.Workshop != filepath.Join(apps, "workshop", "content", "322330") {
		t.Fatalf("游戏或工坊路径错误 %+v", a.paths)
	}
	if len(saved) != 1 || saved[0].Game != game {
		t.Fatalf("未记住游戏路径 %+v", saved)
	}

	// 选择无效文件夹不清空已有结果和已记住的位置
	wrong := filepath.Join(home, "不是游戏")
	if err := os.MkdirAll(wrong, 0700); err != nil {
		t.Fatal(err)
	}
	a.modal = "paths"
	a.openFile(wrong)
	if a.modal != "" || !a.bad || a.paths.Game != game || a.settings.Game != game || len(saved) != 1 {
		t.Fatalf("无效目录改变了现有状态 modal=%q bad=%v paths=%+v saved=%v", a.modal, a.bad, a.paths, saved)
	}

	// 下一次启动只带记住的路径，自动发现结果应被有效的手动选择覆盖
	b := app{results: make(chan result, 8), settings: saved[0], player: true}
	b.settings.Mode = "player"
	b.start(true, src)
	waitResult(t, &b)
	if b.guest.Name == "" || b.paths.Game != game || len(b.guest.Rows) != 1 || b.guest.Rows[0].Status != "一致" {
		t.Fatalf("重启后未沿用手动选择的游戏路径 %+v %+v", b.paths, b.guest)
	}
}

func TestModeChoicePersisted(t *testing.T) {
	var saved []scan.Settings
	a := app{results: make(chan result, 8)}
	a.store = func(s scan.Settings) error {
		saved = append(saved, s)
		return nil
	}
	a.player = true
	a.activate("player")
	if len(saved) != 1 || saved[0].Mode != "player" {
		t.Fatalf("点击当前模式也应记住 %+v", saved)
	}
	a.activate("host")
	waitResult(t, &a)
	if a.player || len(saved) != 2 || saved[1].Mode != "host" || saved[1].Cluster != "" {
		t.Fatalf("切换房主模式未记住 %+v", saved)
	}
}

// 房主手动选择存档和专服文件夹后立即重新扫描并记住位置
func TestHostFolderSelection(t *testing.T) {
	base := t.TempDir()
	put := func(name, data string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(name), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	cluster := filepath.Join(base, "Cluster_7")
	put(filepath.Join(cluster, "cluster.ini"), "cluster_name = 朋友的服务器\n")
	put(filepath.Join(cluster, "Master", "modoverrides.lua"), `return {["workshop-9"]={enabled=true}}`)
	put(filepath.Join(cluster, "Master", "server_log.txt"), `[00:00:00]: Starting Up
[00:00:00]: Version: 765779
[00:00:00]: Current time: Thu Dec 10 19:54:11 2026
[00:00:01]: Loading mod: workshop-9 (新式) Version:1
[00:00:02]: Sim paused
[00:00:03]: Shutting down
`)
	server := filepath.Join(base, "专服")
	put(filepath.Join(server, "version.txt"), "765779")
	put(filepath.Join(server, "mods", "dedicated_server_mods_setup.lua"), "")
	put(filepath.Join(server, "ugc_mods", "Cluster_7", "Master", "content", "322330", "9", "modinfo.lua"), "version='1' all_clients_require_mod=true")

	var saved []scan.Settings
	a := app{results: make(chan result, 8)}
	a.store = func(s scan.Settings) error {
		saved = append(saved, s)
		return nil
	}
	a.selectCluster(cluster)
	waitResult(t, &a)
	if a.paths.Cluster != cluster || a.settings.Cluster != cluster || len(saved) != 1 || saved[0].Cluster != cluster {
		t.Fatalf("未记住存档目录 %+v %+v", a.paths, saved)
	}
	a.selectServer(server)
	waitResult(t, &a)
	if a.host.Name != "朋友的服务器" || a.host.Block != "" || a.host.Required != 1 || a.host.Issues != 0 {
		t.Fatalf("选择专服文件夹后核对失败 %+v", a.host)
	}
	if a.paths.Server != server || a.settings.Server != server || len(saved) != 2 || saved[1].Server != server || saved[1].Cluster != cluster {
		t.Fatalf("未记住专服目录 %+v %+v", a.paths, saved)
	}
}

func TestPathsModalByMode(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer startup()()
	a := app{player: true}
	a.initCanvas(1)
	defer a.dispose()
	has := func(id string) bool {
		for _, h := range a.actions {
			if h.id == id && a.target(h.x+h.w/2, h.y+h.h/2) == id {
				return true
			}
		}
		return false
	}
	a.paths.Game = `C:\SteamLibrary\steamapps\common\Don't Starve Together`
	a.modal = "paths"
	a.paint()
	if !has("gamePath") || has("cluster") || has("serverPath") {
		t.Fatal("玩家模式只应显示游戏位置")
	}
	a.paths.Game = ""
	a.modal = ""
	a.input = snapshot.Snapshot{Schema: 1, App: "322330", Basis: "lastSession", Started: "2026-12-10T12:00:00Z", Build: "765779", Mods: []snapshot.Mod{{ID: "42", Version: "1"}}}
	a.guest = scan.Report{List: a.input}
	a.paint()
	if !has("gamePath") || !has("import") {
		t.Fatal("未识别游戏时应提供选择游戏目录入口")
	}
	a.modal = "paths"
	a.paint()
	if !has("gamePath") || !has("dismiss") {
		t.Fatal("玩家位置弹层缺少操作按钮")
	}
}
