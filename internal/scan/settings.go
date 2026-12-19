package scan

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// Settings 只保存用户明确选择过的本机位置和上次使用的模式
// 自动识别结果每次启动重新计算，不写入配置文件
type Settings struct {
	Mode    string `json:"mode,omitempty"`
	Game    string `json:"game,omitempty"`
	Cluster string `json:"cluster,omitempty"`
	Server  string `json:"server,omitempty"`
}

func settingsPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil || dir == "" {
		home, e := os.UserHomeDir()
		if e != nil || home == "" {
			return "", errors.New("无法定位用户配置目录")
		}
		dir = filepath.Join(home, ".config")
	}
	return filepath.Join(dir, "dst-sync", "settings.json"), nil
}

func (s Settings) clean() Settings {
	if s.Mode != "host" && s.Mode != "player" {
		s.Mode = ""
	}
	trim := func(v string) string {
		v = strings.TrimSpace(v)
		if v == "" || strings.ContainsRune(v, 0) || !filepath.IsAbs(v) {
			return ""
		}
		return filepath.Clean(v)
	}
	s.Game, s.Cluster, s.Server = trim(s.Game), trim(s.Cluster), trim(s.Server)
	return s
}

// LoadSettings 读取失败或内容损坏时返回空设置，不影响自动识别
func LoadSettings() Settings {
	path, err := settingsPath()
	if err != nil {
		return Settings{}
	}
	src, err := file(path, 64<<10)
	if err != nil {
		return Settings{}
	}
	var s Settings
	if json.Unmarshal([]byte(src), &s) != nil {
		return Settings{}
	}
	return s.clean()
}

// SaveSettings 先写临时文件再替换，避免写入中断留下半份配置
func SaveSettings(s Settings) error {
	path, err := settingsPath()
	if err != nil {
		return err
	}
	if err = os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s.clean(), "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err = os.WriteFile(tmp, data, 0600); err != nil {
		return err
	}
	if err = os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

// Apply 在自动识别结果上覆盖仍然有效的手动选择，失效路径自动回退到自动结果
func (s Settings) Apply(p Paths) Paths {
	s = s.clean()
	if s.Cluster != "" {
		if dir, err := ResolveClusterDir(s.Cluster); err == nil {
			p.Cluster = dir
		}
	}
	if s.Server != "" {
		if dir, err := ResolveServerDir(s.Server); err == nil {
			// 手动专服与自动发现不同时，丢弃旧专服附带的 UGC 路径
			if !strings.EqualFold(filepath.Clean(p.Server), dir) {
				p.UGC = ""
			}
			p.Server = dir
		}
	}
	if s.Game != "" {
		if dir, err := ResolveGameDir(s.Game); err == nil {
			p.SetGame(dir)
		}
	}
	return p
}
