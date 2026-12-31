package hub

import (
	"sort"
	"time"

	"lookylook/internal/know"
	"lookylook/internal/model"
)

const keepMin, keepHour = 8, 120 // days the minutes and hours of every program are kept

// grain picks the finest record that still covers a span: seconds, minutes or
// hours. A short span from long ago gets the finest that hasn't been dropped yet.
func (h *Hub) grain(from, to int64) (kind string, step int64) {
	now := to
	h.mu.RLock()
	keep := h.set.Keep
	if !h.ring.Empty() {
		now = h.ring.Last.T
	}
	h.mu.RUnlock()
	return grain(to-from, now-from, int64(keep))
}

func grain(span, age, keep int64) (kind string, step int64) {
	const day = 86400_000
	switch {
	case span <= 40*60_000 && age < keep*day:
		return "", 1000
	case span <= 26*3600_000 && age < keepMin*day:
		return "min", 60_000
	}
	return "hour", 3600_000
}

// eachRow goes over what every program did in a span, oldest first. For short
// spans r is reused for the next second, so nothing in it may be kept.
func (h *Hub) eachRow(from, to int64, fn func(r *AppRow)) {
	kind, step := h.grain(from, to)
	if kind == "" {
		var r AppRow
		h.each(from, to, func(t *model.Tick) {
			sites, addrs := sitesOf(t)
			r = AppRow{T: t.T, A: t.Apps, N: sites, U: addrs, S: 1, P: [2]float32{t.CpuW, t.GpuW}}
			fn(&r)
		})
		return
	}
	h.hist.mu.Lock()
	out := h.hist.read(kind, from-step+1, to)
	add := func(a *rowAcc) {
		if a != nil && a.secs > 0 && a.t <= to && a.t > from-step {
			out = append(out, a.row())
		}
	}
	if kind == "hour" {
		add(h.hist.hour)
	} else {
		add(h.hist.min)
	}
	h.hist.mu.Unlock()
	for i := range out {
		fn(&out[i])
	}
}

// rows is the same, kept as a list for whoever goes over it more than once.
func (h *Hub) rows(from, to int64) []AppRow {
	var out []AppRow
	_, step := h.grain(from, to)
	h.eachRow(from, to, func(r *AppRow) {
		c := *r
		if step == 1000 {
			c.A = append(make([]model.AppS, 0, len(r.A)), r.A...)
		}
		out = append(out, c)
	})
	return out
}

// Sites adds up what one program got from and sent to each service, in bytes.
func (h *Hub) Sites(id string, from, to int64) map[string][2]float64 {
	m := map[string]map[string][2]float64{}
	h.eachRow(from, to, func(r *AppRow) {
		if n := r.N[id]; n != nil {
			collectSites(m, map[string]map[string][2]float32{id: n})
		}
	})
	return m[id]
}

type grid struct {
	From int64 `json:"from"`
	Step int64 `json:"step"`
	N    int   `json:"n"`
	OK   []int `json:"ok"` // rows that landed in each slot; 0 means the PC was off
}

func newGrid(from, to, step int64, most int) grid {
	st := step
	if (to-from)/st > int64(most) {
		st = ((to-from)/int64(most)/step + 1) * step
	}
	from = from / st * st
	n := int((to-from+st-1)/st) + 1
	if from+int64(n-1)*st >= to {
		n--
	}
	n = max(n, 1)
	return grid{From: from, Step: st, N: n, OK: make([]int, n)}
}

func (g *grid) slot(t int64) int {
	i := int((t - g.From) / g.Step)
	if t < g.From || i >= g.N {
		return -1
	}
	return i
}

type siteSum struct {
	S string    `json:"s"`
	I float64   `json:"i"`
	O float64   `json:"o"`
	A []siteSum `json:"a,omitempty"` // the busiest addresses, where there is no name
}

type whoApp struct {
	K     string    `json:"k"`
	Avg   float64   `json:"avg"`
	Peak  float64   `json:"peak"`
	Tot   float64   `json:"tot"` // bytes for disk and network, processor-minutes for the rest
	Usual float64   `json:"usual"`
	I     float64   `json:"i,omitempty"`
	O     float64   `json:"o,omitempty"`
	S     []float32 `json:"s"`
	Sites []siteSum `json:"sites,omitempty"`
}

func collectSites(into map[string]map[string][2]float64, n map[string]map[string][2]float32) {
	for k, m := range n {
		x := into[k]
		if x == nil {
			x = map[string][2]float64{}
			into[k] = x
		}
		for s, v := range m {
			o := x[s]
			x[s] = [2]float64{o[0] + float64(v[0]), o[1] + float64(v[1])}
		}
	}
}

