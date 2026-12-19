// Package diagnose 将加载记录与单次联机尝试分开，避免把临时缺失判成最终失败。
package diagnose

import (
	"regexp"
	"strings"
	"time"
)

type Entry struct{ ID, Name, Version string }
type World struct {
	Build, Started            string
	Mods                      map[string]Entry
	Conflict, Stopped, Loaded bool
}

var (
	loading  = regexp.MustCompile(`Loading mod: workshop-([0-9]+) \((.*)\) Version:(.+)$`)
	build    = regexp.MustCompile(`^\[\d\d:\d\d:\d\d\]: Version: ([0-9]+)\s*$`)
	stamp    = regexp.MustCompile(`Current time: (.+)`)
	conflict = regexp.MustCompile(`The server's version of (.*?) does not match the version on the Steam Workshop\. Server version: (.*?) Workshop version:\s*(.*)$`)
	missing  = regexp.MustCompile(`Failed to find mod workshop-(\d+) v:(.*)$`)
)

func Norm(s string) string { return strings.ToLower(strings.TrimSpace(s)) }
func ParseWorld(data string) World {
	w := World{Mods: map[string]Entry{}}
	for line := range strings.SplitSeq(data, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasSuffix(line, "]: Starting Up") {
			w = World{Mods: map[string]Entry{}}
		}
		if m := build.FindStringSubmatch(line); m != nil {
			w.Build = m[1]
		}
		if m := stamp.FindStringSubmatch(line); m != nil {
			if t, e := time.ParseInLocation(time.ANSIC, strings.Join(strings.Fields(m[1]), " "), time.Local); e == nil {
				w.Started = t.Format(time.RFC3339)
			}
		}
		if m := loading.FindStringSubmatch(line); m != nil {
			entry := Entry{m[1], strings.TrimSpace(m[2]), strings.TrimSpace(m[3])}
			if old, ok := w.Mods[m[1]]; ok && old.Version != entry.Version {
				w.Conflict = true
			}
			w.Mods[m[1]] = entry
		}
		if strings.HasSuffix(line, "]: Shutting down") {
			w.Stopped = true
		}
		if strings.HasSuffix(line, "]: Sim paused") || strings.HasSuffix(line, "]: Sim unpaused") || strings.Contains(line, "]: Server registered") {
			w.Loaded = true
		}
	}
	return w
}

type Attempt struct {
	File                                         string
	Code, Title, Advice, Mod, ID, Server, Client string
	Line, Count                                  int
}

func boundary(line string) bool {
	return strings.Contains(line, "[Connect] Server name:") || strings.Contains(line, "DownloadMods and temp disable") || strings.Contains(line, "[Connect] Joining server from ping")
}
func ParseAttempt(data string) Attempt {
	var a Attempt
	var needed []Entry
	active := map[string]bool{}
	set := func(code, title, help string, i int) { a.Code = code; a.Title = title; a.Advice = help; a.Line = i }
	i := -1
	for raw := range strings.SplitSeq(data, "\n") {
		i++
		line := strings.TrimSpace(raw)
		if boundary(line) {
			a = Attempt{}
			needed = nil
			clear(active)
		}
		if m := missing.FindStringSubmatch(line); m != nil {
			needed = append(needed, Entry{ID: m[1], Version: strings.TrimSpace(m[2])})
			set("pending", "等待下载结果", "仅看到临时缺失，尚无最终校验结果。", i+1)
		}
		if m := conflict.FindStringSubmatch(line); m != nil {
			a.Mod = strings.TrimSpace(m[1])
			a.Server = strings.TrimSpace(m[2])
			a.Client = strings.TrimSpace(m[3])
			a.ID = ""
			count := 0
			for _, x := range needed {
				if x.Version == a.Server && a.ID != x.ID {
					a.ID = x.ID
					count++
				}
			}
			if count != 1 {
				a.ID = ""
			}
			set("version", "模组版本冲突", "请房主复查两世界的加载版本，玩家复查本机工坊下载。", i+1)
			if a.Client == "" || a.Server == "" {
				set("unknown", "版本信息不完整", "检查工坊下载状态和旧式模组的解包目录。", i+1)
			}
		}
		switch {
		case strings.Contains(line, "SERVER_MODS_WORKSHOP_VERSION_MISMATCH"):
			if a.Code != "version" && a.Code != "unknown" {
				set("version", "模组版本冲突", "缺少具体版本对，请检查同一次进服的完整日志。", i+1)
			}
		case strings.Contains(line, "SERVER_MODS_WORKSHOP_ACCESS_DENIED"):
			set("denied", "工坊拒绝访问", "检查订阅权限和模组是否仍公开。", i+1)
		case strings.Contains(line, "SERVER_MODS_WORKSHOP_FAILURE") || strings.Contains(line, "OnDownloadTempModsComplete(failed"):
			set("download", "工坊下载失败", "检查 Steam 下载队列和网络，完成下载后再试。", i+1)
		case strings.Contains(line, "SERVER_MODS_NOT_ON_WORKSHOP"):
			set("missing", "无法在工坊找到模组", "请房主确认模组是否已下架。", i+1)
		case strings.Contains(line, "We now have the required mods"):
			a = Attempt{}
			set("passed", "本次模组校验通过", "临时缺失已排除。此结果只代表模组校验。", i+1)
		case strings.Contains(line, "Temp Enabling workshop-"):
			_, id, _ := strings.Cut(line, "Temp Enabling workshop-")
			active[id] = true
			a.Count = len(active)
		}
	}
	if a.Code == "" {
		set("none", "未发现本次模组结论", "请在客户端报错后选择当次的 client_log.txt。", 0)
	}
	return a
}
