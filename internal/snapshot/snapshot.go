// Package snapshot 负责离线清单的读取、严格校验和最小字段导出。
package snapshot

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const MaxSize = 256 << 10

type Mod struct {
	ID         string `json:"id"`
	Version    string `json:"version"`
	Compatible string `json:"compatibleFrom,omitempty"`
	Hash       string `json:"treeSha256,omitempty"`
}
type Snapshot struct {
	Schema  int    `json:"schemaVersion"`
	App     string `json:"appId"`
	Basis   string `json:"basis"`
	Started string `json:"sessionStartedAt"`
	Build   string `json:"gameBuild"`
	Mods    []Mod  `json:"requiredMods"`
}

var (
	idRE        = regexp.MustCompile("^[1-9][0-9]{0,19}$")
	hashRE      = regexp.MustCompile("^[0-9a-f]{64}$")
	timestampRE = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(\.[0-9]+)?(Z|[+-]([01][0-9]|2[0-3]):[0-5][0-9])$`)
	badText     = regexp.MustCompile("[[:cntrl:]]")
	invalid     = errors.New("文件不是有效的 DST Sync v1 清单")
)

func ValidID(id string) bool {
	_, err := strconv.ParseUint(id, 10, 64)
	return err == nil && idRE.MatchString(id)
}

func Read(path string) (Snapshot, error) {
	f, err := os.Open(path)
	if err != nil {
		return Snapshot{}, errors.New("无法打开清单，请确认读取权限")
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, MaxSize+1))
	if err != nil {
		return Snapshot{}, invalid
	}
	return Decode(data)
}

// 使用显式字段表，避免解码器忽略大小写或以最后一个同名字段覆盖前值。
func shape(d *json.Decoder, mod bool) error {
	start, err := d.Token()
	if err != nil || start != json.Delim('{') {
		return invalid
	}
	seen := map[string]bool{}
	for d.More() {
		t, err := d.Token()
		key, _ := t.(string)
		if err != nil || seen[key] {
			return invalid
		}
		seen[key] = true
		tok, err := d.Token()
		if err != nil || tok == nil {
			return invalid
		}
		s, ok := tok.(string)
		if mod {
			if !ok || (key != "id" && key != "version" && key != "compatibleFrom" && key != "treeSha256") {
				return invalid
			}
			if strings.TrimSpace(s) == "" || badText.MatchString(s) || utf8.RuneCountInString(s) > 128 {
				return invalid
			}
			if key == "treeSha256" && !hashRE.MatchString(s) {
				return invalid
			}
			continue
		}
		switch key {
		case "schemaVersion":
			if tok != float64(1) {
				return invalid
			}
		case "appId", "basis", "sessionStartedAt", "gameBuild":
			if !ok {
				return invalid
			}
		case "requiredMods":
			if tok != json.Delim('[') {
				return invalid
			}
			for n := 0; d.More(); n++ {
				if n >= 512 || shape(d, true) != nil {
					return invalid
				}
			}
			if t, e := d.Token(); e != nil || t != json.Delim(']') {
				return invalid
			}
		default:
			return invalid
		}
	}
	if t, e := d.Token(); e != nil || t != json.Delim('}') {
		return invalid
	}
	return nil
}

func Decode(data []byte) (Snapshot, error) {
	if len(data) > MaxSize {
		return Snapshot{}, errors.New("清单超过 256 KiB")
	}
	data = bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf})
	var x Snapshot
	if !utf8.Valid(data) || shape(json.NewDecoder(bytes.NewReader(data)), false) != nil || json.Unmarshal(data, &x) != nil {
		return Snapshot{}, invalid
	}
	if x.Schema != 1 || x.App != "322330" || x.Mods == nil || (x.Basis != "live" && x.Basis != "lastSession") || !idRE.MatchString(x.Build) || len(x.Build) > 16 {
		return Snapshot{}, invalid
	}
	if _, err := time.Parse(time.RFC3339, x.Started); err != nil || !timestampRE.MatchString(x.Started) {
		return Snapshot{}, invalid
	}
	var last uint64
	for _, m := range x.Mods {
		n, _ := strconv.ParseUint(m.ID, 10, 64)
		if !ValidID(m.ID) || m.Version == "" || n <= last {
			return Snapshot{}, errors.New("模组编号重复、乱序或缺少版本")
		}
		last = n
	}
	return x, nil
}
func Encode(x Snapshot) ([]byte, error) {
	data, err := json.MarshalIndent(x, "", "  ")
	if err != nil {
		return nil, err
	}
	if _, err = Decode(data); err != nil {
		return nil, fmt.Errorf("无法导出清单，%w", err)
	}
	return data, nil
}
