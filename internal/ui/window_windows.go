package ui

import (
	"context"
	"math"
	"runtime"
	"unicode/utf8"
	"unsafe"

	"dst-sync/internal/diagnose"
	"dst-sync/internal/scan"
	"dst-sync/internal/snapshot"
	"golang.org/x/sys/windows"
)

const (
	wmDone        = 0x8002
	recheckTimer  = 13
	historyAction = ":history"
)

type result struct {
	generation int
	player     bool
	paths      scan.Paths
	report     scan.Report
	err        error
	logs       []diagnose.Attempt
	logName    string
	source     string
	automatic  bool
}
type app struct {
	win                                       uintptr
	c, art                                    *canvas
	paths                                     scan.Paths
	settings                                  scan.Settings
	store                                     func(scan.Settings) error
	host, guest                               scan.Report
	input                                     snapshot.Snapshot
	source, lastChecked, stale                string
	watching, polling                         bool
	player, busy, typing, bad                 bool
	query, hover, focus, press, notice, modal string
	page, filter, generation                  int
	actions                                   []hit
	row                                       scan.Row
	logs                                      []diagnose.Attempt
	logIndex                                  int
	logName                                   string
	results                                   chan result
	cancel                                    context.CancelFunc
}
type msg struct {
	hwnd    uintptr
	code    uint32
	wp, lp  uintptr
	time    uint32
	pos     point
	private uint32
}
type class struct {
	size, style                uint32
	proc                       uintptr
	extra, wextra              int32
	instance, icon, cursor, bg uintptr
	menu, name                 *uint16
	small                      uintptr
}

