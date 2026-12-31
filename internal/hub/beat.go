package hub

import (
	"fmt"
	"math"
	"slices"
	"sort"
	"sync"

	"lookylook/internal/detect"
	"lookylook/internal/model"
)

// Trouble on a beat: lag, pings or driver delays that come back on a steady
// interval while a game is in front, and which programs keep the same interval.

// Beat is one stretch of it. It stays on record for a week.
type Beat struct {
	ID    string   `json:"id"`
	Kind  string   `json:"kind"`  // "lag", "ping" or "driver"
	Every float64  `json:"every"` // seconds
	N     int      `json:"n"`
	T0    int64    `json:"t0"`
	T1    int64    `json:"t1"`
	Drv   string   `json:"drv,omitempty"`
	With  []string `json:"with,omitempty"` // programs that were busy at the same moments
	Text  string   `json:"text"`
	Fix   string   `json:"fix"`
	Arch  bool     `json:"arch,omitempty"`
}

const (
	beatsKeep  = 7 * 86400_000
	beatsMost  = 40
	beatBack   = 2 * 3600 // seconds of trouble that are looked at
	beatLook   = 40       // times that programs are compared with
	drvFelt    = 4        // ms; a shorter driver delay goes by unnoticed
	beatRing   = 13 * 60  // seconds that are surely still in memory
	pingWin    = 60
	ownNetLook = 20 // seconds between LookyLook's own looks at the network settings, in internal/record
)

// trouble is the times at which one kind of it began, in seconds.
type trouble struct {
	at  []int64
	drv []string // for each time, the driver behind it
	bad []int64  // every second in which it was going on
	on  bool     // it was going on in the last second
}

func (r *trouble) saw(sec int64, bad bool, drv string) {
	if bad {
		if !r.on {
			r.at, r.drv = append(r.at, sec), append(r.drv, drv)
		}
		r.bad = append(r.bad, sec)
	}
	r.on = bad
	for len(r.at) > 0 && r.at[0] < sec-beatBack || len(r.at) > 600 {
		r.at, r.drv = r.at[1:], r.drv[1:]
	}
	for len(r.bad) > 0 && r.bad[0] < sec-beatBack || len(r.bad) > 4000 {
		r.bad = r.bad[1:]
	}
}

type beats struct {
	kinds map[string]*trouble // used by Push alone
	pings []float32           // the last answers, to know what is usual
	prev  int64

	mu   sync.Mutex
	list []*Beat // oldest first; replaced, never changed, once handed out
}

var beatKinds = []string{"lag", "driver", "ping"}

// beatTick takes in a second and, once a minute, looks for a beat.
func (h *Hub) beatTick(t *model.Tick) {
	b := &h.beats
	if b.kinds == nil {
		b.kinds = map[string]*trouble{}
		for _, k := range beatKinds {
			b.kinds[k] = &trouble{}
		}
	}
	sec := t.T / 1000
	if sec <= b.prev { // the clock was set back
		b.kinds, b.pings, b.prev = nil, nil, 0
		return
	}
	gap := sec-b.prev > 2
	b.prev = sec
	a := h.App(t.Fg)
	playing := a != nil && a.Tag == "game"

	p := t.Inet()
	jump := false
	if p > 0 {
		m := model.Median(b.pings)
		jump = len(b.pings) >= 20 && p > 2*m && p > m+30
		if b.pings = append(b.pings, p); len(b.pings) > pingWin {
			b.pings = b.pings[1:]
		}
	}
	asked := p == -1 || p > 0
	if gap || !playing || !asked {
		b.kinds["ping"].on = true // whatever comes next didn't begin there
	}
	if gap || !playing {
		b.kinds["lag"].on, b.kinds["driver"].on = true, true
	}
	if playing {
		b.kinds["lag"].saw(sec, len(t.Hit) > 0 || t.Stall >= 200, "")
		b.kinds["driver"].saw(sec, t.DpcMs >= drvFelt, t.DpcDrv)
		if asked {
			b.kinds["ping"].saw(sec, p == -1 || jump, "")
		}
	}
	if sec%60 != 0 {
		return
	}
	for _, kind := range beatKinds {
		r := b.kinds[kind]
		if len(r.at) == 0 || r.at[len(r.at)-1] <= sec-120 {
			continue // nothing new since it was last looked at
		}
		if f, ok := detect.FindBeat(r.at); ok && r.short(f) {
			h.keepBeat(kind, f, r)
		}
	}
}

