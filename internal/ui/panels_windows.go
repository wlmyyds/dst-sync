package ui

import (
	"dst-sync/internal/diagnose"
	"fmt"
	"strings"
	"unsafe"
)

func (a *app) overlay() {
	a.actions = a.actions[:0]
	c := a.c
	var shade uintptr
	gp("CreateSolidFill", 0x700f2934, uintptr(unsafe.Pointer(&shade)))
	gp("FillRectangleI", c.g, shade, 0, 0, uintptr(c.w), uintptr(c.h))
	gp("DeleteBrush", shade)
	c.round(208, 216, 584, 386, 18, white)
	title := map[string]string{"paths": "本机位置", "log": "联机日志诊断", "detail": "模组详情"}[a.modal]
	if a.modal == "paths" && a.player {
		title = "游戏位置"
	}
	c.text(238, 232, 425, 39, 21, 700, ink, title)
	a.button("dismiss", "", "close", box{732, 234, 34, 34}, 2)
	c.fill(237, 283, 526, 1, lineColor)
	switch a.modal {
	case "paths":
		if a.player {
			// 玩家只需要定位游戏目录，避免展示无关的专服和存档设置
			c.text(239, 302, 405, 24, 14, 600, ink, "游戏  ·  选择饥荒联机版安装文件夹")
			c.text(239, 328, 425, 22, 13, 400, muted, fallback(a.paths.Game, "尚未识别到游戏"))
			a.button("gamePath", "选择", "folder", box{675, 307, 87, 36}, 0)
			col, head := orange, "尚未找到游戏"
			if a.paths.Game != "" {
				col, head = teal, "已找到游戏目录"
			}
			c.round(238, 377, 524, 92, 10, background)
			c.circle(260, 399, 4, col)
			c.text(272, 386, 470, 28, 14, 600, col, head)
			c.text(256, 420, 490, 22, 13, 400, muted, `支持直接选择 steamapps\common\Don't Starve Together 文件夹`)
			c.text(256, 444, 490, 22, 13, 400, muted, "也可选择 Steam 库根目录、steamapps 或 mods 文件夹")
			c.text(239, 495, 400, 24, 13, 400, muted, "选择后会记住，下次打开自动沿用。")
		} else {
			labels := []string{"存档  ·  选择 cluster.ini 所在文件夹", "专服  ·  选择专服安装文件夹", "游戏  ·  选择游戏安装文件夹"}
			paths := []string{a.paths.Cluster, a.paths.Server, a.paths.Game}
			for i, l := range labels {
				y := 299 + i*71
				c.text(239, y, 425, 24, 14, 600, ink, l)
				c.text(239, y+26, 425, 20, 13, 400, muted, fallback(paths[i], "未检测到"))
				a.button([]string{"cluster", "serverPath", "gamePath"}[i], "选择", "folder", box{675, y + 5, 87, 36}, 0)
			}
			c.text(239, 528, 400, 38, 13, 400, muted, "选择后会记住，下次打开自动沿用。")
		}
		a.button("dismiss", "完成", "", box{653, 535, 109, 40}, 1)
	case "detail":
		m := a.row
		c.tile(257, 326, m.ID)
		c.text(287, 300, 462, 28, 17, 600, ink, m.Name)
		c.text(287, 328, 458, 23, 14, 400, muted, "ID  "+m.ID+"     /     "+m.Role)
		c.round(238, 366, 524, 82, 10, background)
		labels := []string{"地面版本", "洞穴版本"}
		if a.player {
			labels = []string{"房主版本", "本机版本"}
		}
		for i, s := range []string{m.Left, m.Right} {
			x := 256 + i*262
			c.text(x, 374, 209, 27, 13, 400, muted, labels[i])
			c.text(x, 400, 230, 36, 17, 600, ink, fallback(s, "未读取到版本"))
		}
		col := teal
		if m.Warning {
			col = orange
		}
		c.text(239, 456, 480, 27, 15, 600, col, m.Status)
		c.text(239, 484, 524, 29, 14, 400, muted, m.Detail)
		a.button("copydetail", "复制详情", "copy", box{491, 535, 118, 40}, 0)
		a.button("workshop", "打开创意工坊", "open", box{620, 535, 142, 40}, 1)
	case "log":
		entry := a.attempt()
		good := entry.Code == "passed"
		col := teal
		if !good {
			col = orange
		}
		source := a.logName
		if entry.File != "" {
			source = "历史报错    /    " + entry.File
		}
		c.text(238, 302, 510, 28, 14, 400, muted, source)
		c.text(238, 338, 398, 35, 21, 600, col, entry.Title)
		if entry.Line > 0 {
			c.text(632, 338, 130, 35, 13, 400, muted, fmt.Sprintf("第 %d 行", entry.Line), 2)
		}
		detail := "本次记录不包含明确的版本对。"
		if entry.Mod != "" {
			detail = fmt.Sprintf("%s   ·   房主 %s    /    本机 %s", entry.Mod, fallback(entry.Server, "未知"), fallback(entry.Client, "未知"))
			if entry.ID != "" {
				detail += "    /    ID " + entry.ID
			}
		} else if good {
			detail = fmt.Sprintf("发现 %d 个临时启用的模组。", entry.Count)
		}
		c.text(238, 383, 528, 29, 15, 600, ink, detail)
		c.text(238, 413, 528, 32, 14, 400, muted, entry.Advice)
		if len(a.logs) > 1 {
			c.text(238, 463, 270, 27, 13, 400, muted, fmt.Sprintf("按时间排序    %d / %d 次记录", a.logIndex+1, len(a.logs)))
			a.button("logprev", "上一次", "", box{571, 460, 90, 32}, 0)
			a.button("lognext", "下一次", "", box{670, 460, 90, 32}, 0)
		}
		a.button("otherlog", "选择日志文件", "folder", box{238, 535, 148, 40}, 0)
		a.button("history", "历史报错", "clock", box{397, 535, 123, 40}, 0)
		kind := 1
		if len(a.logs) == 0 {
			kind = 3
		}
		a.button("copylog", "复制诊断", "copy", box{634, 535, 128, 40}, kind)
	}
}
func (a *app) attempt() diagnose.Attempt {
	if len(a.logs) == 0 {
		return diagnose.Attempt{Title: "尚未读取到日志", Advice: "请选择玩家的 client_log.txt 或备份日志。"}
	}
	return a.logs[a.logIndex]
}
func (a *app) reportText() string {
	r := a.current()
	var s strings.Builder
	if a.player && a.stale != "" {
		s.WriteString("复查失败，以下是上一次核对结果\r\n")
	}
	fmt.Fprintf(&s, "DST Sync 离线核对报告\r\n构建 %s，联机必需 %d 项，待核对 %d 项\r\n%s\r\n", r.List.Build, r.Required, r.Issues, r.Note)
	for _, m := range r.Rows {
		if m.Warning {
			fmt.Fprintf(&s, "%s  %s  %s / %s\r\n", m.ID, m.Status, fallback(m.Left, "未知"), fallback(m.Right, "未知"))
		}
	}
	return s.String()
}
