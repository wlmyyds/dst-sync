// Package ui 用系统窗口、GDI+ 矢量绘制和系统字体呈现桌面界面。
package ui

import (
	"math"
	"runtime"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

var user = windows.NewLazySystemDLL("user32.dll")
var gdi = windows.NewLazySystemDLL("gdi32.dll")
var plus = windows.NewLazySystemDLL("gdiplus.dll")
var kernel = windows.NewLazySystemDLL("kernel32.dll")
var procs = map[string]*windows.LazyProc{}

// 所有绘制和窗口消息均由同一条系统线程处理。
// 直接在调用参数中转换指针，确保系统函数返回前对象仍有效。
//
//go:uintptrescapes
func call(d *windows.LazyDLL, name string, a ...uintptr) uintptr {
	p := procs[name]
	if p == nil {
		p = d.NewProc(name)
		procs[name] = p
	}
	v, _, _ := p.Call(a...)
	return v
}
func wide(s string) *uint16 {
	p, _ := windows.UTF16PtrFromString(strings.ReplaceAll(s, "\x00", ""))
	return p
}

//go:uintptrescapes
func ui(name string, a ...uintptr) uintptr { return call(user, name, a...) }

//go:uintptrescapes
func gd(name string, a ...uintptr) uintptr { return call(gdi, name, a...) }

//go:uintptrescapes
func gp(name string, a ...uintptr) uintptr { return call(plus, "Gdip"+name, a...) }
func startup() func() {
	var token uintptr
	v := struct {
		Version   uint32
		Hook      uintptr
		BG, Codec int32
	}{Version: 1}
	if call(plus, "GdiplusStartup", uintptr(unsafe.Pointer(&token)), uintptr(unsafe.Pointer(&v)), 0) != 0 {
		panic("无法启动系统图形库")
	}
	return func() { call(plus, "GdiplusShutdown", token) }
}

type point struct{ X, Y int32 }
type rect struct{ Left, Top, Right, Bottom int32 }
type box struct{ x, y, w, h int }

func (b box) has(x, y int) bool { return x >= b.x && y >= b.y && x < b.x+b.w && y < b.y+b.h }
func rgb(col int) uintptr       { return uintptr((col&255)<<16 | (col & 65280) | (col>>16)&255) }
func argb(col int) uintptr      { return uintptr(0xff000000 | col) }

type canvas struct {
	dc, bmp, old, g uintptr
	pixels          unsafe.Pointer
	w, h            int
	scale           float64
	fonts           map[[3]int]uintptr
	brushes, pens   map[int]uintptr
}

func newCanvas(w, h int, scale float64) *canvas {
	c := &canvas{w: w, h: h, scale: scale, fonts: map[[3]int]uintptr{}, brushes: map[int]uintptr{}, pens: map[int]uintptr{}}
	c.dc = gd("CreateCompatibleDC", 0)
	info := [11]uint32{40, uint32(w), uint32(-h), 0x200001}
	c.bmp = gd("CreateDIBSection", c.dc, uintptr(unsafe.Pointer(&info)), 0, uintptr(unsafe.Pointer(&c.pixels)), 0, 0)
	if c.bmp == 0 {
		panic("无法创建窗口画布")
	}
	c.old = gd("SelectObject", c.dc, c.bmp)
	gd("SetBkMode", c.dc, 1)
	gp("CreateFromHDC", c.dc, uintptr(unsafe.Pointer(&c.g)))
	gp("SetSmoothingMode", c.g, 4)
	return c
}
func (c *canvas) close() {
	gp("DeleteGraphics", c.g)
	for _, v := range c.brushes {
		gp("DeleteBrush", v)
	}
	for _, v := range c.pens {
		gp("DeletePen", v)
	}
	gd("SelectObject", c.dc, c.old)
	gd("DeleteObject", c.bmp)
	gd("DeleteDC", c.dc)
	for _, f := range c.fonts {
		gd("DeleteObject", f)
	}
}
func (c *canvas) s(n int) int     { return int(math.Round(float64(n) * c.scale)) }
func (c *canvas) u(n int) uintptr { return uintptr(c.s(n)) }
func (c *canvas) brush(col int) uintptr {
	if b := c.brushes[col]; b != 0 {
		return b
	}
	var b uintptr
	gp("CreateSolidFill", argb(col), uintptr(unsafe.Pointer(&b)))
	c.brushes[col] = b
	return b
}
func (c *canvas) fill(x, y, w, h, col int) {
	if w <= 0 || h <= 0 {
		return
	}
	gp("FillRectangleI", c.g, c.brush(col), c.u(x), c.u(y), c.u(x+w)-c.u(x), c.u(y+h)-c.u(y))
}
func (c *canvas) circle(x, y, r, col int) { c.ellipse(x-r, y-r, 2*r, 2*r, col) }
func (c *canvas) ellipse(x, y, w, h, col int) {
	gp("FillEllipseI", c.g, c.brush(col), c.u(x), c.u(y), c.u(w), c.u(h))
}
func (c *canvas) round(x, y, w, h, r, col int) {
	if r <= 0 {
		c.fill(x, y, w, h, col)
		return
	}
	r = min(r, min(w, h)/2)
	c.fill(x+r, y, w-2*r, h, col)
	c.fill(x, y+r, w, h-2*r, col)
	for _, xx := range []int{x, x + w - 2*r} {
		for _, yy := range []int{y, y + h - 2*r} {
			c.ellipse(xx, yy, r*2, r*2, col)
		}
	}
}
func (c *canvas) points(v []int) []point {
	p := make([]point, len(v)/2)
	for i := range p {
		p[i] = point{int32(c.s(v[2*i])), int32(c.s(v[2*i+1]))}
	}
	return p
}
func (c *canvas) poly(col int, v ...int) {
	p := c.points(v)
	gp("FillPolygonI", c.g, c.brush(col), uintptr(unsafe.Pointer(&p[0])), uintptr(len(p)), 0)
	runtime.KeepAlive(p)
}
func (c *canvas) pen(col int, width float32) uintptr {
	key := col + int(width*10)<<25
	if p := c.pens[key]; p != 0 {
		return p
	}
	var p uintptr
	gp("CreatePen1", argb(col), uintptr(math.Float32bits(width*float32(c.scale))), 2, uintptr(unsafe.Pointer(&p)))
	gp("SetPenLineJoin", p, 2)
	gp("SetPenStartCap", p, 2)
	gp("SetPenEndCap", p, 2)
	c.pens[key] = p
	return p
}
func (c *canvas) line(col int, width float32, v ...int) {
	p := c.points(v)
	gp("DrawLinesI", c.g, c.pen(col, width), uintptr(unsafe.Pointer(&p[0])), uintptr(len(p)))
	runtime.KeepAlive(p)
}
func (c *canvas) ring(x, y, r, col int, width float32) {
	gp("DrawEllipseI", c.g, c.pen(col, width), c.u(x-r), c.u(y-r), c.u(2*r), c.u(2*r))
}
func (c *canvas) gradient(x, y, w, h, from, to int, vertical bool) {
	a := point{int32(c.s(x)), int32(c.s(y))}
	b := a
	if vertical {
		b.Y += int32(c.s(h))
	} else {
		b.X += int32(c.s(w))
	}
	var brush uintptr
	gp("CreateLineBrushI", uintptr(unsafe.Pointer(&a)), uintptr(unsafe.Pointer(&b)), argb(from), argb(to), 0, uintptr(unsafe.Pointer(&brush)))
	gp("FillRectangleI", c.g, brush, c.u(x), c.u(y), c.u(w), c.u(h))
	gp("DeleteBrush", brush)
}
func (c *canvas) font(size, weight int, latin bool) uintptr {
	k := [3]int{size, weight, 0}
	family := "Microsoft YaHei UI"
	if latin {
		k[2] = 1
		family = "Segoe UI"
		if weight >= 600 {
			family = "Segoe UI Semibold"
		}
	}
	if f := c.fonts[k]; f != 0 {
		return f
	}
	name := wide(family)
	f := gd("CreateFontW", uintptr(-c.s(size)), 0, 0, 0, uintptr(weight), 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(name)))
	runtime.KeepAlive(name)
	c.fonts[k] = f
	return f
}
func (c *canvas) text(x, y, w, h, size, weight, col int, s string, align ...int) {
	if w <= 0 || s == "" {
		return
	}
	latin := true
	for _, r := range s {
		if r > 255 {
			latin = false
			break
		}
	}
	old := gd("SelectObject", c.dc, c.font(size, weight, latin))
	gd("SetTextColor", c.dc, rgb(col))
	rc := rect{int32(c.s(x)), int32(c.s(y)), int32(c.s(x + w)), int32(c.s(y + h))}
	flags := uintptr(0x800 | 0x20 | 4)
	if len(align) > 0 {
		flags |= uintptr(align[0])
	}
	t := wide(s)
	ui("DrawTextW", c.dc, uintptr(unsafe.Pointer(t)), ^uintptr(0), uintptr(unsafe.Pointer(&rc)), flags)
	runtime.KeepAlive(t)
	gd("SelectObject", c.dc, old)
}
func (c *canvas) blit(target uintptr, x, y int) {
	gp("Flush", c.g, 1)
	gd("BitBlt", target, c.u(x), c.u(y), uintptr(c.w), uintptr(c.h), c.dc, 0, 0, 0xcc0020)
}