// short says whether it was quiet for most of the time between the beats. If
// not, the trouble is constant, and what comes back is the pause in it.
func (r *trouble) short(f detect.Beat) bool {
	first, last := f.Hits[0], f.Hits[len(f.Hits)-1]
	n := 0
	for _, s := range r.bad {
		if s >= first && s < last {
			n++
		}
	}
	return float64(n) <= .4*float64(last-first)
}

func (h *Hub) keepBeat(kind string, f detect.Beat, r *trouble) {
	b := &h.beats
	first, last := f.Hits[0]*1000, f.Hits[len(f.Hits)-1]*1000
	n := &Beat{Kind: kind, Every: math.Round(f.Every*10) / 10, N: len(f.Hits), T0: first, T1: last + 999}
	if kind == "driver" {
		n.Drv = r.driver(f.Hits)
	}
	b.mu.Lock()
	at := -1
	for i := len(b.list) - 1; i >= 0 && at < 0; i-- {
		if o := b.list[i]; o.Kind == kind && math.Abs(o.Every-n.Every) <= max(1, .05*o.Every) && n.T0 <= o.T1+int64(5000*o.Every) {
			at = i
		}
	}
	fresh := at < 0
	if !fresh {
		o := b.list[at]
		if n.T1 <= o.T1 {
			b.mu.Unlock()
			return
		}
		if n.T0 > o.T0 { // it began before what can still be seen
			later := 0
			for _, s := range f.Hits {
				if s*1000 > o.T1 {
					later++
				}
			}
			n.N, n.T0 = o.N+later, o.T0
		}
		n.ID, n.Arch, n.With = o.ID, o.Arch, o.With
	} else {
		n.ID = model.HashID(fmt.Sprint("beat", kind, first))
	}
	b.mu.Unlock()

	if hits := within(f.Hits); len(hits) >= 6 {
		n.With = h.sharers(hits, f.Every)
	} else if fresh || n.N%8 == 0 { // that far back it has to come from disk, so not every time
		n.With = h.sharers(f.Hits[max(0, len(f.Hits)-8):], f.Every)
	}
	n.Text, n.Fix = h.beatSays(n, f.Hits)
	b.mu.Lock()
	if fresh {
		b.list = append(b.list, n)
	} else {
		n.Arch = b.list[at].Arch // it may have been put away meanwhile
		b.list[at] = n
	}
	b.list = slices.DeleteFunc(b.list, func(o *Beat) bool { return o.T1 < n.T1-beatsKeep })
	b.list = b.list[max(0, len(b.list)-beatsMost):]
	h.store.SaveJSON("beats.json", b.list)
	b.mu.Unlock()
	h.Cast("beat", n)
}

// within gives the newest of the times, as far as they're still in memory.
func within(hits []int64) []int64 {
	last := hits[len(hits)-1]
	i := slices.IndexFunc(hits, func(s int64) bool { return s >= last-beatRing })
	return hits[max(i, len(hits)-beatLook):]
}

// sharers finds the programs that got busy at the moments of a beat and not
// halfway between them. Most of them first.
func (h *Hub) sharers(hits []int64, every float64) []string {
	const metrics = 5
	type seen [metrics][2][]float32 // per reading, at the beat and in between
	slot := map[int64][2]int{}
	half := max(2, int64(math.Round(every/2)))
	for i, s := range hits {
		for _, d := range []int64{-1, 0} { // whatever is behind it comes with it or just before
			slot[s+d+half] = [2]int{i, 1}
		}
	}
	for i, s := range hits {
		slot[s-1], slot[s] = [2]int{i, 0}, [2]int{i, 0}
	}
	m := map[string]*seen{}
	front := map[string]bool{}
	h.each((hits[0]-1)*1000, (hits[len(hits)-1]+half)*1000, func(t *model.Tick) {
		at, ok := slot[t.T/1000]
		if !ok {
			return
		}
		front[t.Fg] = true
		for i := range t.Apps {
			a := &t.Apps[i]
			x := m[a.K]
			if x == nil {
				x = &seen{}
				m[a.K] = x
			}
			for r, v := range [metrics]float32{a.C, a.G, a.R + a.W, a.I + a.O, float32(model.B2i(a.S))} {
				l := &x[r][at[1]]
				if v > 0 && *l == nil {
					*l = make([]float32, len(hits))
				}
				if v > 0 {
					(*l)[at[0]] = max((*l)[at[0]], v)
				}
			}
		}
	})
	least := [metrics]float32{1.5, 5, 300e3, 50e3, 1}
	type one struct {
		id    string
		share float64
	}
	var out []one
	for id, x := range m {
		a := h.App(id)
		if a == nil || a.Tag == "game" || front[id] || a.Name == "" {
			continue
		}
		best := 0.0
		for r := range x {
			if x[r][0] == nil {
				continue
			}
			bar := max(least[r], 2*model.Median(x[r][1]))
			count := func(l []float32) (n float64) {
				for _, v := range l {
					if v >= bar {
						n++
					}
				}
				return n / float64(len(hits))
			}
			if on, off := count(x[r][0]), count(x[r][1]); on >= .75 && off <= .25 {
				best = max(best, on-off)
			}
		}
		if best > 0 {
			out = append(out, one{id, best})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].share != out[j].share {
			return out[i].share > out[j].share
		}
		return out[i].id < out[j].id
	})
	ids := []string{}
	for _, o := range out[:min(len(out), 3)] {
		ids = append(ids, o.id)
	}
	return ids
}