func (a *app) key(code uintptr) {
	switch code {
	case 27:
		if a.modal != "" {
			a.modal = ""
		} else if a.typing || a.query != "" {
			a.typing = false
			a.query = ""
		} else {
			a.focus = ""
		}
	case 9:
		if len(a.actions) == 0 {
			return
		}
		n := 0
		for i, h := range a.actions {
			if h.id == a.focus {
				n = i + 1
				if ui("GetKeyState", 16)&0x8000 != 0 {
					n = i + len(a.actions) - 1
				}
				break
			}
		}
		a.focus = a.actions[n%len(a.actions)].id
		a.typing = a.focus == "search"
	case 13, 32:
		if a.focus != "" && a.focus != "search" {
			a.activate(a.focus)
		} else if code == 13 {
			a.typing = false
		}
	case 8:
		if a.typing && a.query != "" {
			_, n := utf8.DecodeLastRuneInString(a.query)
			a.query = a.query[:len(a.query)-n]
			a.page = 0
		}
	case 33, 37:
		if a.modal == "" {
			a.page--
		}
	case 34, 39:
		if a.modal == "" {
			a.page++
		}
	case 116:
		if a.modal == "" {
			a.activate("refresh")
		}
	case 70:
		if a.modal == "" && ui("GetKeyState", 17)&0x8000 != 0 {
			a.activate("search")
		}
	}
	a.refresh()
}
func (a *app) proc(h uintptr, m uint32, w, l uintptr) uintptr {
	switch m {
	case 0x14:
		return 1
	case 0xf:
		var ps struct {
			dc              uintptr
			erase           int32
			dirty           rect
			restore, update int32
			reserved        [32]byte
		}
		dc := ui("BeginPaint", h, uintptr(unsafe.Pointer(&ps)))
		a.paint()
		a.c.blit(dc, 0, 0)
		ui("EndPaint", h, uintptr(unsafe.Pointer(&ps)))
		return 0
	case 0x200, 0x201, 0x202:
		x := int(float64(int16(l)) / a.c.scale)
		y := int(float64(int16(l>>16)) / a.c.scale)
		id := a.target(x, y)
		if m == 0x200 {
			if id != a.hover {
				a.hover = id
				a.refresh()
			}
			cursor := uintptr(32512)
			if id != "" {
				cursor = 32649
			}
			if id == "search" {
				cursor = 32513
			}
			ui("SetCursor", ui("LoadCursorW", 0, cursor))
		} else if m == 0x201 {
			if id == "" && y < 67 && a.modal == "" {
				ui("ReleaseCapture")
				ui("SendMessageW", h, 0xa1, 2, 0)
				return 0
			}
			if id == "" && a.modal != "" && !(box{208, 216, 584, 386}).has(x, y) {
				a.modal = ""
			}
			a.press = id
			a.typing = id == "search"
			a.focus = ""
			ui("SetCapture", h)
			a.refresh()
		} else {
			ui("ReleaseCapture")
			pressed := a.press
			a.press = ""
			if pressed == id && id != "" {
				a.activate(id)
			}
			a.refresh()
		}
		return 0
	case 0x20a:
		if a.modal == "" {
			if int16(w>>16) > 0 {
				a.page--
			} else {
				a.page++
			}
			a.refresh()
		}
		return 0
	case 0x100:
		a.key(w)
		return 0
	case 0x102:
		if a.typing && a.modal == "" && w >= 32 && w != 127 && utf8.RuneCountInString(a.query) < 60 {
			a.query += string(rune(w))
			a.page = 0
			a.refresh()
		}
		return 0
	case 0x233:
		var filename [32768]uint16
		n := call(shell, "DragQueryFileW", w, 0, uintptr(unsafe.Pointer(&filename[0])), uintptr(len(filename)))
		call(shell, "DragFinish", w)
		if n > 0 {
			a.openFile(windows.UTF16ToString(filename[:]))
		}
		a.refresh()
		return 0
	case wmDone:
		a.receive()
		return 0
	case 0x113:
		if w == 12 {
			ui("KillTimer", h, 12)
			a.notice = ""
			a.refresh()
		}
		if w == recheckTimer {
			a.recheck()
		}
		return 0
	case 2:
		a.stop()
		ui("PostQuitMessage", 0)
		return 0
	}
	return ui("DefWindowProcW", h, uintptr(m), w, l)
}
func (a *app) initCanvas(scale float64) {
	a.c = newCanvas(int(math.Round(width*scale)), int(math.Round(height*scale)), scale)
	a.art = landscape(width-52, 176, scale)
}
func (a *app) dispose() { a.c.close(); a.art.close() }
func Run(path string) {
	runtime.LockOSThread()
	defer startup()()
	ui("SetProcessDPIAware")
	var work rect
	ui("SystemParametersInfoW", 48, 0, uintptr(unsafe.Pointer(&work)), 0)
	screenW, screenH := int(work.Right-work.Left), int(work.Bottom-work.Top)
	if screenW < 100 || screenH < 100 {
		screenW = 1280
		screenH = 900
	}
	dc := ui("GetDC", 0)
	dpi := gd("GetDeviceCaps", dc, 88)
	ui("ReleaseDC", 0, dc)
	scale := min(float64(dpi)/96, float64(screenH-24)/height, float64(screenW-24)/width)
	saved := scan.LoadSettings()
	a := &app{results: make(chan result, 8), settings: saved}
	a.initCanvas(scale)
	defer a.dispose()
	title := wide("DST Sync · 饥荒联机同步助手")
	large, small := appIcons()
	wc := class{proc: windows.NewCallback(a.proc), name: wide("DstSyncNativeWindow"), instance: call(kernel, "GetModuleHandleW", 0), icon: large, small: small, cursor: ui("LoadCursorW", 0, 32512)}
	wc.size = uint32(unsafe.Sizeof(wc))
	if ui("RegisterClassExW", uintptr(unsafe.Pointer(&wc))) == 0 {
		panic("注册窗口失败")
	}
	x := int(work.Left) + (screenW-a.c.w)/2
	y := int(work.Top) + (screenH-a.c.h)/2
	a.win = ui("CreateWindowExW", 0x40000, uintptr(unsafe.Pointer(wc.name)), uintptr(unsafe.Pointer(title)), 0x800a0000, uintptr(x), uintptr(y), uintptr(a.c.w), uintptr(a.c.h), 0, 0, wc.instance, 0)
	runtime.KeepAlive(wc)
	runtime.KeepAlive(title)
	if a.win == 0 {
		panic("创建窗口失败")
	}
	// 显式设置窗口大、小图标，确保任务栏和 Alt+Tab 也使用品牌图标
	if large != 0 {
		ui("SendMessageW", a.win, 0x80, 1, large)
	}
	if small != 0 {
		ui("SendMessageW", a.win, 0x80, 0, small)
	}
	call(shell, "DragAcceptFiles", a.win, 1)
	// 显式传入清单或日志时进入玩家模式，否则沿用上次选择的模式
	a.player = path != "" || path == "" && saved.Mode == "player"
	a.start(true, path)
	ui("ShowWindow", a.win, 1)
	ui("UpdateWindow", a.win)
	var event msg
	for int32(ui("GetMessageW", uintptr(unsafe.Pointer(&event)), 0, 0, 0)) > 0 {
		ui("TranslateMessage", uintptr(unsafe.Pointer(&event)))
		ui("DispatchMessageW", uintptr(unsafe.Pointer(&event)))
	}
}
