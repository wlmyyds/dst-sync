package ui

import (
	"context"
	"dst-sync/internal/scan"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
	"unsafe"
)

func savePreview(t *testing.T, a *app, path string) {
	t.Helper()
	a.paint()
	c := a.c
	data := unsafe.Slice((*byte)(c.pixels), c.w*c.h*4)
	im := image.NewRGBA(image.Rect(0, 0, c.w, c.h))
	for i := 0; i < len(data); i += 4 {
		im.Pix[i] = data[i+2]
		im.Pix[i+1] = data[i+1]
		im.Pix[i+2] = data[i]
		im.Pix[i+3] = 255
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if e := png.Encode(f, im); e != nil {
		t.Fatal(e)
	}
}
func TestPreview(t *testing.T) {
	dir := os.Getenv("DST_PREVIEW_DIR")
	if dir == "" {
		t.Skip("未指定本机预览目录")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer startup()()
	a := app{paths: scan.Discover()}
	var err error
	a.host, err = scan.Server(context.Background(), a.paths)
	if err != nil {
		t.Fatal(err)
	}
	a.guest, err = scan.Player(context.Background(), a.paths, a.host.List)
	if err != nil {
		t.Fatal(err)
	}
	a.initCanvas(1)
	defer a.dispose()
	savePreview(t, &a, filepath.Join(dir, "host.png"))
	a.player = true
	a.input = a.host.List
	a.lastChecked = time.Now().Format("15:04:05")
	savePreview(t, &a, filepath.Join(dir, "player.png"))

	// 新电脑首次打开：已识别游戏但尚未导入清单
	ready := app{paths: a.paths, player: true}
	ready.initCanvas(1)
	savePreview(t, &ready, filepath.Join(dir, "player-ready.png"))
	ready.dispose()

	// 未识别游戏：先导入清单，再提示选择游戏文件夹
	setup := app{paths: a.paths, player: true}
	setup.paths.Game, setup.paths.Workshop = "", ""
	setup.initCanvas(1)
	savePreview(t, &setup, filepath.Join(dir, "player-setup.png"))
	setup.input = a.host.List
	setup.guest = scan.Report{List: a.host.List}
	savePreview(t, &setup, filepath.Join(dir, "player-need-game.png"))
	setup.modal = "paths"
	savePreview(t, &setup, filepath.Join(dir, "paths-player.png"))
	setup.dispose()

	pathsHost := app{paths: a.paths, host: a.host}
	pathsHost.initCanvas(1)
	pathsHost.modal = "paths"
	savePreview(t, &pathsHost, filepath.Join(dir, "paths-host.png"))
	pathsHost.dispose()

	a.row = a.guest.Rows[0]
	a.modal = "detail"
	savePreview(t, &a, filepath.Join(dir, "detail.png"))
	a.logs, _ = scan.PastErrors(context.Background(), a.paths.Documents)
	for i, v := range a.logs {
		if v.Code == "version" && v.ID == "3050607025" {
			a.modal = "log"
			a.logIndex = i
			savePreview(t, &a, filepath.Join(dir, "diagnosis.png"))
			break
		}
	}
	a.modal = ""
	a.player = false
	for _, factor := range []float64{0.86, 1.25, 1.5, 2} {
		b := app{host: a.host}
		b.initCanvas(factor)
		b.paint()
		for _, id := range []string{"export", "player", "log", "paths", "refresh", "next"} {
			ok := false
			for _, it := range b.actions {
				if it.id == id && b.target(it.x+it.w/2, it.y+it.h/2) == id {
					ok = true
				}
			}
			if !ok {
				t.Errorf("缩放 %v 未命中 %s", factor, id)
			}
		}
		if factor == 1.25 {
			savePreview(t, &b, filepath.Join(dir, "scale.png"))
		}
		b.dispose()
	}
}
