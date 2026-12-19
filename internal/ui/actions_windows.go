package ui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
	"unsafe"

	"dst-sync/internal/diagnose"
	"dst-sync/internal/scan"
	"dst-sync/internal/snapshot"
	"golang.org/x/sys/windows"
)

var shell = windows.NewLazySystemDLL("shell32.dll")
var commdlg = windows.NewLazySystemDLL("comdlg32.dll")
var ole32 = windows.NewLazySystemDLL("ole32.dll")

// browseInfo 对应 Win32 BROWSEINFOW，用于系统文件夹选择器
type browseInfo struct {
	owner, root     uintptr
	display, title  *uint16
	flags           uint32
	callback, param uintptr
	image           int32
}

type dialog struct {
	size                           uint32
	owner, instance                uintptr
	filter, custom                 *uint16
	maxCustom, index               uint32
	file                           *uint16
	max                            uint32
	fileTitle                      *uint16
	maxTitle                       uint32
	dir, title                     *uint16
	flags                          uint32
	offset, extension              uint16
	ext                            *uint16
	data, hook, template, reserved uintptr
	reserved32, flagsEx            uint32
}

func (a *app) choose(title, pattern, name string, save bool) string {
	buf := [32768]uint16{}
	copy(buf[:], utf16.Encode([]rune(name)))
	filter := utf16.Encode([]rune(pattern + "\x00" + pattern + "\x00\x00"))
	of := dialog{owner: a.win, filter: &filter[0], file: &buf[0], max: uint32(len(buf)), index: 1, title: wide(title), flags: 0x80000 | 0x800 | 0x1000 | 8 | 4}
	of.size = uint32(unsafe.Sizeof(of))
	fn := "GetOpenFileNameW"
	if save {
		fn = "GetSaveFileNameW"
		of.flags &^= 0x1000
		of.ext = wide("json")
	}
	result := call(commdlg, fn, uintptr(unsafe.Pointer(&of)))
	runtime.KeepAlive(&of)
	if result == 0 {
		if e := call(commdlg, "CommDlgExtendedError"); e != 0 {
			a.alert(fmt.Sprintf("文件选择器错误 %d", e), true)
		}
		return ""
	}
	return windows.UTF16ToString(buf[:])
}

// 使用系统文件夹选择器，仅允许选择已存在的目录
func (a *app) chooseFolder(title string) string {
	display := [260]uint16{}
	path := [32768]uint16{}
	label := wide(title)
	// BIF_RETURNONLYFSDIRS | BIF_EDITBOX | BIF_NEWDIALOGSTYLE
	info := browseInfo{owner: a.win, display: &display[0], title: label, flags: 0x1 | 0x10 | 0x40}
	hr := call(ole32, "CoInitializeEx", 0, 2)
	if hr == 0 || hr == 1 {
		defer call(ole32, "CoUninitialize")
	}
	pidl := call(shell, "SHBrowseForFolderW", uintptr(unsafe.Pointer(&info)))
	runtime.KeepAlive(&info)
	runtime.KeepAlive(label)
	if pidl == 0 {
		return ""
	}
	defer call(ole32, "CoTaskMemFree", pidl)
	if call(shell, "SHGetPathFromIDListW", pidl, uintptr(unsafe.Pointer(&path[0]))) == 0 {
		return ""
	}
	return windows.UTF16ToString(path[:])
}

// persist 保存用户明确选择的路径和模式，保存失败不影响本次使用
func (a *app) persist() {
	if a.win == 0 && a.store == nil {
		return
	}
	save := a.store
	if save == nil {
		save = scan.SaveSettings
	}
	_ = save(a.settings)
}

// selectGame 应用用户选择的游戏文件夹并记住位置
func (a *app) selectGame(path string) bool {
	if path == "" {
		return false
	}
	if err := a.paths.UseGameDir(path); err != nil {
		a.modal = ""
		a.alert(err.Error(), true)
		return false
	}
	a.settings.Game = a.paths.Game
	a.persist()
	a.modal = ""
	a.stop()
	a.reset()
	a.guest, a.stale = scan.Report{}, ""
	if a.player && a.source != "" && a.input.Mods != nil {
		a.start(false, a.source)
	} else {
		a.refresh()
	}
	return true
}

