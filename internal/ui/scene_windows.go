package ui

import (
	"math"
	"math/rand/v2"
	"unsafe"
)

// 营地采用分层矢量绘制，星空、树林与火光只在窗口尺寸变化时重新生成。
func mix(a, b int, t float64) int {
	t = max(0, min(1, t))
	out := 0
	for _, k := range []int{16, 8, 0} {
		out |= int(float64(a>>k&255)*(1-t)+float64(b>>k&255)*t+0.5) << k
	}
	return out
}
func (c *canvas) pine(x, y, h, col int) {
	w := max(2, h*19/100)
	c.fill(x-max(1, h/52), y-h*3/4, max(1, h/27), h*3/4, col)
	for i := 0; i < 5; i++ {
		a := y - h + h*i*13/100
		b := a + h*(25+i*2)/100
		r := max(1, w*(5+i*2)/13)
		c.poly(col, x, a, x-r*3/5, b-h/14, x-r/3, b-h/13, x-r, b, x-r/4, b-h/25, x, b, x+r, b-h/70, x+r/2, b-h/12, x+r*3/4, b-h/11)
	}
}
func (c *canvas) fire(x, y int) {
	c.line(0x492e30, 4, x-13, y+1, x+11, y-3)
	c.line(0x8d4531, 4, x-11, y-4, x+12, y+2)
	c.poly(0xfb6735, x-8, y-3, x-12, y-10, x-9, y-18, x-7, y-13, x-1, y-24, x-2, y-31, x+5, y-23, x+7, y-13, x+10, y-19, x+12, y-10, x+8, y-3, x, y)
	c.poly(0xffbc43, x-7, y-4, x-7, y-13, x-4, y-9, x, y-22, x+3, y-15, x+7, y-10, x+5, y-3, x, y)
	c.poly(0xfff2ae, x-4, y-3, x, y-13, x+4, y-5, x+2, y-2, x-2, y-2)
}
func landscape(w, h int, scale float64) *canvas {
	c := newCanvas(int(math.Round(float64(w)*scale)), int(math.Round(float64(h)*scale)), scale)
	rnd := rand.New(rand.NewPCG(271, 13))
	// 为天空按像素生成月晕和地平线的柔光。
	data := unsafe.Slice((*uint32)(c.pixels), c.w*c.h)
	mx, my := w-202, 43
	for y := 0; y < c.h; y++ {
		fy := float64(y) / scale
		base := mix(0x102e41, 0x3b8586, fy/126)
		for x := 0; x < c.w; x++ {
			fx := float64(x) / scale
			dx, dy := fx-float64(mx), fy-float64(my)
			col := mix(base, 0x9ac9af, 0.35*math.Exp(-(dx*dx+dy*dy)/7600))
			col = mix(col, 0xffdf98, 0.18*math.Exp(-(dx*dx+dy*dy)/900))
			data[y*c.w+x] = uint32(col)
		}
	}
	for i := 0; i < 142; i++ {
		x := w - rnd.IntN(min(620, w))
		y := rnd.IntN(91)
		if i%12 == 0 {
			c.line(0xffedc1, 1, x-2, y, x+2, y)
			c.line(0xffedc1, 1, x, y-2, x, y+2)
		} else {
			c.ellipse(x, y, 1+rnd.IntN(2), 1+rnd.IntN(2), mix(0x49818a, 0xfff4d3, rnd.Float64()))
		}
	}
	// 月牙由两段圆弧组成，保留背景色。
	var moon []int
	for i := 0; i <= 40; i++ {
		a := (0.12 + 1.35*float64(i)/40) * math.Pi
		moon = append(moon, mx+int(math.Round(21*math.Cos(a))), my+int(math.Round(21*math.Sin(a))))
	}
	for i := 0; i <= 30; i++ {
		a := (1.32 - 0.99*float64(i)/30) * math.Pi
		moon = append(moon, mx+9+int(math.Round(19*math.Cos(a))), my-8+int(math.Round(19*math.Sin(a))))
	}
	c.poly(0xffe7a4, moon...)
	for _, p := range []point{{int32(w - 382), 33}, {int32(w - 267), 20}} {
		x, y := int(p.X), int(p.Y)
		c.line(0xb7d3c2, 1, x-25, y+9, x, y)
		c.line(0xffefc9, 1.6, x-3, y+1, x, y)
	}
	// 多层山脊和水面。
	for j, col := range []int{0x3f7379, 0x2a5c66, 0x1d4854} {
		v := []int{w, h}
		for k := 0; k < w+15; k += 12 {
			y := 68 + j*19 + int(12*math.Sin(float64(k+j*48)/34)+7*math.Cos(float64(k+92*j)/17)) + rnd.IntN(7)
			v = append(v, w-k, y)
		}
		v = append(v, 0, h)
		c.poly(col, v...)
	}
	for i := 0; i < 145; i++ {
		x := w - rnd.IntN(min(w, 625))
		c.pine(x, 122+rnd.IntN(5), 12+rnd.IntN(26), 0x173f4a)
	}
	c.gradient(0, 121, w, h-121, 0x38747a, 0x153947, true)
	for i := 0; i < 150; i++ {
		x := w - rnd.IntN(min(w, 545))
		y := 122 + rnd.IntN(h-122)
		c.fill(x, y, rnd.IntN(22)+2, 1, mix(0x1e4854, 0x488481, rnd.Float64()))
	}
	for i := 0; i < 29; i++ {
		x := w - 346 + rnd.IntN(58)
		c.fill(x, 122+rnd.IntN(37), 3+rnd.IntN(24), 1, mix(0x397074, 0x96bbaa, rnd.Float64()))
	}
	for i := 0; i < 45; i++ {
		k := 410 + rnd.IntN(206)
		c.pine(w-k, 139+rnd.IntN(18), 26+rnd.IntN(55), 0x123543)
	}
	c.poly(0x102e39, 0, h, 0, 116, w-508, 115, w-455, 127, w-406, 138, w-358, 148, w-395, 151, w-334, 160, w-314, h)
	c.poly(0x102a36, w, h, w-351, h, w-311, 159, w-325, 156, w-288, 151, w-268, 142, w-230, 136, w-150, 127, w-86, 122, w, 125)
	for _, p := range [][2]int{{22, 146}, {58, 107}, {89, 83}, {115, 98}, {147, 62}, {169, 58}, {288, 46}, {405, 77}, {434, 101}, {495, 126}} {
		c.pine(w-p[0], 148, p[1], 0x102e39)
	}
	// 暖光落在营地和帐篷上。
	fx, fy := w-219, 144
	for i := 44; i >= 1; i-- {
		t := math.Pow(1-float64(i)/45, 2)
		c.ellipse(fx-i*2, fy-5-i/3, 4*i, 2*i/3+2, mix(0x102b35, 0xbe6834, t))
	}
	tx := w - 175
	c.line(0xa68c62, 1, tx, 86, tx-39, 139)
	c.line(0xa68c62, 1, tx+44, 86, tx+92, 140)
	c.poly(0xef9240, tx-31, 137, tx, 83, tx+49, 88, tx+75, 133, tx+24, 138)
	c.poly(0xffc765, tx-31, 137, tx, 83, tx+26, 138)
	c.poly(0xfaaa45, tx, 84, tx+48, 89, tx+73, 130, tx+26, 136)
	c.poly(0xd87636, tx+10, 98, tx+42, 125, tx+71, 130, tx+75, 134, tx+25, 138)
	c.poly(0x502e28, tx-21, 136, tx, 91, tx+14, 136)
	c.poly(0x251f26, tx-21, 136, tx, 91, tx-4, 136)
	c.poly(0xffe39b, tx-4, 136, tx, 91, tx+5, 135)
	c.line(0xffda78, 1.6, tx-30, 136, tx, 83, tx+49, 88)
	c.line(0x7b4b32, 1.4, tx-4, 77, tx+1, 83, tx+5, 78)
	c.line(0xaf6535, 1, tx+19, 86, tx+47, 135)
	for i := 0; i < 32; i++ {
		x := fx + rnd.IntN(62) - 31
		y := fy - rnd.IntN(42) - 5
		c.ellipse(x, y, 2, 2, mix(0xcd7740, 0xffef9e, rnd.Float64()))
	}
	c.fire(fx, fy)
	c.line(0x231f25, 5, fx-32, fy-3, fx-58, fy-1)
	c.circle(fx-32, fy-3, 3, 0xa46039)
	for _, p := range [][2]int{{4, 177}, {36, 148}, {74, 116}, {299, 79}, {320, 50}, {392, 67}, {461, 111}} {
		c.pine(w-p[0], h+7, p[1], 0x0a2330)
	}
	for i := 0; i < 78; i++ {
		x := w - rnd.IntN(294)
		y := h - rnd.IntN(9)
		c.line(0x0a2330, 1.5, x-3, y-6, x, y, x+1, y-8)
	}
	// 左侧过渡给标题留出稳定的对比度。
	gp("Flush", c.g, 1)
	gd("GdiFlush")
	for y := 0; y < c.h; y++ {
		for x := 0; x < c.w; x++ {
			t := max(0, min(1, (float64(c.w-x)/scale-347)/231))
			col := int(data[y*c.w+x])
			if t > 0 {
				col = mix(col, mix(0x153748, 0x112f3d, float64(y)/float64(c.h)), t*t*(3-2*t))
			}
			rad := float64(c.s(16))
			dx := rad - float64(min(x, c.w-1-x)) - .5
			dy := rad - float64(min(y, c.h-1-y)) - .5
			if dx > 0 && dy > 0 {
				col = mix(col, background, math.Hypot(dx, dy)-rad+.5)
			}
			data[y*c.w+x] = uint32(col)
		}
	}
	return c
}
