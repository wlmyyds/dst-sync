package snapshot

import (
	"bytes"
	"strconv"
	"strings"
	"testing"
)

const valid = `{"schemaVersion":1,"appId":"322330","basis":"lastSession","sessionStartedAt":"2026-12-10T19:54:11+08:00","gameBuild":"765779","requiredMods":[{"id":"9","version":"1.0"},{"id":"10","version":"2.0"}]}`

func TestSnapshotRoundTrip(t *testing.T) {
	x, e := Read("../../examples/last-session.json")
	if e != nil || len(x.Mods) != 14 || x.App != "322330" || x.Basis != "lastSession" {
		t.Fatalf("历史清单读取失败 %v", e)
	}
	x.Mods[0].Compatible = "0.5"
	x.Mods[0].Hash = strings.Repeat("a", 64)
	data, e := Encode(x)
	if e != nil {
		t.Fatal(e)
	}
	result, e := Decode(append([]byte("\ufeff"), data...))
	if e != nil || result.Mods[0] != x.Mods[0] {
		t.Fatalf("编码前后不同 %v", e)
	}
	for _, id := range []string{"9", "10", "18446744073709551615"} {
		if !ValidID(id) {
			t.Errorf("误拒 %s", id)
		}
	}
}

func TestInvalidSnapshot(t *testing.T) {
	for _, tc := range []struct{ name, from, to string }{
		{"重复顶层属性", `"appId"`, `"appId":"322330","appId"`},
		{"大小写变体", `"appId"`, `"AppId"`},
		{"额外属性", `"basis"`, `"password":"","basis"`},
		{"重复编号", `"10"`, `"9"`},
		{"编号乱序", `"10"`, `"8"`},
		{"前导零", `"10"`, `"010"`},
		{"编号溢出", `"10"`, `"18446744073709551616"`},
		{"应用编号", `322330`, `343050`},
		{"时间无时区", `+08:00`, ``},
		{"越界小时", `+08:00`, `+24:00`},
		{"无效日期", `12-10`, `02-30`},
		{"未知协议", `"schemaVersion":1`, `"schemaVersion":2`},
		{"错误来源", `lastSession`, `future`},
		{"模组多余字段", `"version"`, `"path":"x","version"`},
		{"转义重复键", `"version"`, `"vers\u0069on":"1.0","version"`},
		{"空版本", `"1.0"`, `"  "`},
		{"过长版本", "1.0", strings.Repeat("字", 129)},
		{"换行符", "1.0", `1.0\n`},
		{"缺少版本", `,"version":"1.0"`, ``},
		{"错误摘要", `"version"`, `"treeSha256":"abc","version"`},
		{"无效兼容下限", `"version"`, `"compatibleFrom":null,"version"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := strings.Replace(valid, tc.from, tc.to, 1)
			if data == valid {
				t.Fatal("样例未改变")
			}
			if _, e := Decode([]byte(data)); e == nil {
				t.Error("误收无效清单")
			}
		})
	}
	for _, data := range [][]byte{[]byte(valid + "{}"), append([]byte(valid), bytes.Repeat([]byte{' '}, MaxSize)...), {0xff}} {
		if _, e := Decode(data); e == nil {
			t.Error("未能拦截尾随数据、超限正文或无效编码")
		}
	}
}

func TestLimits(t *testing.T) {
	x, err := Decode([]byte(valid))
	if err != nil {
		t.Fatal(err)
	}
	x.Mods = []Mod{}
	if _, err := Encode(x); err != nil {
		t.Fatal(err)
	}
	for n := 1; n <= 513; n++ {
		x.Mods = append(x.Mods, Mod{ID: strconv.Itoa(n), Version: "1.0"})
	}
	if _, err := Encode(x); err == nil {
		t.Fatal("超过数量上限")
	}
	x.Mods = x.Mods[:512]
	if _, err := Encode(x); err != nil {
		t.Fatal(err)
	}
}
