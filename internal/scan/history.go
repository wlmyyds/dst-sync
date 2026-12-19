package scan

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"slices"

	"dst-sync/internal/diagnose"
)

var logBackup = regexp.MustCompile(`^client_log_[0-9]{4}(-[0-9]{2}){5}\.txt$`)

// PastErrors 只在用户要求时查找历史失败。按文件名从近到远读取，限制文件数量和总量。
func PastErrors(ctx context.Context, documents string) ([]diagnose.Attempt, bool) {
	dir := filepath.Join(documents, "backup", "client_log")
	files, err := os.ReadDir(dir)
	if err != nil {
		return nil, true
	}
	var out []diagnose.Attempt
	partial := false
	budget := int64(48 << 20)
	remaining := 20
	for _, item := range slices.Backward(files) {
		if ctx.Err() != nil {
			return nil, true
		}
		if !logBackup.MatchString(item.Name()) || !item.Type().IsRegular() {
			continue
		}
		if remaining == 0 {
			break
		}
		remaining--
		info, e := item.Info()
		if e != nil || info.Size() > budget || info.Size() > 24<<20 {
			partial = true
			continue
		}
		budget -= info.Size()
		data, e := ReadLog(filepath.Join(dir, item.Name()))
		if e != nil {
			partial = true
			continue
		}
		for _, a := range slices.Backward(diagnose.History(data)) {
			switch a.Code {
			case "version", "unknown", "download", "denied", "missing":
				a.File = item.Name()
				out = append(out, a)
				if len(out) == 100 {
					slices.Reverse(out)
					return out, true
				}
			}
		}
	}
	slices.Reverse(out)
	return out, partial
}
