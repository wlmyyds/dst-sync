package diagnose

import (
	"strings"
	"testing"
)

const mismatch = "The server's version of 测试模组 does not match the version on the Steam Workshop. Server version: 2.8.25 Workshop version: "

func TestHistory(t *testing.T) {
	log := strings.Join([]string{
		"[Connect] Server name: A",
		"Failed to find mod workshop-3050607025 v:2.8.25",
		mismatch + "2.8.26",
		"SERVER_MODS_WORKSHOP_VERSION_MISMATCH",
		"[Connect] Server name: B",
		"OnDownloadTempModsComplete(failed)",
		"SERVER_MODS_WORKSHOP_FAILURE",
		"[Connect] Joining server from ping",
		"DownloadMods and temp disable",
		"Failed to find mod workshop-1 v:1",
		"We now have the required mods",
		"Temp Enabling workshop-1",
		"Temp Enabling workshop-2",
		"Temp Enabling workshop-1",
	}, "\r\n")
	h := History(log)
	if len(h) != 3 {
		t.Fatalf("应分出三次记录，实际 %+v", h)
	}
	if a := h[0]; a.Code != "version" || a.ID != "3050607025" || a.Server != "2.8.25" || a.Client != "2.8.26" || a.Line != 3 {
		t.Error(a)
	}
	if a := h[1]; a.Code != "download" || a.Line != 7 || a.ID != "" {
		t.Error(a)
	}
	if a := h[2]; a.Code != "passed" || a.Count != 2 || a.Line != 11 || a.Mod != "" {
		t.Error(a)
	}
	if a := ParseAttempt(log); a != h[2] {
		t.Error("最后一次结果不一致", a)
	}
}

func TestIncompleteOrAmbiguous(t *testing.T) {
	for _, c := range []struct{ data, code string }{
		{"", "none"},
		{"Failed to find mod workshop-3 v:1", "pending"},
		{"SERVER_MODS_WORKSHOP_ACCESS_DENIED", "denied"},
		{"SERVER_MODS_NOT_ON_WORKSHOP", "missing"},
		{mismatch + "\nSERVER_MODS_WORKSHOP_VERSION_MISMATCH", "unknown"},
		{"Failed to find mod workshop-3 v:2.8.25\nFailed to find mod workshop-4 v:2.8.25\n" + mismatch + "2.8.26", "version"},
		{"Failed to find mod workshop-3 v:2.8.25\n[Connect] Server name: B\n" + mismatch + "2.8.26", "version"},
		{"We now have the required mods\n[Connect] Server name: B", "none"},
	} {
		if a := ParseAttempt(c.data); a.Code != c.code || a.ID != "" {
			t.Errorf("%s 得到 %+v", c.code, a)
		}
	}
}

func TestWorldRestart(t *testing.T) {
	w := ParseWorld("[00:00:00]: Loading mod: workshop-1 (旧) Version:1\n[00:00:10]: Shutting down\n[00:00:00]: Starting Up\n[00:00:00]: Version: 765779\nCurrent time: Thu Dec 10 19:54:11 2026\nLoading mod: workshop-2 (新) Version:1\nLoading mod: workshop-2 (新) Version:2")
	if w.Stopped || w.Build != "765779" || len(w.Mods) != 1 || !w.Conflict || w.Started == "" {
		t.Fatal(w)
	}
}
