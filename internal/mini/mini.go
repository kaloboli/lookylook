// Package mini is the small window that stays on top of everything. The recorder
// draws it itself, pixel by pixel, instead of showing a page: a page would cost
// some 70 MB for a few numbers.
package mini

import (
	"fmt"
	"math"
	"slices"

	"lookylook/internal/hub"
	"lookylook/internal/model"
	"lookylook/internal/store"
)

// Prefs is how the person set it up, kept in mini.json.
type Prefs struct {
	Hide    []string          `json:"hide"`              // rows switched off, so that a new row in a later version shows
	Graphs  bool              `json:"graphs"`            // the last minute beside each number
	Size    int               `json:"size"`              // 0 small, 1 medium, 2 large
	Solid   int               `json:"solid"`             // how solid the panel behind the text is, in percent
	Through bool              `json:"through"`           // clicks go to whatever is underneath
	At      []int             `json:"at"`                // left, top, right and bottom where it was last put, nothing before that
	Colours map[string]string `json:"colours,omitempty"` // the look chosen for LookyLook, see Dress
}

func (p Prefs) shows(row string) bool { return !slices.Contains(p.Hide, row) }

func (p *Prefs) flip(row string) {
	if i := slices.Index(p.Hide, row); i >= 0 {
		p.Hide = slices.Delete(slices.Clone(p.Hide), i, i+1)
	} else if len(p.Hide) < len(Rows)-1 { // the last one stays, or nothing would be left
		p.Hide = append(slices.Clone(p.Hide), row)
	}
}

// Fresh is how it looks before anyone changes a thing.
func Fresh() Prefs { return Prefs{Hide: []string{"disk"}, Graphs: true, Size: 1, Solid: 94} }

func (p Prefs) tidy() Prefs {
	p.Size = max(0, min(p.Size, 2))
	p.Solid = max(20, min(p.Solid, 100))
	if len(p.At) != 4 {
		p.At = nil
	}
	return p
}

// Rows are the readings there can be, in the order they are shown.
var Rows = []struct{ Key, Tag, Name string }{
	{"cpu", "CPU", "Processor"}, {"gpu", "GPU", "Graphics card"}, {"mem", "RAM", "Memory"}, {"disk", "Disk", "Disk"},
	{"net", "Net", "Network"}, {"ping", "Ping", "Ping"}, {"fps", "FPS", "Frames, while a game draws them"},
}

// line is one row as it is drawn. Cells stand in columns from the left: load,
// temperature, power. A row that isn't about a part of the PC has one text instead.
type line struct {
	key, tag string
	cells    [3]string
	text     string
	bad      bool
	past     []float32 // the last minute, 0 to 1, or -1 where nothing is known
}

// view is everything on it at one moment.
type view struct {
	t     int64
	say   string
	lag   bool
	quiet bool // nothing is being recorded
	lines []line
	cols  [3]bool // columns in use
}

const minute = 60

// look reads the last minute and the latest lag from the hub.
func look(h *hub.Hub, p Prefs, now int64) view {
	var past []model.Tick
	h.Recent(func(r *store.Recent) {
		if r.Empty() {
			return
		}
		from := r.Last.T - (minute-1)*1000
		r.Base(func(t *model.Tick) {
			if t.T >= from {
				past = append(past, *t)
			}
		})
	})
	v := show(past, p)
	oldest := now
	h.Recent(func(r *store.Recent) {
		if !r.Empty() {
			oldest = r.First()
		}
	})
	if o := h.Store().Oldest(); o > 0 {
		oldest = min(oldest, o)
	}
	v.say, v.lag = verdict(h.Incidents(), now, oldest)
	if len(past) == 0 {
		v.say, v.lag, v.quiet = "Starting", false, true
	} else if now-v.t > 6000 {
		v.say, v.lag, v.quiet = "Not recording", false, true
	}
	return v
}

