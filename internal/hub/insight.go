package hub

import (
	"fmt"
	"sort"
	"sync"
	"time"

	"lookylook/internal/flags"
	"lookylook/internal/model"
)

// Insights are the things about a program worth saying out loud: what stands
// out against its own habits, not just how much it uses.

type Insight struct {
	App   string  `json:"app"`
	Kind  string  `json:"kind"`
	Sev   int     `json:"sev"`  // 1 good to know, 2 worth a look
	Text  string  `json:"text"` // short enough for a list
	Why   string  `json:"why"`  // the numbers behind it
	Res   string  `json:"res,omitempty"`
	Score float64 `json:"score"`
	Key   string  `json:"key"`            // the program and the kind: what a mark is kept under
	Arch  bool    `json:"arch,omitempty"` // put away
	Mark  int     `json:"mark,omitempty"` // 1 the person called it a real problem, -1 a false alarm

	size  float64 // how bad it is, in whatever this kind counts
	last  int64   // when it last happened, for kinds that happen
	print string  // which file it is about, for kinds that judge a file
	gone  bool    // no longer so, only kept because it was put away
}

type weekUse struct {
	Secs  float64 `json:"secs"` // time running
	In    float64 `json:"in"`
	Out   float64 `json:"out"`
	Read  float64 `json:"read"`
	Wrote float64 `json:"wrote"`
	J     float64 `json:"j"` // joules
	day   [3]float64
}

type insightCache struct {
	mu    sync.Mutex
	at    int64
	list  []Insight
	week  map[string]*weekUse
	weekT int64
}

// Week adds up each program's last seven days.
func (h *Hub) week(now int64) map[string]*weekUse {
	c := &h.ins
	if c.week != nil && now-c.weekT < 600_000 && now >= c.weekT {
		return c.week
	}
	h.hist.mu.Lock()
	rows := h.hist.read("hour", now-7*86400_000, now)
	if a := h.hist.hour; a != nil && a.secs > 0 {
		rows = append(rows, a.row())
	}
	h.hist.mu.Unlock()
	m := map[string]*weekUse{}
	for i := range rows {
		s := float64(max(rows[i].S, 1))
		for j := range rows[i].A {
			a := &rows[i].A[j]
			w := m[a.K]
			if w == nil {
				w = &weekUse{}
				m[a.K] = w
			}
			w.Secs += s
			w.In += float64(a.I) * s
			w.Out += float64(a.O) * s
			w.Read += float64(a.R) * s
			w.Wrote += float64(a.W) * s
			w.J += float64(a.E) * s
			if rows[i].T > now-86400_000 {
				w.day[0] += float64(a.I+a.O) * s
				w.day[1] += float64(a.W) * s
			}
		}
	}
	c.week, c.weekT = m, now
	return m
}

func ago(ms int64) string {
	switch m := ms / 60_000; {
	case m < 60:
		return model.Plural(int(max(m, 1)), "minute", "minutes")
	case m < 48*60:
		if m%60 >= 5 && m < 10*60 {
			return fmt.Sprintf("%d h %d min", m/60, m%60)
		}
		return model.Plural(int(m/60), "hour", "hours")
	default:
		return model.Plural(int(m/1440), "day", "days")
	}
}

var busyFrom = [model.NRes]float64{3, 6, 0, 5e6, 5e5, 8} // below this, being above usual doesn't matter