// selectCluster 应用用户选择的服务器存档文件夹并立即重新检查
func (a *app) selectCluster(path string) bool {
	if path == "" {
		return false
	}
	if err := a.paths.UseClusterDir(path); err != nil {
		a.modal = ""
		a.alert(err.Error(), true)
		return false
	}
	a.settings.Cluster = a.paths.Cluster
	a.persist()
	a.modal = ""
	a.stop()
	a.reset()
	a.host = scan.Report{}
	if !a.player {
		a.start(false, "")
	} else {
		a.refresh()
	}
	return true
}

// selectServer 应用用户选择的专服文件夹并立即重新检查
func (a *app) selectServer(path string) bool {
	if path == "" {
		return false
	}
	if err := a.paths.UseServerDir(path); err != nil {
		a.modal = ""
		a.alert(err.Error(), true)
		return false
	}
	a.settings.Server = a.paths.Server
	a.persist()
	a.modal = ""
	a.stop()
	a.reset()
	a.host = scan.Report{}
	if !a.player {
		a.start(false, "")
	} else {
		a.refresh()
	}
	return true
}
func (a *app) copy(text string) {
	success := false
	defer func() {
		a.modal = ""
		if success {
			a.alert("已复制到剪贴板", false)
		} else {
			a.alert("无法写入剪贴板，请重试", true)
		}
	}()
	if ui("OpenClipboard", a.win) == 0 {
		return
	}
	defer ui("CloseClipboard")
	bits := utf16.Encode([]rune(text + "\x00"))
	size := uintptr(len(bits) * 2)
	mem := call(kernel, "GlobalAlloc", 2, size)
	if mem == 0 {
		return
	}
	defer func() {
		if !success {
			call(kernel, "GlobalFree", mem)
		}
	}()
	target := call(kernel, "GlobalLock", mem)
	if target == 0 {
		return
	}
	call(kernel, "RtlMoveMemory", target, uintptr(unsafe.Pointer(&bits[0])), size)
	runtime.KeepAlive(bits)
	call(kernel, "GlobalUnlock", mem)
	if ui("EmptyClipboard") != 0 {
		success = ui("SetClipboardData", 13, mem) != 0
	}
}
func (a *app) alert(msg string, bad bool) {
	a.notice = msg
	a.bad = bad
	if a.win != 0 {
		ui("SetTimer", a.win, 12, 6000, 0)
	}
}
func (a *app) refresh() {
	if a.win != 0 {
		ui("InvalidateRect", a.win, 0, 0)
	}
}
func (a *app) reset() {
	a.filter = 0
	a.query = ""
	a.page = 0
	a.focus = ""
	a.typing = false
	a.modal = ""
	a.notice = ""
}
func (a *app) stop() {
	if a.cancel != nil {
		a.cancel()
		a.cancel = nil
	}
	a.generation++
	a.busy = false
	a.polling = false
}
func (a *app) watch(on bool) {
	if a.polling {
		a.stop()
	}
	a.watching = on
	if a.win == 0 {
		return
	}
	if !on {
		ui("KillTimer", a.win, recheckTimer)
		return
	}
	if ui("SetTimer", a.win, recheckTimer, 5000, 0) == 0 {
		a.watching = false
		a.alert("无法开启自动复查，请手动重新检查", true)
	}
}
func (a *app) recheck() {
	if !a.watching || !a.player || a.busy || a.polling || a.modal != "" || a.press != "" || a.input.Mods == nil {
		return
	}
	a.begin(false, a.source, a.input, true)
}
func (a *app) start(initial bool, path string) {
	if path == "" && a.player {
		path = a.source
	}
	a.begin(initial, path, a.input, false)
}
func (a *app) begin(initial bool, path string, list snapshot.Snapshot, automatic bool) {
	a.stop()
	a.busy = !automatic
	a.polling = automatic
	if !automatic {
		a.modal = ""
		a.notice = ""
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.cancel = cancel
	generation, player, paths, hwnd, settings := a.generation, a.player, a.paths, a.win, a.settings
	post := user.NewProc("PostMessageW")
	go func() {
		res := result{generation: generation, player: player, paths: paths, source: path, automatic: automatic}
		if initial {
			res.paths = settings.Apply(scan.Discover())
			// 只在用户没有明确选过房主模式时，才按是否发现存档自动切换为玩家模式
			if !player && res.paths.Cluster == "" && settings.Mode != "host" {
				res.player = true
			}
		}
		switch {
		case path == historyAction:
			var partial bool
			res.logs, partial = scan.PastErrors(ctx, res.paths.Documents)
			res.logName = "最近 20 份备份"
			if partial {
				res.logName = "可读取的备份"
			}
		case strings.EqualFold(filepath.Ext(path), ".txt"):
			res.logName = filepath.Base(path)
			var data string
			data, res.err = scan.ReadLog(path)
			if res.err == nil {
				res.logs = diagnose.History(data)
			}
		case res.player:
			if path != "" {
				list, res.err = snapshot.Read(path)
			}
			if res.err == nil && list.Mods != nil {
				if res.paths.Game == "" {
					res.report.List = list
				} else {
					res.report, res.err = scan.Player(ctx, res.paths, list)
				}
			}
		default:
			res.report, res.err = scan.Server(ctx, res.paths)
		}
		select {
		case a.results <- res:
			if hwnd != 0 {
				post.Call(hwnd, wmDone, 0, 0)
			}
		case <-ctx.Done():
		}
	}()
	a.refresh()
}
func (a *app) receive() {
	select {
	case r := <-a.results:
		a.apply(r)
	default:
	}
}
func (a *app) apply(r result) {
	if r.generation != a.generation {
		return
	}
	if r.automatic && (a.modal != "" || a.press != "") {
		a.stop()
		return
	}
	a.stop()
	a.paths = r.paths
	if r.logName != "" {
		a.modal = "log"
		a.logs = r.logs
		a.logName = r.logName
		a.logIndex = max(0, len(r.logs)-1)
		if r.source == historyAction && len(r.logs) == 0 {
			a.logName = r.logName + "中未找到明确的模组报错"
		} else if r.err != nil {
			a.logName = "日志不存在、超过 24 MiB 或无法读取，请手动选择"
		} else if len(r.logs) == 0 {
			a.logName = "未发现模组校验记录，请选择其他日志"
		}
	} else if r.err != nil {
		if !r.player {
			a.host = scan.Report{}
		}
		if r.player && a.guest.Name != "" && r.source == a.source {
			a.stale = "复查失败，仍显示上次结果。" + r.err.Error()
			a.notice = ""
		} else {
			a.alert(r.err.Error(), true)
		}
	} else if r.player {
		a.player = true
		a.guest = r.report
		a.input = r.report.List
		a.source = r.source
		a.stale = ""
		a.lastChecked = time.Now().Format("15:04:05")
	} else {
		a.host = r.report
	}
	a.refresh()
}
func (a *app) current() scan.Report {
	if a.player {
		return a.guest
	}
	return a.host
}
func (a *app) openFile(path string) {
	if path == "" {
		return
	}
	if info, err := os.Stat(path); err == nil && info.IsDir() {
		a.openDir(path)
		return
	}
	switch strings.ToLower(filepath.Ext(path)) {
	case ".json":
		a.watch(false)
		a.reset()
		a.player = true
		a.start(false, path)
	case ".txt":
		a.start(false, path)
	case ".ini":
		if strings.EqualFold(filepath.Base(path), "cluster.ini") {
			if a.player {
				a.watch(false)
				a.reset()
				a.player = false
			}
			a.settings.Mode = "host"
			a.selectCluster(path)
		} else {
			a.alert("请选择存档里的 cluster.ini", true)
		}
	case ".acf":
		if a.paths.ChooseManifest(path) {
			isGame := strings.EqualFold(filepath.Base(path), "appmanifest_322330.acf")
			if isGame {
				a.settings.Game, a.settings.Mode = a.paths.Game, "player"
			} else {
				a.settings.Server, a.settings.Mode = a.paths.Server, "host"
			}
			a.persist()
			a.watch(false)
			a.reset()
			a.player = isGame
			if a.player {
				a.guest = scan.Report{}
				a.stale = ""
			} else {
				a.host = scan.Report{}
			}
			a.start(false, "")
		} else {
			a.modal = ""
			a.alert("未能从所选清单确认安装目录", true)
		}
	default:
		a.alert("请拖入 JSON 清单、TXT 日志、存档文件夹或游戏/专服文件夹", true)
	}
}

// openDir 处理拖入窗口或文件选择器返回的文件夹
func (a *app) openDir(path string) {
	if a.player {
		a.selectGame(path)
		return
	}
	if _, err := scan.ResolveClusterDir(path); err == nil {
		a.selectCluster(path)
		return
	}
	if _, err := scan.ResolveServerDir(path); err == nil {
		a.selectServer(path)
		return
	}
	if _, err := scan.ResolveGameDir(path); err == nil {
		a.selectGame(path)
		return
	}
	a.modal = ""
	a.alert("请拖入服务器存档、专服或游戏文件夹", true)
}
func (a *app) activate(id string) {
	a.focus = ""
	a.typing = id == "search"
	switch id {
	case "close":
		ui("PostMessageW", a.win, 0x10, 0, 0)
	case "min":
		ui("ShowWindow", a.win, 6)
	case "host", "player":
		if a.busy && a.paths.Documents == "" {
			return
		}
		// 即使用户点击的是当前已自动切换到的模式，也记住选择
		a.settings.Mode = id
		a.persist()
		if (id == "player") == a.player {
			return
		}
		a.watch(false)
		a.stop()
		a.reset()
		a.player = id == "player"
		if !a.player && a.host.Name == "" {
			a.start(false, "")
		}
	case "filter0", "filter1", "filter2":
		a.filter = int(id[len(id)-1] - '0')
		a.page = 0
	case "clear":
		a.query = ""
		a.page = 0
	case "refresh":
		a.start(false, "")
	case "watch":
		if !a.busy && a.player && a.guest.Name != "" {
			a.watch(!a.watching)
			if a.watching {
				a.recheck()
			}
		}
	case "prev":
		a.page--
	case "next":
		a.page++
	case "paths":
		a.modal = "paths"
	case "dismiss":
		a.modal = ""
	case "cluster":
		a.selectCluster(a.chooseFolder("选择服务器存档文件夹（包含 Master 与 Caves）"))
	case "gamePath":
		a.selectGame(a.chooseFolder("选择饥荒联机版游戏文件夹（Don't Starve Together）"))
	case "serverPath":
		a.selectServer(a.chooseFolder("选择专服安装文件夹（Don't Starve Together Dedicated Server）"))
	case "log":
		path := filepath.Join(a.paths.Documents, "client_log.txt")
		if _, err := os.Stat(path); err == nil {
			a.start(false, path)
		} else {
			a.modal = "log"
			a.logs = nil
			a.logName = "未找到默认客户端日志"
		}
	case "logprev":
		if len(a.logs) > 0 {
			a.logIndex = (a.logIndex + len(a.logs) - 1) % len(a.logs)
		}
	case "lognext":
		if len(a.logs) > 0 {
			a.logIndex = (a.logIndex + 1) % len(a.logs)
		}
	case "history":
		a.start(false, historyAction)
	case "otherlog":
		a.openFile(a.choose("选择客户端日志或备份日志", "*.txt", "", false))
	case "cancel":
		a.stop()
		a.alert("已取消检查", false)
	case "copy":
		a.copy(a.reportText())
	case "copydetail":
		m := a.row
		a.copy(fmt.Sprintf("%s  %s\r\n%s / %s  %s\r\n%s", m.ID, m.Name, m.Left, m.Right, m.Status, m.Detail))
	case "copylog":
		e := a.attempt()
		a.copy(fmt.Sprintf("%s  第 %d 行\r\n%s  %s  %s / %s\r\n%s", e.Title, e.Line, e.Mod, e.ID, e.Server, e.Client, e.Advice))
	case "workshop":
		if snapshot.ValidID(a.row.ID) {
			url := wide("https://steamcommunity.com/sharedfiles/filedetails/?id=" + a.row.ID)
			v := call(shell, "ShellExecuteW", a.win, 0, uintptr(unsafe.Pointer(url)), 0, 0, 1)
			runtime.KeepAlive(url)
			if v <= 32 {
				a.modal = ""
				a.alert("打开创意工坊失败", true)
			}
		}
	case "local":
		if a.host.Block == "" && a.host.List.Mods != nil {
			a.watch(false)
			a.reset()
			a.begin(false, "", a.host.List, false)
		}
	case "import":
		a.openFile(a.choose("导入房主发来的模组清单", "*.json", "", false))
	case "export":
		if a.busy || a.host.Name == "" || a.host.Block != "" {
			return
		}
		path := a.choose("导出联机必需模组清单", "*.json", "DST-Sync-"+time.Now().Format("20060102-150405")+".json", true)
		if path != "" {
			if err := scan.WriteList(path, a.host.List); err != nil {
				a.alert(err.Error(), true)
			} else {
				a.alert("已导出  "+filepath.Base(path), false)
			}
		}
	default:
		if strings.HasPrefix(id, "row") {
			i, _ := strconv.Atoi(id[3:])
			r := a.current()
			if i >= 0 && i < len(r.Rows) {
				a.row = r.Rows[i]
				a.modal = "detail"
			}
		}
	}
	a.refresh()
}
