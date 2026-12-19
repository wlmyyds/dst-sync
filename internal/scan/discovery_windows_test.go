package scan

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func makeGameDir(t *testing.T, dir string) {
	t.Helper()
	put(t, filepath.Join(dir, "version.txt"), "765780")
	put(t, filepath.Join(dir, "data", "databases", "scripts.zip"), "")
	put(t, filepath.Join(dir, "mods", "readme.txt"), "")
	put(t, filepath.Join(dir, "bin64", "dontstarve_steam_x64.exe"), "")
}

func makeServerInstall(t *testing.T, dir string) {
	t.Helper()
	put(t, filepath.Join(dir, "version.txt"), "768736")
	put(t, filepath.Join(dir, "data", "databases", "scripts.zip"), "")
	put(t, filepath.Join(dir, "mods", "dedicated_server_mods_setup.lua"), "")
	put(t, filepath.Join(dir, "ugc_mods", "content", "x"), "")
	put(t, filepath.Join(dir, "bin64", "dontstarve_dedicated_server_nullrenderer_x64.exe"), "")
}

func makeClusterDir(t *testing.T, dir string) {
	t.Helper()
	put(t, filepath.Join(dir, "cluster.ini"), "cluster_name = 测试\n")
	put(t, filepath.Join(dir, "Master", "server_log.txt"), "[00:00:00]: Starting Up\n")
}

