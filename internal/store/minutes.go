package store

import (
	"bufio"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"lookylook/internal/model"
)

// Minute is one minute of how things ran: the numbers a change to the PC or the
// router could move. It's small enough to keep for weeks, so that a change made
// today can be held against what was normal before it.
type Minute struct {
	T  int64   `json:"t"`
	N  int     `json:"n"`            // seconds seen
	G  string  `json:"g,omitempty"`  // game in front
	GN int     `json:"gn,omitempty"` // for how many of those seconds
	F  float32 `json:"f,omitempty"`  // frames a second, average
	S  float32 `json:"s,omitempty"`  // the slowest frame of each second, ms, middle one
	H  int     `json:"h,omitempty"`  // hitches
	GB int     `json:"gb,omitempty"` // seconds in which the graphics card was the limit
	Q  float32 `json:"q,omitempty"`  // ping while the line was quiet, ms, middle one
	QN int     `json:"qn,omitempty"`
	L  float32 `json:"l,omitempty"` // ping while the line was busy
	LN int     `json:"ln,omitempty"`
	X  int     `json:"x,omitempty"` // pings lost, out of XN
	XN int     `json:"xn,omitempty"`
	R  float32 `json:"r,omitempty"`  // ping to the router
	RW float32 `json:"rw,omitempty"` // the longest it took in this minute
	RX int     `json:"rx,omitempty"`
	RN int     `json:"rn,omitempty"`
	D  float32 `json:"d,omitempty"` // slowest disk request of each second, ms, middle one
	V  float32 `json:"v,omitempty"` // longest driver hold-up, ms
	Z  int     `json:"z,omitempty"` // seconds in which the whole PC stood still
	W  float32 `json:"w,omitempty"` // watts, processor and graphics card
	B  float32 `json:"b,omitempty"` // most the line carried in a second, bytes
}

const minuteDays = 45

type minAcc struct {
	t          int64
	n, h, gb   int
	z          int
	game       map[string]int
	fps, slow  []float32
	q, l, r, d []float32
	x, xn      int
	rx, rn     int
	v, w, b    float32
	rw         float32
}

// Minutes collects them and keeps them in one file a day.
type Minutes struct {
	mu   sync.Mutex
	dir  string
	acc  *minAcc
	top  float64 // the most this line has carried, fading slowly
	fill string  // progress of the one-time look back
	held func() [][2]int64
}

func NewMinutes(dir string) *Minutes {
	d := filepath.Join(dir, "tune")
	os.MkdirAll(d, 0o755)
	return &Minutes{dir: d}
}

// Back says how far the one-time look back is, and nothing when it's done.
func (m *Minutes) Back() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.fill
}

func (m *Minutes) Add(t *model.Tick) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if r := m.take(t); r != nil {
		m.Write(*r)
	}
}

// take adds a second, and returns the minute before it once that is over.
func (m *Minutes) take(t *model.Tick) (done *Minute) {
	at := t.T / 60000 * 60000
	if m.acc != nil && m.acc.t != at {
		done = m.acc.row()
		m.acc = nil
	}
	if m.acc == nil {
		m.acc = &minAcc{t: at, game: map[string]int{}}
	}
	a := m.acc
	a.n++
	net := float64(t.NI + t.NO)
	m.top = math.Max(m.top*.99998, net)
	busy, quiet := net > 1.5e6 && net > m.top*.4, net < math.Max(3e5, m.top*.05)
	if t.Game != "" && t.FPS > 0 {
		a.game[t.Game]++
		a.fps, a.slow = append(a.fps, t.FPS), append(a.slow, t.FMax)
		a.h += len(t.Hit) / 2
		if t.GPU >= 95 {
			a.gb++
		}
	}
	if p := t.Inet(); p != -2 && p != 0 {
		a.xn++
		switch {
		case p == -1:
			a.x++
		case busy:
			a.l = append(a.l, p)
		case quiet:
			a.q = append(a.q, p)
		}
	}
	if t.PG != -2 && t.PG != 0 {
		a.rn++
		if t.PG == -1 {
			a.rx++
		} else {
			a.r, a.rw = append(a.r, t.PG), max(a.rw, t.PG)
		}
	}
	a.d = append(a.d, t.DLat)
	a.v, a.b = max(a.v, t.DpcMs), max(a.b, float32(net))
	if t.Stall >= 200 {
		a.z++
	}
	a.w += t.CpuW + t.GpuW
	return done
}

func (a *minAcc) row() *Minute {
	r := &Minute{T: a.t, N: a.n, H: a.h, GB: a.gb, Z: a.z, X: a.x, XN: a.xn, RX: a.rx, RN: a.rn, RW: r3(a.rw), V: r3(a.v), B: float32(math.Round(float64(a.b))),
		Q: r3(model.Mid(a.q)), QN: len(a.q), L: r3(model.Mid(a.l)), LN: len(a.l), R: r3(model.Mid(a.r)), D: r3(model.Mid(a.d)), W: r3(a.w / float32(a.n))}
	for g, n := range a.game {
		if n > r.GN {
			r.G, r.GN = g, n
		}
	}
	if len(a.game) == 1 { // two games in one minute can't be told apart here
		var s float32
		for _, f := range a.fps {
			s += f
		}
		r.F, r.S = r3(s/float32(len(a.fps))), r3(model.Mid(a.slow))
	} else {
		r.G, r.GN, r.H, r.GB = "", 0, 0, 0
	}
	return r
}

func r3(v float32) float32 { return float32(math.Round(float64(v)*1000) / 1000) }

func (m *Minutes) path(t int64) string {
	return filepath.Join(m.dir, time.UnixMilli(t).UTC().Format("20060102")+".jsonl")
}