func siteList(m, addrs map[string][2]float64) []siteSum {
	out := make([]siteSum, 0, len(m))
	for s, v := range m {
		x := siteSum{S: s, I: v[0], O: v[1]}
		if s == know.Unnamed && len(addrs) > 0 {
			x.A = siteList(addrs, nil)
			x.A = x.A[:min(len(x.A), addrsKept)]
		}
		out = append(out, x)
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i].I+out[i].O, out[j].I+out[j].O
		if a != b {
			return a > b
		}
		return out[i].S < out[j].S
	})
	return out
}

// Who says which programs used one resource over a span, and when.
func (h *Hub) Who(res int, from, to int64, slots int) any {
	_, step := h.grain(from, to)
	g := newGrid(from, to, step, slots)
	apps := map[string]*whoApp{}
	secs := map[string]float64{}
	tot := make([]float32, g.N)
	sites, addrs := map[string]map[string][2]float64{}, map[string]map[string][2]float64{}
	covered := 0.0
	var joules [2]float64
	watts := make([]float32, g.N)
	h.eachRow(from, to, func(r *AppRow) {
		b := g.slot(r.T)
		if b < 0 {
			return
		}
		g.OK[b]++
		sc := float64(max(r.S, 1))
		covered += sc
		joules[0] += float64(r.P[0]) * sc
		joules[1] += float64(r.P[1]) * sc
		watts[b] += r.P[0] + r.P[1]
		for j := range r.A {
			a := &r.A[j]
			v := a.Res(res)
			w := apps[a.K]
			if w == nil {
				w = &whoApp{K: a.K, S: make([]float32, g.N)}
				apps[a.K] = w
			}
			w.S[b] += float32(v)
			w.Peak = max(w.Peak, v)
			w.Avg += v * sc
			w.I += float64(a.I) * sc
			w.O += float64(a.O) * sc
			secs[a.K] += sc
		}
		if res == model.ResN {
			collectSites(sites, r.N)
			collectSites(addrs, r.U)
		}
	})

	list := make([]*whoApp, 0, len(apps))
	for k, w := range apps {
		w.Tot = w.Avg
		w.Avg /= max(secs[k], 1)
		if res != model.ResN {
			w.I, w.O = 0, 0
		}
		for b := range w.S {
			if g.OK[b] > 1 {
				w.S[b] /= float32(g.OK[b])
			}
			tot[b] += w.S[b]
		}
		if w.Peak > 0 {
			list = append(list, w)
		}
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].Tot != list[j].Tot {
			return list[i].Tot > list[j].Tot
		}
		return list[i].K < list[j].K
	})
	if len(list) > 150 {
		list = list[:150]
	}
	h.hist.mu.Lock()
	for _, w := range list {
		if hb := h.hist.habits[w.K]; hb != nil && hb.Mins >= 60 {
			w.Usual = hb.pct(res, .5)
		}
	}
	h.hist.mu.Unlock()
	for _, w := range list {
		for b := range w.S {
			w.S[b] = r2(w.S[b])
		}
		if res == model.ResN {
			w.Sites = siteList(sites[w.K], addrs[w.K])
		}
	}
	for b := range watts {
		if g.OK[b] > 1 {
			watts[b] /= float32(g.OK[b])
		}
	}
	return map[string]any{"grid": g, "tot": tot, "apps": list, "secs": covered, "joules": joules, "watts": watts}
}

// Score lays the busiest programs out like parts in a piece of music: one staff
// each, one thread per resource, all on the same clock.
func (h *Hub) Score(from, to int64, slots, most int) any {
	_, step := h.grain(from, to)
	g := newGrid(from, to, step, slots)
	type part struct {
		K    string               `json:"k"`
		S    map[string][]float32 `json:"s"`
		Peak map[string]float32   `json:"peak"`
		all  [model.NRes][]float32
		sum  [model.NRes]float64
		rank float64
	}
	ps := map[string]*part{}
	var whole [model.NRes]float64
	h.eachRow(from, to, func(r *AppRow) {
		b := g.slot(r.T)
		if b < 0 {
			return
		}
		g.OK[b]++
		for j := range r.A {
			a := &r.A[j]
			p := ps[a.K]
			if p == nil {
				p = &part{K: a.K}
				ps[a.K] = p
			}
			for r := 0; r < model.NRes; r++ {
				v := a.Res(r)
				if v == 0 {
					continue
				}
				if p.all[r] == nil {
					p.all[r] = make([]float32, g.N)
				}
				p.all[r][b] = max(p.all[r][b], float32(v)) // peaks, so short bursts stay visible
				p.sum[r] += v
				whole[r] += v
			}
		}
	})

	list := make([]*part, 0, len(ps))
	for _, p := range ps {
		for r := range p.sum {
			if whole[r] > 0 {
				w := 1.0
				if r == model.ResM {
					w = .4 // sitting in memory is not the same as doing something
				}
				p.rank = max(p.rank, w*p.sum[r]/whole[r])
			}
		}
		list = append(list, p)
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].rank != list[j].rank {
			return list[i].rank > list[j].rank
		}
		return list[i].K < list[j].K
	})
	if len(list) > most {
		list = list[:most]
	}
	for _, p := range list {
		p.S, p.Peak = map[string][]float32{}, map[string]float32{}
		for r, k := range model.ResKeys {
			if p.all[r] == nil {
				continue
			}
			for b := range p.all[r] {
				p.all[r][b] = r2(p.all[r][b])
				p.Peak[k] = max(p.Peak[k], p.all[r][b])
			}
			p.S[k] = p.all[r]
		}
	}
	return map[string]any{"grid": g, "apps": list}
}

