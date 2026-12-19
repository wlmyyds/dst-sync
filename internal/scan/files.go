// Package scan 只读取玩家选定的日志、模组和安装元数据。
package scan

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
)

func file(path string, max int64) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	if st, e := f.Stat(); e != nil || !st.Mode().IsRegular() || st.Size() > max {
		return "", errors.New("文件过大或无法读取")
	}
	b, e := io.ReadAll(io.LimitReader(f, max+1))
	if e != nil || int64(len(b)) > max {
		return "", errors.New("文件过大或无法读取")
	}
	return strings.TrimPrefix(string(b), "\ufeff"), nil
}
func metadata(path string) string { s, _ := file(path, 2<<20); return s }
func present(path string) bool    { _, e := os.Stat(path); return e == nil }
func setting(src, key string) string {
	for l := range strings.SplitSeq(src, "\n") {
		k, v, ok := strings.Cut(l, "=")
		if ok && strings.TrimSpace(k) == key {
			return strings.TrimSpace(v)
		}
	}
	return ""
}
func ReadLog(path string) (string, error) { return file(path, 24<<20) }

type token struct {
	v      string
	quoted bool
}

// 忽略注释和长字符串，只解析模组信息中可确定的常量。
func tokenize(src string) []token {
	var result []token
	for len(src) > 0 {
		c := src[0]
		if c == ' ' || c == '\r' || c == '\n' || c == '\t' {
			src = src[1:]
			continue
		}
		comment := strings.HasPrefix(src, "--")
		if comment {
			src = src[2:]
		}
		if strings.HasPrefix(src, "[") {
			j := 1
			for j < len(src) && src[j] == '=' {
				j++
			}
			if j < len(src) && src[j] == '[' {
				if !comment {
					result = append(result, token{"", true})
				}
				_, src, _ = strings.Cut(src[j+1:], "]"+src[1:j]+"]")
				continue
			}
		}
		if comment {
			_, src, _ = strings.Cut(src, "\n")
			continue
		}
		if c == '\'' || c == '"' {
			j := 1
			for j < len(src) && src[j] != c {
				if src[j] == '\\' {
					j++
				}
				j++
			}
			if j >= len(src) {
				break
			}
			result = append(result, token{src[1:j], true})
			src = src[j+1:]
			continue
		}
		j := 1
		if word(c) {
			for j < len(src) && word(src[j]) {
				j++
			}
		}
		result = append(result, token{src[:j], false})
		src = src[j:]
	}
	return result
}
func word(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_'
}

type info struct{ Name, Version, Role string }

func parseInfo(s string) info {
	tokens := tokenize(s)
	fields := map[string]string{}
	depth, blocks := 0, 0
	for i, t := range tokens {
		if t.quoted {
			continue
		}
		switch t.v {
		case "{":
			depth++
			continue
		case "}":
			depth--
			continue
		case "function", "if", "do", "repeat":
			blocks++
			continue
		case "end", "until":
			blocks--
			continue
		}
		if depth != 0 || i+1 >= len(tokens) || tokens[i+1].v != "=" {
			continue
		}
		if i > 0 && !tokens[i-1].quoted && (tokens[i-1].v == "." || tokens[i-1].v == "local") {
			continue
		}
		if i+2 >= len(tokens) || tokens[i+2].v == "=" {
			continue
		}
		val := tokens[i+2]
		ok := blocks == 0
		switch t.v {
		case "name", "version":
			ok = ok && val.quoted && !strings.Contains(val.v, "\\")
		case "all_clients_require_mod", "client_only_mod":
			ok = ok && !val.quoted && (val.v == "true" || val.v == "false")
		default:
			continue
		}
		if i+3 < len(tokens) {
			next := tokens[i+3]
			if next.quoted || next.v == "and" || next.v == "or" || strings.Contains(".+-*/%^[=~:<>(,", next.v) {
				ok = false
			}
		}
		// 只要该字段曾被动态赋值或出现相互矛盾的声明，就不再据此作判断。
		v := strings.TrimSpace(val.v)
		if old, seen := fields[t.v]; !ok || seen && old != v {
			fields[t.v] = ""
		} else {
			fields[t.v] = v
		}
	}
	r := info{fields["name"], fields["version"], ""}
	client, hasClient := fields["client_only_mod"]
	required, hasRequired := fields["all_clients_require_mod"]
	if hasClient && client == "" || hasRequired && required == "" {
		return r
	}
	switch {
	case client == "true" && required != "true":
		r.Role = "客户端"
	case required == "true" && client != "true":
		r.Role = "联机必需"
	case required == "false":
		r.Role = "服务端"
	}
	return r
}