func watts(w float32, guess bool) string {
	switch {
	case w <= 0:
		return ""
	case guess:
		return fmt.Sprintf("≈%.0f W", w)
	}
	return fmt.Sprintf("%.0f W", w)
}

func warm(c float32) string {
	if c <= 0 {
		return ""
	}
	return fmt.Sprintf("%.0f°", c)
}

func rate(v float32) string {
	switch {
	case v >= 1e6:
		return fmt.Sprintf("%.1f MB/s", v/1e6)
	case v >= 1e3:
		return fmt.Sprintf("%.0f KB/s", v/1e3)
	}
	return fmt.Sprintf("%.0f B/s", max(v, 0))
}

// ping is the answer from the internet, the second address standing in for a
// silent first one. -1 is lost, -2 not asked.
func ping(t *model.Tick) float32 {
	if t.PN == -1 && t.P2 > 0 {
		return t.P2
	}
	return t.PN
}

func show(past []model.Tick, p Prefs) (v view) {
	if len(past) == 0 {
		return v
	}
	t := &past[len(past)-1]
	v.t = t.T
	trail := func(top float32, of func(t *model.Tick) float32) []float32 {
		out := make([]float32, minute)
		for i := range out {
			out[i] = -1
		}
		for i := range past {
			if at := minute - 1 - int((t.T-past[i].T)/1000); at >= 0 {
				out[at] = of(&past[i])
			}
		}
		if top == 0 { // no natural end of the scale
			for _, x := range out {
				top = max(top, x*1.15)
			}
		}
		for i, x := range out {
			if x >= 0 && top > 0 {
				out[i] = min(x/top, 1)
			}
		}
		return out
	}
	for _, r := range Rows {
		if !p.shows(r.Key) {
			continue
		}
		l := line{key: r.Key, tag: r.Tag}
		switch r.Key {
		case "cpu":
			l.cells = [3]string{fmt.Sprintf("%.0f%%", t.CPU), warm(t.CpuT), watts(t.CpuW, t.CpuE)}
			l.past = trail(100, func(t *model.Tick) float32 { return t.CPU })
		case "gpu":
			l.cells = [3]string{fmt.Sprintf("%.0f%%", t.GPU), warm(t.GpuT), watts(t.GpuW, false)}
			l.past = trail(100, func(t *model.Tick) float32 { return t.GPU })
		case "mem":
			if t.MTot <= 0 {
				continue
			}
			l.text = fmt.Sprintf("%.1f of %.0f GB", t.Mem/1024, t.MTot/1024)
			l.past = trail(100, func(t *model.Tick) float32 { return t.Mem / max(t.MTot, 1) * 100 })
		case "disk":
			l.text = fmt.Sprintf("%.0f%% busy", t.DAct)
			l.past = trail(100, func(t *model.Tick) float32 { return t.DAct })
		case "net":
			l.text = "↓ " + rate(t.NI)
			if t.NO > t.NI {
				l.text = "↑ " + rate(t.NO)
			}
			l.past = trail(0, func(t *model.Tick) float32 { return max(t.NI, t.NO, 0) })
		case "ping": // while pings get lost only every fifth second is asked, so the last answer stands in between
			last := float32(-2)
			for i := len(past) - 1; i >= 0 && t.T-past[i].T < 8000 && last == -2; i-- {
				last = ping(&past[i])
			}
			switch {
			case last == -2:
				continue // switched off
			case last < 0:
				l.text, l.bad = "lost", true
			case last < 10:
				l.text = fmt.Sprintf("%.1f ms", last)
			default:
				l.text = fmt.Sprintf("%.0f ms", last)
			}
			l.past = trail(0, func(t *model.Tick) float32 { return max(ping(t), -1) })
		case "fps":
			// The row stays for the whole minute, or it would come and go with every menu.
			seen := slices.ContainsFunc(past, func(t model.Tick) bool { return t.FPS > 0 })
			if !seen {
				continue
			}
			l.text = "–"
			if t.FPS > 0 {
				l.text = fmt.Sprintf("%.0f", t.FPS)
			}
			l.past = trail(0, func(t *model.Tick) float32 { return t.FPS })
		}
		v.lines = append(v.lines, l)
	}
	for i := range past { // a column stays while it had anything in the last minute, so that nothing jumps
		cpu, gpu := p.shows("cpu"), p.shows("gpu")
		v.cols[0] = cpu || gpu
		v.cols[1] = v.cols[1] || cpu && past[i].CpuT > 0 || gpu && past[i].GpuT > 0
		v.cols[2] = v.cols[2] || cpu && past[i].CpuW > 0 || gpu && past[i].GpuW > 0
	}
	return v
}

