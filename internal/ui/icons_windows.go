package ui

import "strings"

const (
	background = 0xf4f6f6
	ink        = 0x172f37
	muted      = 0x617580
	teal       = 0x067867
	lineColor  = 0xdfe7e8
	white      = 0xffffff
	orange     = 0xa85315
)

// 图标的坐标以中心为原点。每个按钮沿用同一套线宽和圆角。
func (c *canvas) icon(name string, x, y, col int) {
	l := func(v ...int) {
		for i := 0; i < len(v); i += 2 {
			v[i] += x
			v[i+1] += y
		}
		c.line(col, 1.65, v...)
	}
	switch name {
	case "host":
		l(-8, -1, 0, -8, 8, -1)
		l(-6, -2, -6, 7, -2, 7, -2, 2, 2, 2, 2, 7, 6, 7, 6, -2)
	case "player":
		c.ring(x, y-4, 3, col, 1.6)
		l(-6, 7, -6, 5, -4, 2, 4, 2, 6, 5, 6, 7)
	case "gear":
		c.ring(x, y, 6, col, 1.7)
		c.ring(x, y, 2, col, 1.5)
		for _, p := range [][2]int{{-7, 0}, {7, 0}, {0, -7}, {0, 7}, {-5, 5}, {5, 5}, {5, -5}, {-5, -5}} {
			c.circle(x+p[0], y+p[1], 1, col)
		}
	case "log":
		l(-6, -8, 3, -8, 6, -5, 6, 8, -6, 8, -6, -8)
		l(-3, -3, 1, -3)
		l(-3, 1, 3, 1)
		l(-3, 5, 2, 5)
	case "copy":
		l(-3, -4, 6, -4, 6, 7, -3, 7, -3, -4)
		l(-7, 3, -7, -8, 2, -8)
	case "refresh":
		l(6, -3, 3, -6, -2, -6, -6, -3, -7, 1)
		l(6, -7, 6, -3, 2, -3)
		l(-6, 3, -3, 6, 2, 6, 6, 3, 7, -1)
		l(-6, 7, -6, 3, -2, 3)
	case "open":
		l(-4, -6, -7, -6, -7, 7, 6, 7, 6, 3)
		l(0, -7, 7, -7, 7, 0)
		l(7, -7, -1, 1)
	case "export", "import":
		l(-7, 3, -7, 7, 7, 7, 7, 3)
		l(0, -8, 0, 2)
		if name == "export" {
			l(-4, -4, 0, -8, 4, -4)
		} else {
			l(-4, -2, 0, 2, 4, -2)
		}
	case "arrow":
		l(-2, -4, 2, 0, -2, 4)
	case "back":
		l(2, -4, -2, 0, 2, 4)
	case "ok":
		l(-4, 0, -1, 3, 4, -3)
	case "close":
		l(-5, -5, 5, 5)
		l(-5, 5, 5, -5)
	case "min":
		l(-6, 0, 6, 0)
	case "folder":
		l(-8, -6, -2, -6, 0, -4, 8, -4, 8, 6, -8, 6, -8, -6)
		l(-8, -1, 8, -1)
	case "search":
		c.ring(x-2, y-2, 5, col, 1.6)
		l(2, 2, 7, 7)
	case "clock":
		c.ring(x, y, 6, col, 1.4)
		l(0, -3, 0, 0, 3, 2)
	case "list":
		for i := -5; i <= 5; i += 5 {
			c.circle(x-6, y+i, 1, col)
			l(-2, i, 7, i)
		}
	case "warn":
		l(0, -4, 0, 0)
		c.circle(x, y+4, 1, col)
	}
}

func (c *canvas) brand(x, y int) {
	c.round(x, y, 36, 36, 11, 0x153d40)
	c.poly(0x8cddc3, x+5, y+26, x+14, y+9, x+23, y+26)
	c.poly(0xf5c06b, x+14, y+26, x+23, y+12, x+31, y+26)
	c.poly(0x153d40, x+10, y+26, x+14, y+18, x+19, y+26)
	c.circle(x+23, y+7, 2, 0xffdc9a)
}

// 模组用独立绘制的类别图标，避免从创意工坊下载缩略图。
func (c *canvas) tile(x, y int, id string) {
	kind := int(id[len(id)-1]-'0') % 6
	switch id {
	case "2477889104":
		kind = 0
	case "2078243581":
		kind = 1
	case "2823530744":
		kind = 2
	case "666155465":
		kind = 3
	case "1207269058":
		kind = 4
	case "1595631294":
		kind = 5
	case "362175979":
		kind = 1
	}
	bg := []int{0xffefda, 0xe4efff, 0xf0eaff, 0xdff4f1, 0xffe7eb, 0xe7f2da}[kind]
	col := []int{0xa96624, 0x3974bb, 0x7755bb, 0x138579, 0xce5262, 0x648436}[kind]
	c.round(x-17, y-17, 34, 34, 10, bg)
	l := func(v ...int) {
		for i := 0; i < len(v); i += 2 {
			v[i] += x
			v[i+1] += y
		}
		c.line(col, 1.7, v...)
	}
	switch kind {
	case 0:
		l(-5, -3, -9, -4, -10, -8, -6, -6, -3, -6)
		l(5, -3, 9, -4, 10, -8, 6, -6, 3, -6)
		l(0, -7, 5, -5, 7, 2, 4, 8, -4, 8, -7, 2, -5, -5, 0, -7)
		l(-4, 3, 4, 3)
		c.circle(x-3, y, 1, col)
		c.circle(x+3, y, 1, col)
	case 1:
		c.ring(x, y, 7, col, 1.6)
		c.ring(x, y, 3, col, 1.4)
		l(0, -10, 0, -6)
		l(0, 10, 0, 6)
		l(-10, 0, -6, 0)
		l(10, 0, 6, 0)
	case 2:
		l(0, -9, 8, -5, 8, 5, 0, 9, -8, 5, -8, -5, 0, -9)
		l(-8, -5, 0, 0, 8, -5)
		l(0, 0, 0, 9)
		l(-4, -7, 4, -3)
	case 3:
		l(-10, 0, -6, -4, 0, -6, 6, -4, 10, 0, 6, 4, 0, 6, -6, 4, -10, 0)
		c.ring(x, y, 3, col, 1.7)
	case 4:
		l(0, 8, -8, 0, -9, -4, -6, -7, -3, -7, 0, -4, 3, -7, 6, -7, 9, -4, 8, 0, 0, 8)
		l(-5, 0, -2, 0, 0, -2, 2, 1, 5, 1)
	case 5:
		l(-8, -7, 5, -7, 9, -3, 5, 1, -8, 1, -8, -7)
		l(-1, 1, -1, 8)
		l(-5, 8, 3, 8)
		l(-4, -3, 3, -3)
	}
}
func fallback(s, d string) string {
	if strings.TrimSpace(s) == "" {
		return d
	}
	return s
}
