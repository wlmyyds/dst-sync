package scan

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSettingsRoundTrip(t *testing.T) {
	t.Setenv("AppData", t.TempDir())
	if got := LoadSettings(); got != (Settings{}) {
		t.Fatalf("初始配置应为空 %+v", got)
	}
	want := Settings{Mode: "player", Game: `D:\Games\DST`, Cluster: `E:\存档\Cluster_1`, Server: `D:\Server`}
	if err := SaveSettings(want); err != nil {
		t.Fatal(err)
	}
	if got := LoadSettings(); got != want {
		t.Fatalf("配置往返 %+v", got)
	}
	path, err := settingsPath()
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		t.Fatalf("配置文件未写入 %v %v", info, err)
	}

	// 配置文件损坏时返回空设置，不影响自动识别
	if err := os.WriteFile(path, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	if got := LoadSettings(); got != (Settings{}) {
		t.Fatalf("损坏配置 %+v", got)
	}
	// 相对路径、空字段和未知模式在读取时清理
	if err := os.WriteFile(path, []byte(`{"mode":"x","game":"relative\\path","cluster":"  ","server":"C:\\Server"}`), 0600); err != nil {
		t.Fatal(err)
	}
	got := LoadSettings()
	if got.Mode != "" || got.Game != "" || got.Cluster != "" || got.Server != `C:\Server` {
		t.Fatalf("配置清理 %+v", got)
	}
}

func TestSettingsApply(t *testing.T) {
	base := t.TempDir()
	oldLib := filepath.Join(base, "旧库")
	oldApps := filepath.Join(oldLib, "steamapps")
	oldGame := filepath.Join(oldApps, "common", "Don't Starve Together")
	makeGameDir(t, oldGame)
	oldCluster := filepath.Join(base, "旧存档", "Cluster_1")
	makeClusterDir(t, oldCluster)
	oldServer := filepath.Join(oldApps, "common", "Don't Starve Together Dedicated Server")
	makeServerInstall(t, oldServer)

	auto := Paths{}
	auto.SetGame(oldGame)
	auto.Cluster = oldCluster
	auto.Server = oldServer
	auto.UGC = filepath.Join(oldServer, "ugc_mods")

	manualGame := filepath.Join(base, "手动 游戏")
	makeGameDir(t, manualGame)
	manualCluster := filepath.Join(base, "新存档", "Cluster_2")
	makeClusterDir(t, manualCluster)
	newLib := filepath.Join(base, "新库")
	manualServer := filepath.Join(newLib, "steamapps", "common", "Don't Starve Together Dedicated Server")
	makeServerInstall(t, manualServer)

	s := Settings{Mode: "player", Game: manualGame, Cluster: manualCluster, Server: manualServer}
	got := s.Apply(auto)
	if got.Game != manualGame || got.Workshop != "" || got.Cluster != manualCluster || got.Server != manualServer || got.UGC != "" {
		t.Fatalf("手动选择未覆盖自动结果 %+v", got)
	}

	// 手动位置失效时保留自动识别结果
	broken := Settings{
		Game:    filepath.Join(base, "不存在"),
		Cluster: filepath.Join(base, "不存在"),
		Server:  filepath.Join(base, "不存在"),
	}.Apply(auto)
	if broken != auto {
		t.Fatalf("失效路径不应破坏自动结果 %+v", broken)
	}

	// 手动专服与自动发现相同则保留面板配置的自定义 UGC 路径
	same := Settings{Server: oldServer}.Apply(auto)
	if same.Server != oldServer || same.UGC != auto.UGC {
		t.Fatalf("同专服不应清空 UGC %+v", same)
	}
}
