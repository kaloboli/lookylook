package mini

import (
	"fmt"
	"testing"

	"lookylook/internal/model"
)

// blocks writes every letter as a full box, which is enough to see where text ends up.
type blocks struct{}

func (blocks) width(s string, px int, bold bool) int { return len([]rune(s)) * px * 6 / 10 }
func (b blocks) ink(s string, px int, bold bool) ([]byte, int, int) {
	w := b.width(s, px, bold)
	out := make([]byte, w*px)
	for i := range out {
		out[i] = 255
	}
	return out, w, px
}

func past(n int, f func(i int, t *model.Tick)) (l []model.Tick) {
	for i := range n {
		t := model.Tick{T: int64(1000+i) * 1000, CPU: 20, GPU: 50, Mem: 14000, MTot: 32000, NI: 5e5, PN: 14}
		if f != nil {
			f(i, &t)
		}
		l = append(l, t)
	}
	return l
}

func find(v view, key string) *line {
	for i := range v.lines {
		if v.lines[i].key == key {
			return &v.lines[i]
		}
	}
	return nil
}

func TestRows(t *testing.T) {
	v := show(past(80, nil)[20:], Fresh())
	if find(v, "disk") != nil || find(v, "fps") != nil {
		t.Error("disk is off, and no game is drawing, yet there is a row")
	}
	if v.cols != [3]bool{true, false, false} {
		t.Errorf("columns without a reading: %v", v.cols)
	}
	if c := find(v, "mem"); c == nil || c.text != "13.7 of 31 GB" {
		t.Errorf("memory: %+v", c)
	}
	// readings that come and go don't move anything
	v = show(past(60, func(i int, t *model.Tick) {
		if i < 50 {
			t.CpuT, t.GpuW, t.FPS = 60, 180, 120
		}
	}), Fresh())
	if v.cols != [3]bool{true, true, true} {
		t.Errorf("a column went away within the minute: %v", v.cols)
	}
	if f := find(v, "fps"); f == nil || f.text != "–" {
		t.Errorf("frames: %+v", f)
	}
	// a lost ping, with the seconds that aren't asked in between
	v = show(past(60, func(i int, t *model.Tick) {
		if i >= 50 {
			t.PN = -2
			if i%5 == 0 {
				t.PN = -1
			}
		}
	}), Fresh())
	if p := find(v, "ping"); p == nil || p.text != "lost" || !p.bad {
		t.Errorf("lost ping: %+v", p)
	}
	v = show(past(60, func(i int, t *model.Tick) { t.PN = -2 }), Fresh())
	if find(v, "ping") != nil {
		t.Error("ping is switched off, yet it has a row")
	}
	if w := show(past(60, func(i int, t *model.Tick) { t.CpuW, t.CpuE = 35, true }), Fresh()); find(w, "cpu").cells[2] != "≈35 W" {
		t.Error("an estimate has to say so")
	}
}

func TestVerdict(t *testing.T) {
	const now = 10_000_000
	in := func(kind string, end int64, f func(i *model.Incident)) *model.Incident {
		i := &model.Incident{Kind: kind, Title: "Stutter", T0: end - 1000, T1: end, Causes: []model.Cause{{Text: "Steam kept the disk busy"}}}
		if f != nil {
			f(i)
		}
		return i
	}
	for _, c := range []struct {
		name string
		l    []*model.Incident
		say  string
		lag  bool
	}{
		{"nothing", nil, "Smooth for 2 h", false},
		{"just now", []*model.Incident{in("stutter", now-5000, nil)}, "Steam kept the disk busy", true},
		{"a while ago", []*model.Incident{in("stutter", now-300_000, nil)}, "Smooth for 5 min", false},
		{"false alarm", []*model.Incident{in("stutter", now-5000, func(i *model.Incident) { i.Vote = -1 })}, "Smooth for 2 h", false},
		{"normal use", []*model.Incident{in("stutter", now-5000, func(i *model.Incident) { i.Aside = "It is in front" })}, "Smooth for 2 h", false},
		{"pings only", []*model.Incident{in("net", now-5000, func(i *model.Incident) { i.Causes[0].Kind = "unanswered" })}, "Smooth for 2 h", false},
		{"archived", []*model.Incident{in("stutter", now-30_000, func(i *model.Incident) { i.Arch = true })}, "Smooth for 30 s", false},
	} {
		if say, lag := verdict(c.l, now, now-2*3600_000); say != c.say || lag != c.lag {
			t.Errorf("%s: %q %v", c.name, say, lag)
		}
	}
}