type disk struct {
	info
	Duplicate, Exists bool
}

func lookup(ugc, legacy, id string) disk {
	var d disk
	// 手工选择的非标准目录可能没有工坊缓存位置，跳过空路径避免拼出相对路径
	var candidates []string
	if ugc != "" {
		candidates = append(candidates, filepath.Join(ugc, id, "modinfo.lua"))
	}
	if legacy != "" {
		candidates = append(candidates, filepath.Join(legacy, "workshop-"+id, "modinfo.lua"))
	}
	for _, p := range candidates {
		dir, err := os.Lstat(filepath.Dir(p))
		if os.IsNotExist(err) {
			continue
		}
		// 对被替换为链接的模组和声明文件保留未知状态，避免按目标文件误判。
		if err != nil || !dir.IsDir() || dir.Mode()&os.ModeSymlink != 0 {
			return disk{Exists: true}
		}
		meta, err := os.Lstat(p)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil || !meta.Mode().IsRegular() {
			return disk{Exists: true}
		}
		if d.Exists {
			d.Duplicate = true
			continue
		}
		d.Exists = true
		d.info = parseInfo(metadata(p))
	}
	return d
}

var workshopKey = regexp.MustCompile("^workshop-([1-9][0-9]{0,19})$")

func enabled(s string) (map[string]bool, bool) {
	ts := tokenize(s)
	if len(ts) < 3 || ts[0].quoted || ts[0].v != "return" || ts[1].quoted || ts[1].v != "{" {
		return nil, false
	}
	mods, seen := map[string]bool{}, map[string]bool{}
	depth, current, flag := 1, "", false
	for i := 2; i < len(ts); i++ {
		t := ts[i]
		if depth == 1 {
			if t.quoted {
				return nil, false
			}
			switch t.v {
			case ",", ";":
				continue
			case "}":
				return mods, i == len(ts)-1 || i == len(ts)-2 && ts[i+1].v == ";"
			case "[":
				if i+4 >= len(ts) || !ts[i+1].quoted || ts[i+2].v != "]" || ts[i+3].v != "=" || ts[i+4].v != "{" {
					return nil, false
				}
				m := workshopKey.FindStringSubmatch(ts[i+1].v)
				if m == nil || seen[m[1]] {
					return nil, false
				}
				current = m[1]
				seen[current] = true
				flag = false
				depth++
				i += 4
				continue
			default:
				return nil, false
			}
		}
		if t.quoted {
			continue
		}
		switch t.v {
		case "{":
			depth++
		case "}":
			if depth == 2 && !flag {
				return nil, false
			}
			depth--
		case "enabled":
			if depth != 2 {
				continue
			}
			if flag || i+3 >= len(ts) || ts[i+1].v != "=" || ts[i+2].quoted {
				return nil, false
			}
			end := ts[i+3].v
			if end != "," && end != ";" && end != "}" {
				return nil, false
			}
			switch ts[i+2].v {
			case "true":
				mods[current] = true
			case "false":
			default:
				return nil, false
			}
			flag = true
		}
	}
	return nil, false
}

func cleanName(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
	return strings.TrimSpace(s)
}
