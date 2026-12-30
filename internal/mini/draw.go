package mini

import (
	"math"
	"strconv"
)

// inker writes text. On Windows that's GDI, and in tests something simpler.
type inker interface {
	width(s string, px int, bold bool) int
	// ink gives how covered each pixel of the text is, 0 to 255, in rows of w.
	// Its middle row is the middle of a capital letter.
	ink(s string, px int, bold bool) (cover []byte, w, h int)
}

type rgb struct{ r, g, b float32 }

func hex(s string, or rgb) rgb {
	if len(s) != 7 || s[0] != '#' {
		return or
	}
	v, err := strconv.ParseUint(s[1:], 16, 24)
	if err != nil {
		return or
	}
	return rgb{float32(v >> 16), float32(v >> 8 & 255), float32(v & 255)}
}

// paints are the colours of LookyLook's own look. Until the page has sent them,
// they are those of the look it starts with.
type paints struct {
	panel, ink, dim, lag, ok rgb
	row                      map[string]rgb
}

func (p Prefs) paints() paints {
	c := func(k, or string) rgb { return hex(p.Colours[k], hex(or, rgb{})) }
	return paints{panel: c("panel", "#111929"), ink: c("ink", "#f3f7fe"), dim: c("ink2", "#aeb8cb"), lag: c("lag", "#ff7a2b"), ok: c("ok", "#3ddc84"), row: map[string]rgb{
		"cpu": c("r-c", "#66afff"), "gpu": c("r-g", "#79ef8f"), "mem": c("r-m", "#a287fe"), "disk": c("r-d", "#d97adf"), "net": c("r-n", "#17d1ed"), "ping": c("r-x", "#16d4b7"), "fps": c("r-x", "#16d4b7")}}
}

// sheet is a picture as Windows takes it for a see-through window: blue, green,
// red, and how solid, with the colours already multiplied by that.
type sheet struct {
	w, h int
	pix  []byte
}

func (s *sheet) dot(x, y int, c rgb, a float32) {
	if a <= 0 || x < 0 || y < 0 || x >= s.w || y >= s.h {
		return
	}
	a = min(a, 1)
	p := s.pix[(y*s.w+x)*4:][:4]
	mix := func(b *byte, v float32) { *b = byte(min(255, v*a+float32(*b)*(1-a)+.5)) }
	mix(&p[0], c.b)
	mix(&p[1], c.g)
	mix(&p[2], c.r)
	mix(&p[3], 255)
}

func hyp(x, y float32) float32 { return float32(math.Sqrt(float64(x*x + y*y))) }

// away is how far a point is outside a rounded box, negative inside.
func away(px, py, x, y, w, h, r float32) float32 {
	qx, qy := float32(math.Abs(float64(px-x-w/2)))-w/2+r, float32(math.Abs(float64(py-y-h/2)))-h/2+r
	return hyp(max(qx, 0), max(qy, 0)) + min(max(qx, qy), 0) - r
}

func (s *sheet) box(x, y, w, h, r float32, c rgb, a float32) {
	for j := int(y); j < int(y+h+1); j++ {
		flat := float32(j) >= y+r+1 && float32(j) <= y+h-r-2 // no corner in this row
		for i := int(x); i < int(x+w+1); i++ {
			if (flat || float32(i) >= x+r+1 && float32(i) <= x+w-r-2 && float32(j) >= y+1 && float32(j) <= y+h-2) && float32(i) >= x+1 && float32(i) <= x+w-2 {
				s.dot(i, j, c, a)
				continue
			}
			s.dot(i, j, c, a*max(0, min(.5-away(float32(i)+.5, float32(j)+.5, x, y, w, h, r), 1)))
		}
	}
}

// rim draws the line around a rounded box, on its inside.
func (s *sheet) rim(x, y, w, h, r, thick float32, c rgb, a float32) {
	for j := int(y); j < int(y+h+1); j++ {
		in := thick + 2 // where a row has only its two ends to draw
		if float32(j) < y+r+1 || float32(j) > y+h-r-2 {
			in = r + 1
		}
		mid := float32(j) >= y+thick+2 && float32(j) <= y+h-thick-3
		for i := int(x); i < int(x+w+1); i++ {
			if mid && float32(i) > x+in && float32(i) < x+w-in-2 {
				i = int(x + w - in - 2)
			}
			d := away(float32(i)+.5, float32(j)+.5, x, y, w, h, r)
			s.dot(i, j, c, a*max(0, min(.5-d, 1))*max(0, min(d+thick+.5, 1)))
		}
	}
}

func (s *sheet) stroke(x0, y0, x1, y1, thick float32, c rgb) {
	s.lines([][2]float32{{x0, y0}, {x1, y1}}, thick, c)
}

