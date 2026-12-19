package diagnose

import "strings"

// History 保留各次下载校验结论，并把分段后的行号还原为文件行号。
func History(data string) []Attempt {
	var out []Attempt
	start, offset, line := 0, 0, 0
	finish := func(end int) {
		a := ParseAttempt(data[start:end])
		if a.Code != "none" {
			a.Line += offset
			out = append(out, a)
		}
	}
	pos := 0
	for s := range strings.SplitAfterSeq(data, "\n") {
		if boundary(s) {
			finish(pos)
			start = pos
			offset = line
		}
		pos += len(s)
		line++
	}
	finish(len(data))
	return out
}