// felt are the kinds of lag that end a smooth stretch, the same as on the Board.
var felt = map[string]bool{"stutter": true, "freeze": true, "hang": true, "net": true, "restart": true}

// verdict is the Board's headline in a few words: what just went wrong, or for how
// long nothing did.
func verdict(incs []*model.Incident, now, since int64) (string, bool) {
	for i := len(incs) - 1; i >= 0; i-- {
		n := incs[i]
		if n.Vote < 0 || !n.Counts() || len(n.Causes) > 0 && n.Causes[0].Kind == "unanswered" {
			continue
		}
		if now-n.T1 < 60_000 && !n.Arch {
			if len(n.Causes) > 0 {
				return n.Causes[0].Text, true
			}
			return n.Title, true
		}
		if felt[n.Kind] {
			since = max(since, n.T1)
			break
		}
	}
	return "Smooth for " + ago(now-since), false
}

func ago(ms int64) string {
	s := max(0, int64(math.Round(float64(ms)/1000)))
	switch {
	case s < 60:
		return fmt.Sprintf("%d s", s)
	case s < 3600:
		return fmt.Sprintf("%d min", s/60)
	case s < 2*86400:
		return fmt.Sprintf("%d h", s/3600)
	}
	return fmt.Sprintf("%d days", s/86400)
}

// spot is where a window of w by h goes. It holds on to the corner of the screen
// it was put nearest to, so it grows away from the edge, and it always lies on
// the screen: the one it was put on may be gone. gap is the space it leaves when
// nobody has moved it yet.
func spot(at []int, w, h, gap int, screen, work [4]int32) (x, y int) {
	if len(at) != 4 {
		return int(work[2]) - w - gap, int(work[1]) + gap
	}
	x, y = at[0], at[1]
	if at[0]+at[2] > int(screen[0]+screen[2]) {
		x = at[2] - w
	}
	if at[1]+at[3] > int(screen[1]+screen[3]) {
		y = at[3] - h
	}
	x = max(int(screen[0]), min(x, int(screen[2])-w))
	y = max(int(screen[1]), min(y, int(screen[3])-h))
	return x, y
}

// snap moves a window that is being dragged to the edge it comes close to.
func snap(r, work [4]int32, near, gap int32) [4]int32 {
	w, h := r[2]-r[0], r[3]-r[1]
	close := func(a, b int32) bool { return a-b < near && b-a < near }
	if to := work[0] + gap; close(r[0], to) {
		r[0] = to
	} else if to := work[2] - gap - w; close(r[0], to) {
		r[0] = to
	}
	if to := work[1] + gap; close(r[1], to) {
		r[1] = to
	} else if to := work[3] - gap - h; close(r[1], to) {
		r[1] = to
	}
	r[2], r[3] = r[0]+w, r[1]+h
	return r
}

// Names of the colours the page may send, see dress in ui/looks.js.
var dyes = []string{"panel", "ink", "ink2", "lag", "ok", "r-c", "r-g", "r-m", "r-d", "r-n", "r-x"}

func dressed(in map[string]string) map[string]string {
	out := map[string]string{}
	for _, k := range dyes {
		if v := in[k]; hex(v, rgb{-1, 0, 0}).r >= 0 {
			out[k] = v
		}
	}
	return out
}
