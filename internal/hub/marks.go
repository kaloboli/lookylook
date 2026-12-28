package hub

import (
	"maps"
	"slices"
	"sort"
	"sync"
	"time"
)

// What the person said about a finding on the Programs page. Findings are worked
// out afresh every time, so what was said is kept here, next to how things stood
// then: that is what decides when one has something new to say.

type mark struct {
	Arch  int64   `json:"arch,omitempty"` // when it was put away
	Mark  int     `json:"mark,omitempty"` // 1 a real problem, -1 a false alarm
	T     int64   `json:"t"`              // when either was last touched
	Size  float64 `json:"size,omitempty"`
	Last  int64   `json:"last,omitempty"`
	Print string  `json:"print,omitempty"`
	Was   Insight `json:"was"` // to show it when it's no longer so
}

type marks struct {
	mu sync.Mutex
	m  map[string]*mark
}

const (
	marksMost = 1000
	readAgain = 24 * 3600_000 // a reading that was archived may speak up again after this
)

// quiet says whether what was put away still has nothing new to say.
func (m *mark) quiet(i *Insight, now int64) bool {
	switch {
	case m.Arch == 0:
		return false
	case i.Kind == "unsigned" || i.Kind == "new":
		return i.print == "" || m.Print == "" || i.print == m.Print // it's about the file
	case m.Mark < 0:
		return i.size < 2*m.Size // a false alarm, until it's twice as bad
	case i.Kind == "blame" || i.Kind == "hang":
		return i.last <= m.Last // until it happens again
	}
	return now-m.Arch < readAgain
}

// Findings is the insights with what the person said about them. What was put
// away comes last, also when it is no longer so.
func (h *Hub) Findings() []Insight { return h.judged(h.Insights(), time.Now().UnixMilli()) }

func (h *Hub) judged(list []Insight, now int64) []Insight {
	out := make([]Insight, 0, len(list))
	h.marks.mu.Lock()
	defer h.marks.mu.Unlock()
	have, changed := map[string]bool{}, false
	for _, i := range list {
		have[i.Key] = true
		if m := h.marks.m[i.Key]; m != nil {
			if m.Arch > 0 && !m.quiet(&i, now) {
				changed = true
				if m.Arch = 0; m.Mark < 0 { // not the thing that was called false any more
					m.Mark = 0
				}
				if m.Mark == 0 {
					delete(h.marks.m, i.Key)
				}
			}
			i.Arch, i.Mark = m.Arch > 0, m.Mark
		}
		out = append(out, i)
	}
	for k, m := range h.marks.m {
		if m.Arch > 0 && !have[k] {
			i := m.Was
			i.Arch, i.Mark, i.gone = true, m.Mark, true
			out = append(out, i)
		}
	}
	if changed {
		h.store.SaveJSON("findings.json", h.marks.m)
	}
	rank := func(i *Insight) int {
		switch {
		case i.Arch:
			return 2
		case i.Mark > 0:
			return 0
		}
		return 1
	}
	sort.SliceStable(out, func(a, b int) bool {
		x, y := &out[a], &out[b]
		if p, q := rank(x), rank(y); p != q {
			return p < q
		}
		if x.Score != y.Score {
			return x.Score > y.Score
		}
		return x.Key < y.Key
	})
	return out
}

// touch changes what is kept about some findings and returns the ones it found.
func (h *Hub) touch(list []Insight, ids []string, now int64, f func(*mark)) (done []string) {
	cur := make(map[string]*Insight, len(list))
	for n := range list {
		cur[list[n].Key] = &list[n]
	}
	h.marks.mu.Lock()
	defer h.marks.mu.Unlock()
	for _, id := range ids {
		m, i := h.marks.m[id], cur[id]
		if m == nil {
			if i == nil {
				continue
			}
			m = &mark{}
			h.marks.m[id] = m
		}
		if i != nil {
			m.Was, m.Size, m.Last, m.Print = *i, i.size, i.last, i.print
		}
		m.T = now
		if f(m); m.Arch == 0 && m.Mark == 0 {
			delete(h.marks.m, id)
		}
		done = append(done, id)
	}
	if n := len(h.marks.m) - marksMost; n > 0 { // the ones nobody touched for longest go first
		ks := slices.Collect(maps.Keys(h.marks.m))
		sort.Slice(ks, func(a, b int) bool { return h.marks.m[ks[a]].T < h.marks.m[ks[b]].T })
		for _, k := range ks[:n] {
			delete(h.marks.m, k)
		}
	}
	h.store.SaveJSON("findings.json", h.marks.m)
	return
}

func (h *Hub) archiveFindings(ids []string, on bool, now int64) []string {
	return h.touch(h.Insights(), ids, now, func(m *mark) {
		if m.Arch = 0; on {
			m.Arch = now
		} else if m.Mark < 0 { // back on the list means it counts again
			m.Mark = 0
		}
	})
}

// Mark keeps what the person called a finding, a flag or a kind of log entry: 1 a
// real problem, -1 a false alarm, 0 neither. A false alarm is put away as well,
// and it stays on this PC like everything else here.
func (h *Hub) Mark(what string, ids []string, v int, now int64) []string {
	v = max(-1, min(1, v))
	var done []string
	switch what {
	case "finding":
		done = h.touch(h.Insights(), ids, now, func(m *mark) {
			if v < 0 {
				m.Arch = now
			} else if m.Mark < 0 { // it was only away because it was called false
				m.Arch = 0
			}
			m.Mark = v
		})
	case "flag":
		done = h.fl.Mark(ids, v)
	case "event":
		groups, _ := h.ev.Groups()
		have := map[string]bool{}
		for _, g := range groups {
			have[g.Key] = true
		}
		h.put.mu.Lock()
		for _, id := range ids {
			if !have[id] {
				continue
			}
			if h.put.v[id] < 0 && v >= 0 {
				delete(h.put.m, id)
			}
			if h.put.v[id] = v; v == 0 {
				delete(h.put.v, id)
			}
			done = append(done, id)
		}
		h.store.SaveJSON("archived.json", h.put.m)
		h.store.SaveJSON("logmarks.json", h.put.v)
		h.put.mu.Unlock()
	}
	if len(done) > 0 {
		h.Cast("mark", map[string]any{"what": what, "ids": done, "mark": v})
	}
	if v < 0 && what != "finding" {
		h.Archive(what, done, true, now)
	}
	return done
}

func (p *put) mark(key string) int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.v[key]
}