// Every size, with and without graphs: nothing leaves the window, and the size
// stays the same whatever the numbers are.
func TestLayout(t *testing.T) {
	low := show(past(60, func(i int, t *model.Tick) { t.CPU, t.GPU, t.CpuT, t.GpuT, t.CpuW, t.GpuW, t.FPS = 1, 0, 9, 9, 1, 1, 9 }), Prefs{})
	high := show(past(60, func(i int, t *model.Tick) {
		t.CPU, t.GPU, t.CpuT, t.GpuT, t.CpuW, t.GpuW, t.FPS, t.NI, t.PN, t.CpuE = 100, 100, 100, 100, 180, 180, 240, 880e6, 800, true
	}), Prefs{})
	for size := range 3 {
		for _, dpi := range []int{96, 144, 192} {
			for _, graphs := range []bool{true, false} {
				p := Prefs{Size: size, Solid: 80, Graphs: graphs}
				name := fmt.Sprint(size, dpi, graphs)
				a, b := arrange(blocks{}, low, p, dpi), arrange(blocks{}, high, p, dpi)
				if a != b {
					t.Errorf("%s: the numbers change the layout: %+v %+v", name, a, b)
				}
				for i, c := range []string{"100%", "100°", "≈180 W"} {
					from := b.graphLeft + b.graph
					if i > 0 {
						from = b.col[i-1]
					}
					if b.col[i]-(blocks{}).width(c, b.big, true) < from {
						t.Errorf("%s: column %d runs into the one before", name, i)
					}
				}
				if b.col[2] > b.right || b.right >= b.w || b.shut[0]+b.shut[2] > b.w || b.open.has(b.shut[0], b.shut[1]) {
					t.Errorf("%s: something is outside: %+v", name, b)
				}
				s := &sheet{b.w, b.h, make([]byte, b.w*b.h*4)}
				for _, over := range []string{"", "body", "open", "shut"} {
					draw(s, blocks{}, high, p, b, dpi, over)
				}
				if s.pix[3] != 0 {
					t.Errorf("%s: the corner isn't round", name)
				}
				if m := s.pix[(b.h/2*b.w+b.w/2)*4+3]; m < 200 {
					t.Errorf("%s: the middle is too thin: %d", name, m)
				}
			}
		}
	}
}

func TestCut(t *testing.T) {
	if s := cut(blocks{}, "Steam kept the disk busy", 10, false, 60); s != "Steam kep…" {
		t.Errorf("%q", s)
	}
	if s := cut(blocks{}, "Smooth", 10, false, 60); s != "Smooth" {
		t.Errorf("%q", s)
	}
}

func TestPlace(t *testing.T) {
	screen, work := [4]int32{0, 0, 1920, 1080}, [4]int32{0, 0, 1920, 1040}
	at := func(l []int, w, h int, wantX, wantY int) {
		t.Helper()
		if x, y := spot(l, w, h, 16, screen, work); x != wantX || y != wantY {
			t.Errorf("%v at %d x %d goes to %d, %d instead of %d, %d", l, w, h, x, y, wantX, wantY)
		}
	}
	at(nil, 200, 100, 1704, 16)                   // new: top right
	at([]int{10, 10, 210, 110}, 260, 130, 10, 10) // grows away from the corner it is in
	at([]int{1700, 900, 1900, 1000}, 260, 130, 1640, 870)
	at([]int{2500, 300, 2700, 400}, 200, 100, 1720, 300) // its screen is gone
	if r := snap([4]int32{1700, 11, 1900, 111}, work, 14, 8); r != [4]int32{1712, 8, 1912, 108} {
		t.Errorf("snapped to %v", r)
	}
	if r := snap([4]int32{800, 500, 1000, 600}, work, 14, 8); r != [4]int32{800, 500, 1000, 600} {
		t.Errorf("moved in the middle of nowhere: %v", r)
	}
}

func TestRowsAndColoursFromOutside(t *testing.T) {
	p := Fresh()
	for _, r := range Rows {
		if p.shows(r.Key) {
			p.flip(r.Key)
		}
	}
	if len(p.Hide) != len(Rows)-1 {
		t.Errorf("the last row can be switched off: %v", p.Hide)
	}
	c := dressed(map[string]string{"panel": "#102030", "ink": "red", "x": "#ffffff", "lag": "#12345"})
	if len(c) != 1 || c["panel"] != "#102030" {
		t.Errorf("took %v", c)
	}
}

func BenchmarkDraw(b *testing.B) {
	v := show(past(60, func(i int, t *model.Tick) { t.CPU, t.GpuT, t.CpuW = float32(i*7919%23), 60, 40 }), Fresh())
	l := arrange(blocks{}, v, Fresh(), 96)
	s := &sheet{l.w, l.h, make([]byte, l.w*l.h*4)}
	for range b.N {
		draw(s, blocks{}, v, Fresh(), l, 96, "")
	}
}
