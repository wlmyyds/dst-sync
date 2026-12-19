package ui

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"dst-sync/internal/scan"
)

const (
	width   = 1000
	height  = 818
	perPage = 6
)

type hit struct {
	box
	id string
}

func (a *app) add(id string, b box) { a.actions = append(a.actions, hit{b, id}) }
func (a *app) target(x, y int) string {
	for i := len(a.actions) - 1; i >= 0; i-- {
		h := a.actions[i]
		if h.has(x, y) {
			return h.id
		}
	}
	return ""
}
func (a *app) button(id, label, icon string, b box, kind int) {
	c := a.c
	bg, fg := white, ink
	switch kind {
	case 1:
		bg = teal
		fg = white
	case 2:
		bg = background
		fg = muted
	case 3:
		bg = 0xe6edec
		fg = 0x87999b
	}
	if kind != 3 {
		a.add(id, b)
		if a.hover == id || a.press == id {
			if kind == 1 {
				bg = 0x065f56
			} else {
				bg = 0xe5f2ef
				fg = teal
			}
			if id == "close" {
				bg = 0xffe5e0
				fg = 0xb13c35
			}
		}
	}
	if kind == 0 {
		c.round(b.x, b.y, b.w, b.h, 9, lineColor)
		c.round(b.x+1, b.y+1, b.w-2, b.h-2, 8, bg)
	} else {
		c.round(b.x, b.y, b.w, b.h, 9, bg)
	}
	if label == "" {
		c.icon(icon, b.x+b.w/2, b.y+b.h/2, fg)
		return
	}
	shift := 0
	if icon != "" {
		shift = 22
		c.icon(icon, b.x+(b.w-utf8.RuneCountInString(label)*14-shift)/2+7, b.y+b.h/2, fg)
	}
	c.text(b.x+shift, b.y, b.w-shift, b.h, 14, 600, fg, label, 1)
}
func (a *app) header() {
	c := a.c
	c.brand(27, 17)
	c.text(74, 13, 112, 42, 23, 700, ink, "DST Sync")
	c.fill(184, 27, 1, 16, 0xd1dcdd)
	c.text(197, 14, 156, 41, 14, 400, muted, "饥荒联机同步助手")
	c.round(384, 14, 232, 42, 12, 0xe4eaea)
	for i, label := range []string{"房主模式", "玩家模式"} {
		x := 388 + i*112
		id := []string{"host", "player"}[i]
		fg := muted
		if (i == 1) == a.player {
			c.round(x, 19, 112, 34, 9, 0xd1dcda)
			c.round(x, 18, 112, 34, 9, white)
			fg = teal
		} else if a.hover == id {
			fg = teal
		}
		c.icon(id, x+24, 35, fg)
		c.text(x+42, 18, 69, 34, 14, 600, fg, label)
		a.add(id, box{x, 16, 112, 38})
	}
	a.button("log", "日志诊断", "log", box{750, 17, 109, 36}, 2)
	a.button("paths", "", "gear", box{861, 17, 36, 36}, 2)
	c.fill(906, 26, 1, 18, 0xd2dddd)
	a.button("min", "", "min", box{916, 17, 34, 36}, 2)
	a.button("close", "", "close", box{953, 17, 34, 36}, 2)
}
func (a *app) hero(r scan.Report) {
	c := a.c
	a.art.blit(c.dc, 26, 70)
	title, tag, meta := r.Name, r.Label, r.Meta
	if title == "" {
		title = "选择服务器存档"
		tag = "房主模式"
		meta = "点击下方「选择存档」，选择包含 Master 与 Caves 的存档文件夹"
		if a.player {
			title = "导入房主清单"
			tag = "玩家模式"
			meta = "选择房主发来的 JSON 文件，自动核对本机模组"
			if a.paths.Game != "" {
				meta = "已找到游戏目录，导入房主发来的 JSON 清单即可核对"
			}
		}
	}
	if a.busy && r.Name == "" {
		title = "正在读取模组"
		meta = "正在核对本机安装与加载记录…"
		tag = "扫描中"
	}
	if a.player && !a.busy && r.Name == "" && a.input.Mods != nil {
		title = "选择游戏目录"
		meta = fmt.Sprintf("已读取 %d 项，选择游戏文件夹后自动核对", len(a.input.Mods))
	}
	if a.player && a.stale != "" {
		tag = "上次结果"
	}
	n := 0
	for _, v := range title {
		if v < 128 {
			n += 16
		} else {
			n += 29
		}
	}
	n = min(335, n)
	c.text(55, 89, n+5, 43, 28, 700, 0xf8fffe, title)
	c.round(72+n, 99, 89, 25, 12, 0x31505a)
	c.icon("clock", 86+n, 111, 0xffd48f)
	c.text(98+n, 98, 61, 26, 12, 400, 0xffe1af, tag)
	c.text(56, 133, 500, 23, 14, 400, 0xbad0d3, meta)
	values := []int{len(r.Rows), r.Required, r.Issues}
	labels := []string{"加载模组", "联机必需", "待核对"}
	if a.player {
		values[1] = len(r.Rows) - r.Issues
		labels = []string{"必需模组", "版本一致", "待核对"}
	}
	for i, l := range labels {
		x := 56 + i*145
		if i > 0 {
			c.fill(x-19, 185, 1, 25, 0x3c5963)
		}
		v := strconv.Itoa(values[i])
		fg := white
		if r.Name == "" {
			v = "–"
		}
		if i == 2 && r.Issues > 0 {
			fg = 0xffc274
		} else if i == 1 {
			fg = 0x89e4c1
		}
		c.text(x, 172, 64, 46, 31, 700, fg, v)
		c.text(x+len([]rune(v))*18+8, 180, 76, 37, 14, 400, 0xd3e1e3, l)
	}
}
func (a *app) filtered() []int {
	var ids []int
	for i, r := range a.current().Rows {
		if a.filter == 1 && r.Role != "联机必需" || a.filter == 2 && !r.Warning {
			continue
		}
		if a.query != "" && !strings.Contains(strings.ToLower(r.Name+" "+r.ID), strings.ToLower(a.query)) {
			continue
		}
		ids = append(ids, i)
	}
	return ids
}
func (a *app) list(r scan.Report) {
	c := a.c
	c.round(26, 265, 948, 473, 15, 0xe1e7e7)
	c.round(26, 263, 948, 473, 15, white)
	c.text(47, 274, 110, 38, 18, 700, ink, "模组清单")
	c.fill(142, 286, 1, 16, lineColor)
	tabs := []string{"全部", "联机必需", "待核对"}
	x := 160
	for i, l := range tabs {
		if a.player && i == 1 {
			continue
		}
		n := []int{len(r.Rows), r.Required, r.Issues}[i]
		label := fmt.Sprintf("%s  %d", l, n)
		bw := 51 + utf8.RuneCountInString(l)*13
		id := "filter" + strconv.Itoa(i)
		fg := muted
		if a.filter == i {
			fg = teal
			c.round(x, 279, bw, 30, 8, 0xe5f5ef)
		} else if a.hover == id {
			fg = teal
			c.round(x, 279, bw, 30, 8, background)
		}
		a.add(id, box{x, 279, bw, 30})
		c.text(x, 278, bw, 31, 13, 600, fg, label, 1)
		x += bw + 6
	}
	if a.player && r.Name != "" {
		label, fg, track, knob := "自动复查", muted, 0xc8d5d5, 596
		if a.watching {
			label = "每 5 秒复查"
			fg = teal
			track = teal
			knob = 611
		}
		if a.hover == "watch" {
			c.round(572, 277, 143, 34, 9, background)
		}
		if a.lastChecked != "" {
			c.text(401, 277, 163, 34, 13, 400, muted, "上次核对  "+a.lastChecked, 2)
		}
		c.round(586, 285, 35, 18, 9, track)
		c.circle(knob, 294, 7, white)
		c.text(630, 277, 90, 34, 13, 600, fg, label)
		if !a.busy {
			a.add("watch", box{572, 277, 143, 34})
		}
	}
	edge := lineColor
	if a.typing {
		edge = teal
	}
	c.round(727, 277, 225, 34, 9, edge)
	c.round(728, 278, 223, 32, 8, 0xfafcfc)
	c.icon("search", 745, 294, muted)
	a.add("search", box{727, 277, 225, 34})
	v := a.query
	fg := ink
	if a.typing {
		v += "│"
	} else if v == "" {
		v = "搜索模组名称或 ID"
		fg = 0x7d8e95
	}
	c.text(762, 277, 159, 34, 13, 400, fg, v)
	if a.query != "" {
		a.add("clear", box{922, 277, 29, 34})
		c.icon("close", 936, 294, muted)
	}
	c.fill(27, 323, 946, 34, 0xf2f6f6)
	cols := []string{"模组名称", "适用范围", "地面版本", "洞穴版本", "核对结果"}
	if a.player {
		cols[2] = "房主版本"
		cols[3] = "本机版本"
	}
	for i, l := range cols {
		c.text([]int{49, 378, 505, 651, 809}[i], 323, 110, 34, 13, 400, muted, l)
	}
	ids := a.filtered()
	pages := max(1, (len(ids)+perPage-1)/perPage)
	a.page = max(0, min(a.page, pages-1))
	start := a.page * perPage
	end := min(start+perPage, len(ids))
	for n, index := range ids[start:end] {
		m := r.Rows[index]
		y := 357 + n*55
		id := "row" + strconv.Itoa(index)
		a.add(id, box{27, y, 946, 55})
		if a.hover == id {
			c.fill(27, y, 946, 55, 0xf0faf6)
		}
		c.fill(48, y+54, 902, 1, 0xecf0f1)
		c.tile(66, y+27, m.ID)
		c.text(96, y+4, 263, 24, 15, 600, ink, m.Name)
		c.text(96, y+27, 250, 22, 12, 400, 0x76898f, "ID  "+m.ID)
		c.text(378, y, 108, 54, 13, 400, muted, m.Role)
		for i, s := range []string{m.Left, m.Right} {
			c.text(505+146*i, y, 135, 54, 14, 400, ink, fallback(s, "—"))
		}
		color, fill, symbol := teal, 0xe5f6ee, "ok"
		if m.Warning {
			color = orange
			fill = 0xffefdc
			symbol = "warn"
		}
		w := max(68, utf8.RuneCountInString(m.Status)*14+36)
		c.round(806, y+15, w, 25, 12, fill)
		c.circle(821, y+27, 7, color)
		c.icon(symbol, 821, y+27, white)
		c.text(834, y+14, w-30, 26, 13, 600, color, m.Status)
		c.icon("arrow", 943, y+27, 0x98acb0)
	}
	if len(ids) == 0 {
		msg, sub := "没有符合条件的模组", "试试其他关键字或切换筛选条件"
		if a.filter == 2 && a.query == "" {
			msg = "没有待核对的模组"
			sub = "当前列表没有发现版本差异"
		}
		if r.Name == "" {
			msg = "选择一个存档开始检查"
			sub = "点击下方「选择存档」，或把存档文件夹拖入窗口"
			if a.player {
				msg = "等待房主的模组清单"
				sub = "将 JSON 清单拖入窗口或点击「导入清单」；找不到游戏时可点击右上角齿轮"
				if a.paths.Game != "" {
					sub = "游戏位置已识别，将 JSON 清单拖入窗口或点击「导入清单」即可核对"
				}
			}
		}
		if a.busy {
			msg = "正在检查模组…"
			sub = "只读扫描，不会修改游戏文件"
		}
		if !a.busy && a.player && r.Name == "" && a.input.Mods != nil {
			msg = "等待选择游戏安装位置"
			sub = "点击下方「游戏目录」，选择 steamapps\\common\\Don't Starve Together 文件夹"
		}
		if !a.busy && a.player && r.Name != "" && len(r.Rows) == 0 {
			msg = "清单中没有联机必需模组"
			sub = "仅反映导入文件的内容"
		}
		c.circle(500, 461, 28, 0xe0f3ed)
		c.icon("folder", 500, 461, teal)
		c.text(140, 502, 720, 30, 18, 600, ink, msg, 1)
		c.text(100, 540, 800, 28, 14, 400, muted, sub, 1)
		if !a.busy && a.player && a.host.Name != "" && a.host.Block == "" && r.Name == "" && a.input.Mods == nil {
			a.button("local", "用本机房主清单试用", "", box{401, 583, 198, 38}, 0)
		}
	}
	c.text(48, 690, 350, 45, 13, 400, muted, fmt.Sprintf("共 %d 个模组", len(ids)))
	if pages > 1 {
		a.button("prev", "", "back", box{821, 697, 29, 29}, 2)
		c.text(850, 692, 74, 38, 14, 600, ink, fmt.Sprintf("%d   /   %d", a.page+1, pages), 1)
		a.button("next", "", "arrow", box{924, 697, 29, 29}, 2)
	}
}
func (a *app) footer(r scan.Report) {
	c := a.c
	color, symbol := teal, "ok"
	note := r.Note
	if a.busy {
		note = "正在读取模组…"
		symbol = "refresh"
	} else if r.Name == "" {
		symbol = "folder"
		note = "只读检查，不修改模组和游戏存档"
	} else if r.Block != "" || r.Issues > 0 {
		color = orange
		symbol = "warn"
	}
	if r.ConfigDiff || r.BuildDiff {
		color = orange
		symbol = "warn"
	}
	if a.player && a.stale != "" && !a.busy {
		note = a.stale
		color = orange
		symbol = "warn"
	}
	if a.notice != "" {
		note = a.notice
		color = teal
		symbol = "ok"
		if a.bad {
			color = orange
			symbol = "warn"
		}
	}
	c.circle(38, 777, 9, color)
	c.icon(symbol, 38, 777, white)
	c.text(55, 755, 524, 44, 13, 400, color, note)
	tag, act, icon := "导出清单", "export", "export"
	kind := 1
	if a.player {
		tag, act, icon = "导入清单", "import", "import"
	} else if r.Name == "" {
		tag, act, icon = "选择存档", "cluster", "folder"
	} else if r.Block != "" {
		kind = 3
	}
	if r.Name != "" {
		a.button("copy", "复制报告", "copy", box{586, 756, 112, 42}, 0)
	}
	if a.busy {
		a.button("cancel", "取消", "", box{709, 756, 112, 42}, 0)
		kind = 3
	} else if a.player && r.Name == "" {
		a.button("gamePath", "游戏目录", "folder", box{709, 756, 112, 42}, 0)
	} else {
		a.button("refresh", "重新检查", "refresh", box{709, 756, 112, 42}, 0)
	}
	a.button(act, tag, icon, box{832, 756, 142, 42}, kind)
}
func (a *app) paint() {
	a.actions = a.actions[:0]
	c := a.c
	c.fill(0, 0, width+1, height+1, background)
	r := a.current()
	a.header()
	a.hero(r)
	a.list(r)
	a.footer(r)
	if a.modal != "" {
		a.overlay()
	}
	if a.focus != "" {
		for _, h := range a.actions {
			if h.id == a.focus {
				c.fill(h.x+3, h.y+h.h-2, h.w-6, 2, 0x28ab91)
				break
			}
		}
	}
	gp("Flush", c.g, 1)
	gd("GdiFlush")
}
