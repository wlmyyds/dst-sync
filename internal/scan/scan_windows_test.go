package scan

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"dst-sync/internal/snapshot"
)

func TestStaticLua(t *testing.T) {
	i := parseInfo(`--[=[ version='伪造' ]=]
 name="测试" version='1.4' all_clients_require_mod=true
 configuration_options={{name="嵌套",version="2"}}
 -- client_only_mod=true`)
	if i != (info{"测试", "1.4", "联机必需"}) {
		t.Fatal(i)
	}
	for _, expr := range []string{
		"version='1' .. get()", "version=get()", "version='1' version=build()",
		"version='2' version='3'", "if debug then version='2' end", "local version='1'", "x.version='2'",
	} {
		if parseInfo(expr).Version != "" {
			t.Errorf("误收动态声明 %q", expr)
		}
	}
	if parseInfo("client_only_mod=true all_clients_require_mod=true").Role != "" {
		t.Fatal("冲突范围不能确定")
	}
	config := `return {-- ["workshop-7"]={enabled=true}
 ["workshop-9"]={configuration_options={{enabled=false}}, enabled=true},
 ['workshop-8']={enabled=false}};`
	if mods, ok := enabled(config); !ok || len(mods) != 1 || !mods["9"] {
		t.Fatal(mods, ok)
	}
	for _, bad := range []string{
		"return {", "return {} other()", "return {extra={enabled=true}}",
		`return {["workshop-1"]={enabled=true or false}}`,
		`return {["workshop-1"]={enabled="true"}}`,
		`return {["workshop-1"]={enabled=true,enabled=false}}`,
		`return {["workshop-1"]={enabled=false},["workshop-1"]={enabled=true}}`,
	} {
		if _, ok := enabled(bad); ok {
			t.Errorf("误收不明确配置 %q", bad)
		}
	}
}

func put(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
}

const config = `return {["workshop-10"]={enabled=true},["workshop-9"]={enabled=true},["workshop-8"]={enabled=true}}`
const worldLog = `[00:00:00]: Starting Up
[00:00:00]: Version: 765779
[00:00:00]: Current time: Thu Dec 10 19:54:11 2026
[00:00:01]: Loading mod: workshop-8 (仅服务端) Version:2
[00:00:01]: Loading mod: workshop-9 (新式) Version:1
[00:00:01]: Loading mod: workshop-10 (旧式) Version:1
[00:00:02]: Sim paused
[00:00:03]: Shutting down`

func shard(t *testing.T, p Paths, name, log, conf string) {
	t.Helper()
	root := filepath.Join(p.Cluster, name)
	put(t, filepath.Join(root, "server_log.txt"), log)
	put(t, filepath.Join(root, "modoverrides.lua"), conf)
	put(t, filepath.Join(p.UGC, filepath.Base(p.Cluster), name, "content", "322330", "9", "modinfo.lua"), "version='1' all_clients_require_mod=true")
}