// lines draws one connected line. Every pixel takes the nearest piece, so joints
// don't show as darker spots.
func (s *sheet) lines(pts [][2]float32, thick float32, c rgb) {
	if len(pts) < 2 {
		return
	}
	lx, ly, hx, hy := pts[0][0], pts[0][1], pts[0][0], pts[0][1]
	for _, p := range pts {
		lx, ly, hx, hy = min(lx, p[0]), min(ly, p[1]), max(hx, p[0]), max(hy, p[1])
	}
	var close []int
	for x := int(lx - thick - 1); x <= int(hx+thick+1); x++ {
		close = close[:0] // the pieces that can reach this column
		for i := 1; i < len(pts); i++ {
			if a, b := pts[i-1], pts[i]; min(a[0], b[0])-thick-1 <= float32(x)+.5 && max(a[0], b[0])+thick+1 >= float32(x)+.5 {
				close = append(close, i)
			}
		}
		for y := int(ly - thick - 1); y <= int(hy+thick+1); y++ {
			px, py, near := float32(x)+.5, float32(y)+.5, float32(1e9)
			for _, i := range close {
				a, b := pts[i-1], pts[i]
				dx, dy := b[0]-a[0], b[1]-a[1]
				t := float32(0)
				if l := dx*dx + dy*dy; l > 0 {
					t = max(0, min(((px-a[0])*dx+(py-a[1])*dy)/l, 1))
				}
				near = min(near, hyp(px-a[0]-t*dx, py-a[1]-t*dy))
			}
			s.dot(x, y, c, thick/2+.5-near)
		}
	}
}

// graph draws a minute as a line with a soft fill under it.
func (s *sheet) graph(x, y, w, h float32, v []float32, thick float32, c rgb) {
	var run [][2]float32
	flush := func() {
		for i := 1; i < len(run); i++ {
			a, b := run[i-1], run[i]
			for px := int(math.Ceil(float64(a[0]) - .5)); float32(px)+.5 < b[0]; px++ {
				top := a[1] + (b[1]-a[1])*(float32(px)+.5-a[0])/(b[0]-a[0])
				for py := int(top); float32(py) < y+h; py++ {
					s.dot(px, py, c, .30*min(1, float32(py)+1-top)*(1-(float32(py)-y)/h*.75))
				}
			}
		}
		s.lines(run, thick, c)
		run = run[:0]
	}
	for i, n := range v {
		if n < 0 {
			flush()
			continue
		}
		run = append(run, [2]float32{x + float32(i)*w/float32(len(v)-1), y + (h-thick)*(1-n) + thick/2})
	}
	flush()
}

type face struct {
	*sheet
	in inker
}

// text writes s with its middle on y and gives its width. side 0 starts at x, 1 ends there.
func (f face) text(s string, x, y, px int, bold bool, side int, c rgb) int {
	cover, w, h := f.in.ink(s, px, bold)
	if side == 1 {
		x -= w
	}
	for j := 0; j < h; j++ {
		for i := 0; i < w; i++ {
			if a := cover[j*w+i]; a > 0 {
				f.dot(x+i, y-h/2+j, c, float32(a)/255)
			}
		}
	}
	return w
}

// cut shortens s until it fits.
func cut(in inker, s string, px int, bold bool, room int) string {
	if in.width(s, px, bold) <= room {
		return s
	}
	r := []rune(s)
	for len(r) > 1 {
		r = r[:len(r)-1]
		if t := string(r) + "…"; r[len(r)-1] != ' ' && in.width(t, px, bold) <= room {
			return t
		}
	}
	return "…"
}

// plan is where things are, in pixels.
type plan struct {
	w, h             int
	open, shut       rect // the two buttons that show under the pointer
	pad, head, row   int
	tag, graph, gap  int
	small, big       int
	col              [3]int // right edges of the columns
	right, graphLeft int
}

var sizes = [3]float32{.86, 1, 1.24}