func (m *Minutes) Write(r Minute) {
	f, err := os.OpenFile(m.path(r.T), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	if b, err := json.Marshal(r); err == nil {
		f.Write(append(b, '\n'))
	}
}

func (m *Minutes) Close() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.acc != nil {
		m.Write(*m.acc.row())
		m.acc = nil
	}
}

// Each goes over the recorded minutes in a span, oldest first.
func (m *Minutes) Each(from, to int64, fn func(r *Minute)) {
	const day = 86400_000
	for d := from / day * day; d <= to; d += day {
		p := m.path(d)
		f, err := os.Open(p)
		var rd io.Reader = f
		if err != nil {
			if f, err = os.Open(p + ".gz"); err != nil {
				continue
			}
			z, err := gzip.NewReader(f)
			if err != nil {
				f.Close()
				continue
			}
			rd = z
		}
		for sc := bufio.NewScanner(rd); sc.Scan(); {
			var r Minute
			if json.Unmarshal(sc.Bytes(), &r) == nil && r.T >= from && r.T <= to {
				fn(&r)
			}
		}
		f.Close()
	}
}

// Hold names the spans that Tidy has to leave alone, however old they get.
func (m *Minutes) Hold(spans func() [][2]int64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.held = spans
}

func (m *Minutes) Tidy(now int64) {
	m.mu.Lock()
	held := m.held
	m.mu.Unlock()
	keep := map[string]bool{}
	if held != nil {
		const day = 86400_000
		for _, s := range held() {
			for d := s[0] / day * day; d < s[1]; d += day {
				keep[time.UnixMilli(d).UTC().Format("20060102")] = true
			}
		}
	}
	today, cut := time.UnixMilli(now).UTC().Format("20060102"), time.UnixMilli(now).UTC().AddDate(0, 0, -minuteDays).Format("20060102")
	fs, _ := os.ReadDir(m.dir)
	for _, f := range fs {
		n := f.Name()
		if len(n) < 8 || n[0] != '2' {
			continue
		}
		if p := filepath.Join(m.dir, n); n[:8] < cut && !keep[n[:8]] {
			os.Remove(p)
		} else if n[:8] < today && strings.HasSuffix(n, ".jsonl") {
			Compress(p)
		}
	}
}

// LookBack makes the minutes for what was recorded before this version existed,
// so the week before the first change is there to compare with.
func (m *Minutes) LookBack(st *Store, before int64) {
	mark := filepath.Join(m.dir, "lookback.done")
	if _, err := os.Stat(mark); err == nil {
		return
	}
	from := st.Oldest()
	if from == 0 {
		from = before
	}
	old := &Minutes{dir: m.dir}
	n := 0
	rest := func() { // a week takes a minute or two this way, and nobody notices
		if n++; n%200 == 0 {
			time.Sleep(10 * time.Millisecond)
		}
	}
	st.Each(max(from, before-minuteDays*86400_000), before-1, func(t *model.Tick) { rest(); old.top = math.Max(old.top, float64(t.NI+t.NO)) })
	days := map[string][]Minute{} // in one go for each day, ahead of what was written since the start
	add := func(r *Minute) {
		if r != nil {
			k := old.path(r.T)
			days[k] = append(days[k], *r)
		}
	}
	total := max(before-from, 1)
	for a := from; a < before; a += 6 * 3600_000 {
		st.Each(a, min(a+6*3600_000, before)-1, func(t *model.Tick) { rest(); add(old.take(t)) })
		m.mu.Lock()
		m.fill = fmt.Sprintf("Reading earlier recordings, %d%%", (a-from)*100/total)
		m.mu.Unlock()
	}
	if old.acc != nil {
		add(old.acc.row())
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.top = math.Max(m.top, old.top)
	for p, l := range days {
		var b strings.Builder
		for _, r := range l {
			j, _ := json.Marshal(r)
			b.Write(append(j, '\n'))
		}
		if since, err := os.ReadFile(p); err == nil {
			b.Write(since)
		}
		os.WriteFile(p, []byte(b.String()), 0o644)
	}
	m.fill = ""
	os.WriteFile(mark, nil, 0o644)
}

// Router adds the longest answer of the router to minutes from before that was
// kept, as far as the second-by-second recording goes back.
func (m *Minutes) Router(st *Store, before int64) {
	mark := filepath.Join(m.dir, "router.done")
	if _, err := os.Stat(mark); err == nil {
		return
	}
	worst := map[int64]float32{}
	n := 0
	st.Each(max(st.Oldest(), before-minuteDays*86400_000), before-1, func(t *model.Tick) {
		if n++; n%200 == 0 {
			time.Sleep(10 * time.Millisecond)
		}
		if at := t.T / 60000 * 60000; t.PG > 0 && t.PG > worst[at] {
			worst[at] = t.PG
		}
	})
	const day = 86400_000
	m.mu.Lock()
	defer m.mu.Unlock()
	for d := (before - minuteDays*day) / day * day; d <= before; d += day {
		var b strings.Builder
		changed := false
		m.Each(d, d+day-1, func(r *Minute) {
			if v := worst[r.T]; r.RW == 0 && v > 0 {
				r.RW, changed = r3(v), true
			}
			j, _ := json.Marshal(r)
			b.Write(append(j, '\n'))
		})
		if changed {
			p := m.path(d)
			if os.WriteFile(p+".new", []byte(b.String()), 0o644) == nil && os.Rename(p+".new", p) == nil {
				os.Remove(p + ".gz")
			}
		}
	}
	os.WriteFile(mark, nil, 0o644)
}