// Program is everything known about one program over a span.
func (h *Hub) Program(id string, from, to int64, slots int) any {
	_, step := h.grain(from, to)
	g := newGrid(from, to, step, slots)
	var use, all [model.NRes][]float32
	for r := range use {
		use[r], all[r] = make([]float32, g.N), make([]float32, g.N)
	}
	in, out := make([]float32, g.N), make([]float32, g.N)
	run := make([]int, g.N)
	var tot, sum [model.NRes]float64
	var peak [model.NRes]float64
	ran := 0.0
	sites, addrs := map[string]map[string][2]float64{}, map[string]map[string][2]float64{}
	h.eachRow(from, to, func(r *AppRow) {
		b := g.slot(r.T)
		if b < 0 {
			return
		}
		g.OK[b]++
		sc := float64(max(r.S, 1))
		for j := range r.A {
			a := &r.A[j]
			for r := 0; r < model.NRes; r++ {
				v := a.Res(r)
				sum[r] += v * sc
				all[r][b] += float32(v)
				if a.K == id {
					use[r][b] += float32(v)
					tot[r] += v * sc
					peak[r] = max(peak[r], v)
				}
			}
			if a.K == id {
				in[b] += a.I
				out[b] += a.O
				run[b]++
				ran += sc
			}
		}
		if m := r.N[id]; m != nil {
			collectSites(sites, map[string]map[string][2]float32{id: m})
		}
		if m := r.U[id]; m != nil {
			collectSites(addrs, map[string]map[string][2]float32{id: m})
		}
	})

	for b := range g.OK {
		if n := float32(g.OK[b]); n > 1 {
			for r := range use {
				use[r][b] /= n
				all[r][b] /= n
			}
			in[b] /= n
			out[b] /= n
		}
	}
	series, whole, usual, share, avg, pk := map[string]any{}, map[string]any{}, map[string]any{}, map[string]float64{}, map[string]float64{}, map[string]float64{}
	links := map[string][]Link{}
	h.hist.mu.Lock()
	hb := h.hist.habits[id]
	mins := 0.0
	if hb != nil {
		mins = float64(hb.Mins)
	}
	for r, k := range model.ResKeys {
		series[k], whole[k] = use[r], all[r]
		if hb != nil {
			usual[k] = [3]float64{hb.pct(r, .1), hb.pct(r, .5), hb.pct(r, .9)}
		}
		if sum[r] > 0 {
			share[k] = tot[r] / sum[r]
		}
		if ran > 0 {
			avg[k] = tot[r] / ran
		}
		pk[k] = peak[r]
		links[k] = h.hist.link.of(id, r)
	}
	fill := h.hist.fill
	h.hist.mu.Unlock()
	series["i"], series["o"] = in, out
	return map[string]any{"id": id, "grid": g, "s": series, "all": whole, "run": run, "ran": ran, "usual": usual, "mins": mins, "share": share, "avg": avg, "peak": pk,
		"tot": map[string]float64{"d": tot[model.ResD], "n": tot[model.ResN]}, "links": links, "sites": siteList(sites[id], addrs[id]), "fill": fill}
}

// Hours is a week of habits: for each weekday and hour, how much the program used on average.
func (h *Hub) Hours(id string, now int64) any {
	h.hist.mu.Lock()
	rows := h.hist.read("hour", now-28*86400_000, now)
	if a := h.hist.hour; a != nil && a.secs > 0 {
		rows = append(rows, a.row())
	}
	h.hist.mu.Unlock()
	on := make([]float32, 168)
	out := map[string][]float32{}
	for _, k := range model.ResKeys {
		out[k] = make([]float32, 168)
	}
	for i := range rows {
		t := time.UnixMilli(rows[i].T)
		c := (int(t.Weekday())+6)%7*24 + t.Hour()
		on[c]++
		for j := range rows[i].A {
			if a := &rows[i].A[j]; a.K == id {
				for r, k := range model.ResKeys {
					out[k][c] += float32(a.Res(r))
				}
			}
		}
	}
	for c, n := range on {
		if n > 1 {
			for _, k := range model.ResKeys {
				out[k][c] /= n
			}
		}
	}
	return map[string]any{"on": on, "use": out}
}