func TestServerAndExport(t *testing.T) {
	base := t.TempDir()
	p := Paths{Cluster: filepath.Join(base, "存档 空格"), Server: filepath.Join(base, "Don't Starve"), UGC: filepath.Join(base, "缓存")}
	put(t, filepath.Join(p.Cluster, "cluster.ini"), "cluster_name = 私有名字\ncluster_password = 口令")
	put(t, filepath.Join(p.Server, "mods", "workshop-10", "modinfo.lua"), "version='1' all_clients_require_mod=true")
	put(t, filepath.Join(p.Server, "mods", "workshop-8", "modinfo.lua"), "version='2' all_clients_require_mod=false")
	shard(t, p, "Master", worldLog, config)
	ctx := context.Background()
	r, err := Server(ctx, p)
	if err != nil || r.Block != "" || len(r.Rows) != 3 || r.Required != 2 || r.List.Mods[0].ID != "9" || r.List.Mods[1].ID != "10" || r.List.Basis != "lastSession" {
		t.Fatalf("%+v %v", r, err)
	}
	path := filepath.Join(base, "清单.json")
	if err = WriteList(path, r.List); err != nil {
		t.Fatal(err)
	}
	r.List.Build = "1"
	if WriteList(path, r.List) == nil || WriteList(path+".txt", r.List) == nil {
		t.Fatal("不得覆盖文件或写入其他扩展名")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{base, "私有名字", "口令", "仅服务端", "workshop-", "配置"} {
		if strings.Contains(string(b), s) {
			t.Fatalf("清单含多余字段 %s", s)
		}
	}
	if x, err := snapshot.Read(path); err != nil || x.Build != "765779" {
		t.Fatal("旧文件被修改")
	}
	shard(t, p, "Caves", worldLog, config+"\n-- 另一份配置")
	r, err = Server(ctx, p)
	if err != nil || !r.ConfigDiff || r.Block != "" {
		t.Fatalf("应提示配置文本不同 %+v %v", r, err)
	}
	for _, log := range []string{
		strings.Replace(worldLog, "(旧式) Version:1", "(旧式) Version:2", 1),
		strings.Replace(worldLog, "19:54", "18:00", 1),
		strings.Replace(worldLog, "Sim paused", "", 1),
		strings.Replace(worldLog, "765779", "765780", 1),
	} {
		shard(t, p, "Caves", log, config)
		r, err = Server(ctx, p)
		if err != nil || r.Block == "" {
			t.Fatalf("不完整或冲突时仍可导出 %+v %v", r, err)
		}
	}
	orig, _ := os.ReadFile(filepath.Join(p.Cluster, "Master", "server_log.txt"))
	if string(orig) != worldLog {
		t.Fatal("扫描改动了日志")
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := Server(canceled, p); err != context.Canceled {
		t.Fatal("未取消")
	}
}

func TestPlayerAndDiscovery(t *testing.T) {
	apps := filepath.Join(t.TempDir(), "游戏 库", "steamapps")
	game := filepath.Join(apps, "common", "Don't Starve")
	manifest := filepath.Join(apps, "appmanifest_322330.acf")
	put(t, manifest, `"installdir" "Don't Starve"`)
	put(t, filepath.Join(game, "version.txt"), "765780")
	var p Paths
	if !p.ChooseManifest(manifest) || p.Game != game || p.Workshop != filepath.Join(apps, "workshop", "content", "322330") {
		t.Fatal(p)
	}
	x := snapshot.Snapshot{Build: "765779", Mods: []snapshot.Mod{{ID: "9", Version: "1.0"}}}
	old := filepath.Join(game, "mods", "workshop-9", "modinfo.lua")
	now := filepath.Join(p.Workshop, "9", "modinfo.lua")
	check := func(want string) {
		t.Helper()
		r, e := Player(context.Background(), p, x)
		if e != nil || r.Block == "" || len(r.Rows) != 1 || r.Rows[0].Status != want {
			t.Fatalf("期望 %s 得到 %+v %v", want, r, e)
		}
	}
	put(t, filepath.Join(filepath.Dir(now), "a_legacy.bin"), "")
	check("未找到")
	put(t, old, "version = get()")
	check("待核对")
	put(t, old, "version = '0.9'")
	check("版本不同")
	put(t, old, "version = '1.0'")
	check("一致")
	x.Mods[0].Hash = strings.Repeat("a", 64)
	check("待验文件")
	put(t, now, "version = '1.0'")
	check("重复目录")
}

func TestBackupHistory(t *testing.T) {
	dir := t.TempDir()
	write := func(name, s string) { put(t, filepath.Join(dir, "backup", "client_log", name), s) }
	write("client_log_2026-11-01-23-00-01.txt", "SERVER_MODS_WORKSHOP_FAILURE")
	write("client_log_2026-11-01-23-00-02.txt", "We now have the required mods")
	write("client_log_2026-11-01-23-00-03.txt", "SERVER_MODS_WORKSHOP_ACCESS_DENIED")
	write("其他.txt", "SERVER_MODS_NOT_ON_WORKSHOP")
	h, partial := PastErrors(context.Background(), dir)
	if partial || len(h) != 2 || h[0].Code != "download" || h[1].Code != "denied" {
		t.Fatal(h, partial)
	}
}