func vdfPath(path string) string {
	return strings.ReplaceAll(path, `\`, `\\`)
}

func TestResolveGameFolder(t *testing.T) {
	base := t.TempDir()
	lib := filepath.Join(base, "Steam 库")
	apps := filepath.Join(lib, "steamapps")
	game := filepath.Join(apps, "common", "Don't Starve Together")
	makeGameDir(t, game)
	put(t, filepath.Join(apps, "appmanifest_322330.acf"), `"AppState" { "installdir" "Don't Starve Together" "LastUpdated" "200" }`)
	server := filepath.Join(apps, "common", "Don't Starve Together Dedicated Server")
	makeServerInstall(t, server)

	// 文件夹选择器可能返回游戏目录本身，也可能返回其上级目录或 mods 目录
	for _, in := range []string{
		game,
		filepath.Join(game, "mods"),
		filepath.Join(apps, "common"),
		apps,
		lib,
		filepath.Join(apps, "appmanifest_322330.acf"),
	} {
		got, err := ResolveGameDir(in)
		if err != nil || got != game {
			t.Errorf("ResolveGameDir(%q) = %q, %v", in, got, err)
		}
		var p Paths
		if err := p.UseGameDir(in); err != nil || p.Game != game || p.Workshop != filepath.Join(apps, "workshop", "content", "322330") {
			t.Errorf("UseGameDir(%q) = %+v, %v", in, p, err)
		}
	}
	if _, err := ResolveGameDir(server); err == nil {
		t.Error("专服目录不能当作客户端游戏目录")
	}
	if _, err := ResolveGameDir(t.TempDir()); err == nil {
		t.Error("普通目录不能当作游戏目录")
	}

	// 非 Steam 布局的复制目录只使用自身的 mods，不拼接相对工坊路径
	copied := filepath.Join(base, "复制 游戏")
	makeGameDir(t, copied)
	got, err := ResolveGameDir(copied)
	if err != nil || got != copied {
		t.Fatalf("复制目录 %q %v", got, err)
	}
	var p Paths
	if err := p.UseGameDir(copied); err != nil || p.Game != copied || p.Workshop != "" {
		t.Fatalf("复制目录 %+v %v", p, err)
	}
}

func TestResolveServerAndClusterFolders(t *testing.T) {
	base := t.TempDir()
	lib := filepath.Join(base, "SteamLibrary")
	apps := filepath.Join(lib, "steamapps")
	server := filepath.Join(apps, "common", "Don't Starve Together Dedicated Server")
	makeServerInstall(t, server)
	put(t, filepath.Join(apps, "appmanifest_343050.acf"), `"installdir" "Don't Starve Together Dedicated Server"`)
	game := filepath.Join(apps, "common", "Don't Starve Together")
	makeGameDir(t, game)
	for _, in := range []string{
		server,
		filepath.Join(server, "mods"),
		filepath.Join(server, "ugc_mods"),
		apps,
		lib,
		filepath.Join(apps, "appmanifest_343050.acf"),
	} {
		got, err := ResolveServerDir(in)
		if err != nil || got != server {
			t.Errorf("ResolveServerDir(%q) = %q, %v", in, got, err)
		}
	}
	var p Paths
	p.UGC = "旧缓存"
	if err := p.UseServerDir(server); err != nil || p.Server != server || p.UGC != "" {
		t.Fatalf("UseServerDir = %+v, %v", p, err)
	}
	if _, err := ResolveServerDir(game); err == nil {
		t.Error("客户端游戏目录不能当作专服目录")
	}
	if _, err := ResolveServerDir(t.TempDir()); err == nil {
		t.Error("普通目录不能当作专服目录")
	}

	clusterRoot := filepath.Join(base, "Klei")
	cluster := filepath.Join(clusterRoot, "Cluster_3")
	makeClusterDir(t, cluster)
	put(t, filepath.Join(cluster, "Caves", "server_log.txt"), "[00:00:00]: Starting Up\n")
	for _, in := range []string{
		cluster,
		filepath.Join(cluster, "cluster.ini"),
		filepath.Join(cluster, "Master"),
		filepath.Join(cluster, "Caves"),
		clusterRoot,
	} {
		got, err := ResolveClusterDir(in)
		if err != nil || got != cluster {
			t.Errorf("ResolveClusterDir(%q) = %q, %v", in, got, err)
		}
	}
	makeClusterDir(t, filepath.Join(clusterRoot, "Cluster_4"))
	if _, err := ResolveClusterDir(clusterRoot); err == nil {
		t.Error("包含多个存档的根目录必须要求进一步选择")
	}
	if _, err := ResolveClusterDir(t.TempDir()); err == nil {
		t.Error("普通目录不能当作服务器存档")
	}
}

func TestExpandLibrariesAndInstallSelection(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "Steam")
	oldLib := filepath.Join(base, "Lib Old")
	newLib := filepath.Join(base, "Lib New")
	put(t, filepath.Join(root, "steamapps", "libraryfolders.vdf"), `"libraryfolders"
{
	"0"
	{
		"path"		"`+vdfPath(newLib)+`"
		"apps"
		{
			"228980"		"298694656"
		}
	}
	"1"		"`+vdfPath(oldLib)+`"
	"contentid"		"123"
	"2"		"999999"
	"3"
	{
		"path"		"`+vdfPath(strings.ToUpper(newLib))+`"
	}
}`)
	libs := expandLibraries([]string{root})
	if len(libs) != 3 || libs[0] != root || libs[1] != newLib || libs[2] != oldLib {
		t.Fatalf("库解析结果 %v", libs)
	}
	if got := expandLibraries([]string{filepath.Join(base, "不存在")}); len(got) != 0 {
		t.Fatalf("无效根目录不应产生库 %v", got)
	}

	oldGame := filepath.Join(oldLib, "steamapps", "common", "Don't Starve Together")
	newGame := filepath.Join(newLib, "steamapps", "common", "DST 新版")
	makeGameDir(t, oldGame)
	makeGameDir(t, newGame)
	put(t, filepath.Join(oldLib, "steamapps", "appmanifest_322330.acf"), `"installdir" "Don't Starve Together" "LastUpdated" "100"`)
	put(t, filepath.Join(newLib, "steamapps", "appmanifest_322330.acf"), `"installdir" "DST 新版" "LastUpdated" "200"`)
	for _, order := range [][]string{{oldLib, newLib}, {newLib, oldLib}} {
		if got := findInstall(order, "322330"); got != newGame {
			t.Errorf("多库选择 %v", got)
		}
	}

	// 安装清单丢失时按默认目录名和可执行文件特征回退识别
	fallbackLib := filepath.Join(base, "Fallback")
	fallbackGame := filepath.Join(fallbackLib, "steamapps", "common", "Don't Starve Together")
	makeGameDir(t, fallbackGame)
	if got := findInstall([]string{fallbackLib}, "322330"); got != fallbackGame {
		t.Errorf("清单缺失回退 %v", got)
	}
}

func TestDriveFallbackLibraries(t *testing.T) {
	drive := t.TempDir()
	target := filepath.Join(drive, "Games", "SteamLib")
	put(t, filepath.Join(target, "steamapps", "appmanifest_322330.acf"), `"installdir" "Don't Starve Together"`)
	other := filepath.Join(drive, "SteamLibrary")
	put(t, filepath.Join(other, "steamapps", "appmanifest_343050.acf"), `"installdir" "Don't Starve Together Dedicated Server"`)
	hidden := filepath.Join(drive, "Windows", "Steam")
	put(t, filepath.Join(hidden, "steamapps", "appmanifest_322330.acf"), `"installdir" "x"`)

	got := scanDriveLibraries([]string{drive})
	if len(got) != 2 {
		t.Fatalf("兜底扫描结果 %v", got)
	}
	joined := strings.ToLower(strings.Join(got, "|"))
	if !strings.Contains(joined, strings.ToLower(target)) || !strings.Contains(joined, strings.ToLower(other)) || strings.Contains(joined, "windows") {
		t.Fatalf("兜底扫描范围错误 %v", got)
	}
	if roots := defaultSteamRoots([]string{drive}); len(roots) != 1 || roots[0] != other {
		t.Fatalf("默认位置识别 %v", roots)
	}
}

func TestPanelConfigAndLatestCluster(t *testing.T) {
	base := t.TempDir()
	docs := filepath.Join(base, "Docs")
	cluster := filepath.Join(docs, "Cluster_9")
	makeClusterDir(t, cluster)
	server := filepath.Join(base, "专服")
	makeServerInstall(t, server)
	ugc := filepath.Join(base, "ugc")
	if err := os.MkdirAll(ugc, 0700); err != nil {
		t.Fatal(err)
	}
	cfg := filepath.Join(base, "dst_config")
	put(t, cfg, "force_install_dir="+server+"\nugc_directory="+ugc+"\ncluster=Cluster_9\n")
	info := readPanel(cfg, docs)
	if info.cluster != cluster || info.server != server || info.ugc != ugc || info.root != docs {
		t.Fatalf("面板配置解析 %+v", info)
	}

	// 面板配置指向不存在的位置时忽略，不把坏路径带入扫描
	broken := filepath.Join(base, "broken_config")
	put(t, broken, "force_install_dir="+filepath.Join(base, "无")+"\nugc_directory="+filepath.Join(base, "无")+"\ncluster=../越界\n")
	if v := readPanel(broken, docs); v.cluster != "" || v.server != "" || v.ugc != "" || v.root != docs {
		t.Fatalf("无效面板字段未忽略 %+v", v)
	}

	root := filepath.Join(base, "clusters")
	older := filepath.Join(root, "Cluster_1")
	newer := filepath.Join(root, "Cluster_2")
	makeClusterDir(t, older)
	makeClusterDir(t, newer)
	past := time.Now().Add(-time.Hour)
	if err := os.Chtimes(filepath.Join(older, "Master", "server_log.txt"), past, past); err != nil {
		t.Fatal(err)
	}
	if got := latestCluster(root); got != newer {
		t.Fatalf("多存档应选择最近日志 %q", got)
	}
	if got := latestCluster(filepath.Join(base, "空")); got != "" {
		t.Fatalf("空目录 %q", got)
	}
}