func (h *Hub) Insights() []Insight {
	c := &h.ins
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now().UnixMilli()
	if c.list != nil && now-c.at < 15_000 {
		return c.list
	}
	type live struct {
		sum, sum10 [model.NRes]float64
		n, n10     float64
		starts     int
		front      bool
		mem        float64
	}
	cur := map[string]*live{}
	h.mu.RLock()
	secs, secs10 := 0.0, 0.0
	if !h.ring.Empty() {
		end := h.ring.Last.T
		h.ring.Each(end-600_000+1, end, func(t *model.Tick) {
			secs10++
			last := t.T > end-60_000
			if last {
				secs++
			}
			for j := range t.Apps {
				a := &t.Apps[j]
				l := cur[a.K]
				if l == nil {
					l = &live{}
					cur[a.K] = l
				}
				l.n10++
				if a.S {
					l.starts++
				}
				if a.K == t.Fg {
					l.front = true
				}
				for r := 0; r < model.NRes; r++ {
					v := a.Res(r)
					l.sum10[r] += v
					if last {
						l.sum[r] += v
					}
				}
				if last {
					l.n++
					l.mem = float64(a.M)
				}
			}
		})
	}
	apps := make(map[string]model.AppInfo, len(h.apps))
	for k, a := range h.apps {
		apps[k] = *a
	}
	blame, hangs, worst, last := map[string]int{}, map[string]int{}, map[string]float32{}, map[string]int64{}
	for _, i := range h.incs {
		if i.T0 < now-7*86400_000 || !i.Counts() {
			continue
		}
		if i.Kind == "hang" {
			hangs[i.App]++
			last[i.App+"|hang"] = max(last[i.App+"|hang"], i.T0)
		}
		if len(i.Causes) > 0 && i.Causes[0].App != "" && i.Causes[0].App != i.App && i.Causes[0].Score >= .55 {
			blame[i.Causes[0].App]++
			last[i.Causes[0].App+"|blame"] = max(last[i.Causes[0].App+"|blame"], i.T0)
			worst[i.Causes[0].App] = max(worst[i.Causes[0].App], i.Worst)
		}
	}
	h.mu.RUnlock()

	mem := map[string][]float32{}
	var from int64
	h.hist.mu.Lock()
	rows := h.hist.read("min", now-3*3600_000, now)
	h.hist.mu.Unlock()
	for i := range rows {
		if from == 0 {
			from = rows[i].T
		}
		for j := range rows[i].A {
			mem[rows[i].A[j].K] = append(mem[rows[i].A[j].K], rows[i].A[j].M)
		}
	}
	week := h.week(now)

	var out []Insight
	add := func(app, kind string, sev int, score float64, res, text, why string, size float64) {
		k := app + "|" + kind
		out = append(out, Insight{App: app, Kind: kind, Sev: sev, Text: text, Why: why, Res: res, Score: score, Key: k, size: size, last: last[k]})
	}
	for k, l := range cur {
		a, ok := apps[k]
		if !ok || l.n == 0 || secs < 20 {
			continue
		}
		sys := a.Kind != "app"
		h.hist.mu.Lock()
		var hi [model.NRes]float64
		hb := h.hist.habits[k]
		known := hb != nil && hb.Mins >= 60
		if known {
			for r := range hi {
				hi[r] = hb.pct(r, .9)
			}
		}
		h.hist.mu.Unlock()
		if known {
			best, br := 0.0, -1
			for r := 0; r < model.NRes; r++ {
				v := l.sum[r] / secs
				if r == model.ResM || v < busyFrom[r] {
					continue
				}
				if x := v / max(hi[r], resFloor[r]); x >= 2 && x > best {
					best, br = x, r
				}
			}
			if br >= 0 {
				v := l.sum[br] / secs
				q := fmt.Sprintf("%.0f× its usual %s", best, resNames[br])
				if best > 20 {
					q = "far more " + resNames[br] + " than usual"
				}
				add(k, "busy", 2, 60+min(best, 20)+v/busyFrom[br], model.ResKeys[br], q,
					fmt.Sprintf("%s over the last minute. It normally stays under %s.", model.UpFirst(resFmt(br, v)), resFmt(br, max(hi[br], resFloor[br]))), v)
			}
		}
		if m := mem[k]; len(m) >= 40 && from > 0 {
			d := len(m) / 3
			a1, a2, a3 := float64(model.Median(m[:d])), float64(model.Median(m[d:2*d])), float64(model.Median(m[2*d:]))
			end := float64(model.Median(m[len(m)-min(5, len(m)):]))
			start := float64(model.Median(m[:min(8, len(m))]))
			if a1 < a2 && a2 < a3 && end-start > 400 && end > start*1.35 {
				add(k, "leak", 2, 55+min((end-start)/200, 25), "m", "memory keeps growing", fmt.Sprintf("From %s to %s in %s, without coming back down. Restarting it frees the memory.", model.FmtMB(float32(start)), model.FmtMB(float32(end)), ago(int64(len(m))*60_000)), end)
			}
		}
		if n := blame[k]; n > 0 {
			add(k, "blame", min(n, 2), 45+float64(min(n, 20)), "", "blamed for "+model.Plural(n, "lag moment", "lag moments")+" this week", fmt.Sprintf("The longest held things up for %s.", model.FmtMs(float64(worst[k]))), float64(worst[k]))
		}
		if n := hangs[k]; n > 0 {
			add(k, "hang", 1, 34, "", "stopped responding "+model.Plural(n, "time", "times")+" this week", "Windows marked its window as not responding.", float64(n))
		}
		if l.starts >= 5 {
			add(k, "respawn", 2, 48, "c", fmt.Sprintf("started %d times in 10 minutes", l.starts), "A program that keeps starting and stopping is often failing, or being called by something else.", float64(l.starts))
		}
		if !sys && a.Signed == 2 && !flags.Own(a.Path) {
			s := "has no publisher"
			if a.First > now-3*86400_000 {
				s = "new, and has no publisher"
			}
			add(k, "unsigned", 2, 42, "", s, "The file isn't signed, so nobody vouches for who made it. Common for small free tools.", 0)
			out[len(out)-1].print = flags.Print(a.Path)
		} else if !sys && a.First > now-2*86400_000 && a.First > h.started-60_000 && h.started-h.oldest() > 86400_000 {
			add(k, "new", 1, 30, "", "new on this PC", "First seen "+time.UnixMilli(a.First).Format("Mon 15:04")+".", 0)
		}
		if !sys && a.Tag != "security" && a.Tag != "hardware" && l.mem >= 700 {
			switch {
			case a.Front > 0 && now-a.Front > 45*60_000:
				add(k, "idle", 1, 36+min(l.mem/500, 14), "m", fmt.Sprintf("holding %s, unused for %s", model.FmtMB(float32(l.mem)), ago(now-a.Front)), "It hasn't been the window in front since then. Closing it gives the memory back.", l.mem)
			}
		}
		if v := l.sum10[model.ResC] / max(secs10, 1); !sys && !l.front && v >= 2.5 && secs10 >= 300 && a.Tag != "security" && a.Tag != "game" {
			add(k, "back", 1, 38+min(v, 20), "c", "busy in the background", fmt.Sprintf("%s of the processor on average for %s, without being in front.", pctS(v), ago(int64(secs10)*1000)), v)
		}
		if w := week[k]; w != nil {
			if w.day[0] >= 3e9 {
				add(k, "net", 1, 28+min(w.day[0]/1e9, 15), "n", "moved "+model.FmtBytes(w.day[0])+" in 24 h", "Received and sent together.", w.day[0])
			}
			if w.day[1] >= 25e9 {
				add(k, "ssd", 1, 32, "d", "wrote "+model.FmtBytes(w.day[1])+" in 24 h", "Heavy writing wears an SSD slowly. Fine for downloads and recordings, odd for anything else.", w.day[1])
			}
			if kwh := w.J / 3.6e6; kwh >= .5 {
				add(k, "power", 1, 20+min(kwh, 10), "p", fmt.Sprintf("used %.1f kWh this week", kwh), "Its share of the measured watts, added up.", kwh)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Score != out[j].Score {
			return out[i].Score > out[j].Score
		}
		return out[i].App+out[i].Kind < out[j].App+out[j].Kind
	})
	if out == nil {
		out = []Insight{}
	}
	c.list, c.at = out, now
	return out
}

func (h *Hub) oldest() int64 {
	if t := h.store.Oldest(); t > 0 {
		return t
	}
	return h.started
}

// About is everything needed to introduce one program.
func (h *Hub) About(id string) any {
	a := h.App(id)
	if a == nil {
		return nil
	}
	ins := []Insight{}
	for _, i := range h.Findings() {
		if i.App == id && !i.gone {
			ins = append(ins, i)
		}
	}
	now := time.Now().UnixMilli()
	h.ins.mu.Lock()
	w := weekUse{}
	if x := h.week(now)[id]; x != nil {
		w = *x
	}
	h.ins.mu.Unlock()
	usual, mins := map[string][3]float64{}, 0.0
	h.hist.mu.Lock()
	if hb := h.hist.habits[id]; hb != nil {
		mins = float64(hb.Mins)
		for r, k := range model.ResKeys {
			usual[k] = [3]float64{hb.pct(r, .1), hb.pct(r, .5), hb.pct(r, .9)}
		}
	}
	h.hist.mu.Unlock()
	lag, last := 0, int64(0)
	h.mu.RLock()
	for _, i := range h.incs {
		if i.T0 > now-7*86400_000 && i.Counts() && len(i.Causes) > 0 && i.Causes[0].App == id && i.Causes[0].Score >= .5 {
			lag++
			last = i.T0
		}
	}
	kids := []string{}
	for k, x := range h.apps {
		if x.By == id && k != id && len(kids) < 12 {
			kids = append(kids, k)
		}
	}
	h.mu.RUnlock()
	sort.Strings(kids)
	return map[string]any{"app": a, "insights": ins, "week": w, "usual": usual, "mins": mins, "lag": lag, "lagLast": last, "kids": kids, "since": max(h.oldest(), now-7*86400_000), "fix": h.det.FixFor(id)}
}