// arrange works out the size. It depends on which rows there are and never on
// their numbers, so the window doesn't twitch every second.
func arrange(in inker, v view, p Prefs, dpi int) plan {
	k := sizes[p.Size] * float32(dpi) / 96
	n := func(x float32) int { return int(x*k + .5) }
	l := plan{pad: n(12), head: n(25), row: n(22), gap: n(9), small: n(11.5), big: n(14)}
	for _, r := range Rows {
		l.tag = max(l.tag, in.width(r.Tag, l.small, false))
	}
	if p.Graphs {
		l.graph = n(58)
	}
	l.graphLeft = l.pad + l.tag + l.gap
	x := l.graphLeft
	if p.Graphs {
		x += l.graph
	}
	from := x
	for i, widest := range []string{"100%", "100°", "≈188 W"} {
		if v.cols[i] {
			x += l.gap + in.width(widest, l.big, true)
			l.col[i] = x
		}
	}
	l.right = x
	for _, r := range v.lines { // the widest that each of these can be
		if w := map[string]string{"mem": "88.8 of 128 GB", "disk": "100% busy", "net": "↓ 888.8 MB/s", "ping": "888 ms", "fps": "888"}[r.key]; w != "" {
			l.right = max(l.right, from+l.gap+in.width(w, l.big, true))
		}
	}
	if d := l.right - x; d > 0 { // the columns end where the rows end
		for i := range l.col {
			if l.col[i] > 0 {
				l.col[i] += d
			}
		}
	}
	l.w = l.right + l.pad
	l.h = l.pad*3/4 + l.head + l.row*len(v.lines) + l.pad*3/4
	b := n(24)
	l.shut = rect{l.w - l.pad/2 - b, l.pad/2 + n(1), b, b}
	l.open = rect{l.shut[0] - b, l.shut[1], b, b}
	return l
}

type rect [4]int // x, y, width, height

func (r rect) has(x, y int) bool { return x >= r[0] && y >= r[1] && x < r[0]+r[2] && y < r[1]+r[3] }

// draw paints everything. over is what the pointer is on: "" nothing, "body" the
// window, "open" or "shut" a button.
func draw(s *sheet, in inker, v view, p Prefs, l plan, dpi int, over string) {
	clear(s.pix)
	c, f := p.paints(), face{s, in}
	k := sizes[p.Size] * float32(dpi) / 96
	W, H, rad := float32(l.w), float32(l.h), 14*k
	solid := float32(p.Solid) / 100
	if over != "" {
		solid = max(solid, .92) // easier to read and to grab while the pointer is on it
	}
	s.box(0, 0, W, H, rad, c.panel, solid)
	edge, strong := c.ink, float32(.13)
	if v.lag {
		edge, strong = c.lag, .95
	}
	s.rim(0, 0, W, H, rad, max(1, k), edge, strong)

	y := l.pad*3/4 + l.head/2 - int(2*k)
	dot, ink := c.ok, c.dim
	if v.lag {
		dot, ink = c.lag, c.lag
	} else if v.quiet {
		dot = c.dim
	}
	d := 7 * k
	s.box(float32(l.pad), float32(y)-d/2, d, d, d/2, dot, 1)
	left, room := l.pad+int(d+7*k), l.right
	if over != "" {
		room = l.open[0] - int(4*k)
		for name, b := range map[string]rect{"open": l.open, "shut": l.shut} {
			col := c.dim
			if over == name {
				s.box(float32(b[0]), float32(b[1]), float32(b[2]), float32(b[3]), 7*k, c.ink, .16)
				col = c.ink
			}
			x0, y0, a, t := float32(b[0])+float32(b[2])/2, float32(b[1])+float32(b[3])/2, 4*k, 1.4*k
			if name == "shut" {
				s.stroke(x0-a, y0-a, x0+a, y0+a, t, col)
				s.stroke(x0-a, y0+a, x0+a, y0-a, t, col)
			} else { // two corners that pull apart
				s.lines([][2]float32{{x0, y0 - a}, {x0 + a, y0 - a}, {x0 + a, y0}}, t, col)
				s.lines([][2]float32{{x0, y0 + a}, {x0 - a, y0 + a}, {x0 - a, y0}}, t, col)
				s.stroke(x0+a, y0-a, x0-a, y0+a, t, col)
			}
		}
	}
	f.text(cut(in, v.say, l.small, v.lag, room-left), left, y, l.small, v.lag, 0, ink)

	for i, r := range v.lines {
		y := l.pad*3/4 + l.head + l.row*i + l.row/2
		col := c.row[r.key]
		f.text(r.tag, l.pad, y, l.small, false, 0, c.dim)
		if p.Graphs {
			h := float32(l.row) * .64
			s.graph(float32(l.graphLeft), float32(y)-h/2, float32(l.graph), h, r.past, 1.4*k, col)
		}
		ink := c.ink
		if r.bad {
			ink = c.lag
		}
		if r.text != "" {
			f.text(r.text, l.right, y, l.big, true, 1, ink)
			continue
		}
		for j, t := range r.cells {
			if t == "" || l.col[j] == 0 {
				continue
			}
			if j == 0 {
				f.text(t, l.col[j], y, l.big, true, 1, ink)
			} else {
				f.text(t, l.col[j], y, l.big, false, 1, c.dim)
			}
		}
	}
}