// driver is the one named most often, if it's named for most of the times.
func (r *trouble) driver(hits []int64) string {
	n := map[string]int{}
	for _, s := range hits {
		if i, ok := slices.BinarySearch(r.at, s); ok && r.drv[i] != "" {
			if n[r.drv[i]]++; 2*n[r.drv[i]] > len(hits) {
				return r.drv[i]
			}
		}
	}
	return ""
}

// alike says whether another kind of trouble came at the same moments.
func (h *Hub) alike(kind string, hits []int64) bool {
	n := 0
	for _, s := range hits {
		if i, _ := slices.BinarySearch(h.beats.kinds[kind].at, s-1); i < len(h.beats.kinds[kind].at) && h.beats.kinds[kind].at[i] <= s+1 {
			n++
		}
	}
	return 4*n >= 3*len(hits)
}

func everyText(s float64) string {
	if s < 90 {
		return fmt.Sprintf("every %.0f seconds", s)
	}
	if m := s / 60; math.Abs(m-math.Round(m)) < .1 {
		return fmt.Sprintf("every %.0f minutes", m)
	}
	return fmt.Sprintf("every %.1f minutes", s/60)
}

// beatSays puts it in words: what comes back, and what to do about it.
func (h *Hub) beatSays(b *Beat, hits []int64) (text, fix string) {
	text = map[string]string{"lag": "A stutter ", "ping": "A slow or lost ping ", "driver": "A driver delay "}[b.Kind] + everyText(b.Every)
	var names []string
	part := false // of Windows, or something else that has no window to close
	for _, id := range b.With {
		if a := h.App(id); a != nil {
			names, part = append(names, a.Name), part || a.Kind != "" && a.Kind != "app"
		}
	}
	switch len(names) {
	case 0:
	case 1:
		if part {
			return text, names[0] + " was busy at the same moments. It runs in the background, so look at what it was doing."
		}
		return text, names[0] + " was busy at the same moments. Close it for a while and see if this stops."
	default:
		last := len(names) - 1
		join := names[0]
		for _, n := range names[1:last] {
			join += ", " + n
		}
		return text, join + " and " + names[last] + " were busy at the same moments. Close what you can, one by one, and see when this stops."
	}
	switch {
	case b.Drv != "":
		return text, "No program kept that interval. The driver is " + b.Drv + ", so look for a newer or older version of it."
	case b.Kind == "lag" && h.alike("driver", hits):
		return text, "No program kept that interval, but a driver delay did."
	case b.Kind == "lag" && h.alike("ping", hits):
		return text, "No program kept that interval, but slow or lost pings did."
	case b.Kind == "ping" && math.Abs(b.Every-ownNetLook) < .5:
		return text, "No program kept that interval. LookyLook looks up your network settings just as often, so it may be the cause itself."
	case b.Kind == "ping":
		return text, "No program kept that interval. On Wi-Fi, the adapter’s regular search for networks can do this."
	}
	return text, "No program kept that interval, so what is behind it isn’t known."
}

// Beats are the ones on record, newest first. They must not be changed.
func (h *Hub) Beats() []*Beat {
	h.beats.mu.Lock()
	defer h.beats.mu.Unlock()
	out := slices.Clone(h.beats.list)
	slices.Reverse(out)
	return out
}

func (h *Hub) archiveBeats(ids []string, on bool) (done []string) {
	b := &h.beats
	b.mu.Lock()
	defer b.mu.Unlock()
	for i, o := range b.list {
		if slices.Contains(ids, o.ID) {
			c := *o
			c.Arch = on
			b.list[i] = &c
			done = append(done, c.ID)
		}
	}
	if done != nil {
		h.store.SaveJSON("beats.json", b.list)
	}
	return
}
