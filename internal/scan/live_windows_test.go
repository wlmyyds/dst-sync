package scan

import (
	"context"
	"dst-sync/internal/diagnose"
	"dst-sync/internal/snapshot"
	"os"
	"path/filepath"
	"testing"
)

// 本地回归显式启用。只读样本，不写入真实游戏目录。
func TestLocalSample(t *testing.T) {
	if os.Getenv("DST_TEST_LOCAL") != "1" {
		t.Skip("未启用本机样本")
	}
	p := Discover()
	r, err := Server(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	t.Log(r.Name, r.Meta, r.Note, r.Required, len(r.Rows))
	for _, v := range r.Rows {
		if v.Warning {
			t.Log(v)
		}
	}
	if r.Required != 14 || r.Block != "" || len(r.Rows) != 19 {
		t.Fatal("样本内容与历史清单不符")
	}
	f := filepath.Join(t.TempDir(), "测试清单.json")
	if err = WriteList(f, r.List); err != nil {
		t.Fatal(err)
	}
	x, e := snapshot.Read(f)
	if e != nil {
		t.Fatal(e)
	}
	old, err := snapshot.Read("../../examples/last-session.json")
	if err != nil {
		t.Fatal(err)
	}
	for i, v := range old.Mods {
		if v != x.Mods[i] {
			t.Errorf("历史模组字段不同 %v %v", v, x.Mods[i])
		}
	}
	u, err := Player(context.Background(), p, x)
	if err != nil {
		t.Fatal(err)
	}
	t.Log(u.Note)
	for _, m := range u.Rows {
		if m.Warning {
			t.Error(m)
		}
	}
	recent, _ := PastErrors(context.Background(), p.Documents)
	if len(recent) == 0 {
		t.Fatal("未定位备份的失败记录")
	}
	for _, a := range recent {
		t.Logf("备份 %s %d %s", a.File, a.Line, a.Code)
	}
	for _, tt := range []struct {
		file, code string
		line       int
	}{
		{"client_log.txt", "passed", 894},
		{"backup/client_log/client_log_2026-11-22-13-14-57.txt", "version", 893},
		{"backup/client_log/client_log_2026-12-06-22-31-23.txt", "download", 923},
	} {
		log, err := ReadLog(filepath.Join(p.Documents, tt.file))
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, a := range diagnose.History(log) {
			if a.Code != tt.code || a.Line != tt.line {
				continue
			}
			found = true
			t.Log(a)
			if a.Code == "version" && (a.ID != "3050607025" || a.Server != "2.8.25" || a.Client != "2.8.26") {
				t.Error("冲突的编号或版本对不符")
			}
			if a.Code == "passed" && a.Count != 14 {
				t.Error("临时启用数量不符")
			}
		}
		if !found {
			t.Errorf("未找到 %s 第 %d 行", tt.code, tt.line)
		}
	}
}
