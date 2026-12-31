package hub

import (
	"bufio"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"lookylook/internal/know"
	"lookylook/internal/model"
	"lookylook/internal/store"
)

// Program history. Seconds are too heavy to search across days, so every
// program also gets one line a minute and one an hour, and LookyLook slowly
// learns three things about it: its usual range, its busy hours, and which
// resources jump together.

type AppRow struct {
	T int64                            `json:"t"`
	A []model.AppS                     `json:"a"`
	N map[string]map[string][2]float32 `json:"n,omitempty"` // program -> service -> bytes in, out
	U map[string]map[string][2]float32 `json:"u,omitempty"` // program -> address without a name -> bytes in, out
	S int                              `json:"s,omitempty"` // seconds covered
	P [2]float32                       `json:"p"`           // watts: processor, graphics card
}

type rowAcc struct {
	t     int64
	secs  int
	apps  map[string]*model.AppS
	sites map[string]map[string][2]float32
	addrs map[string]map[string][2]float32
	watts [2]float32
}

func newAcc(t int64) *rowAcc {
	return &rowAcc{t: t, apps: map[string]*model.AppS{}, sites: map[string]map[string][2]float32{}, addrs: map[string]map[string][2]float32{}}
}

// add folds one row in, weighted by how many seconds it stands for.
func (r *rowAcc) add(apps []model.AppS, sites, addrs map[string]map[string][2]float32, watts [2]float32, secs int) {
	r.secs += secs
	w := float32(secs)
	r.watts[0] += watts[0] * w
	r.watts[1] += watts[1] * w
	for i := range apps {
		s := &apps[i]
		a := r.apps[s.K]
		if a == nil {
			a = &model.AppS{K: s.K}
			r.apps[s.K] = a
		}
		a.C += s.C * w
		a.G += s.G * w
		a.R += s.R * w
		a.W += s.W * w
		a.I += s.I * w
		a.O += s.O * w
		a.HF += s.HF * w
		a.E += s.E * w
		a.P, a.M, a.V, a.L, a.N = max(a.P, s.P), max(a.M, s.M), max(a.V, s.V), max(a.L, s.L), max(a.N, s.N, 1)
		a.S = a.S || s.S
	}
	addUp(r.sites, sites)
	addUp(r.addrs, addrs)
}

func addUp(into, from map[string]map[string][2]float32) {
	for k, m := range from {
		x := into[k]
		if x == nil {
			x = map[string][2]float32{}
			into[k] = x
		}
		for s, v := range m {
			o := x[s]
			x[s] = [2]float32{o[0] + v[0], o[1] + v[1]}
		}
	}
}

// A program that shares files can meet thousands of addresses. The busiest say enough.
const addrsKept = 20

// topAddrs gives the n addresses that moved the most.
func topAddrs(m map[string][2]float32, n int) []string {
	l := make([]string, 0, len(m))
	for a := range m {
		l = append(l, a)
	}
	sort.Slice(l, func(i, j int) bool {
		a, b := m[l[i]], m[l[j]]
		if x, y := a[0]+a[1], b[0]+b[1]; x != y {
			return x > y
		}
		return l[i] < l[j]
	})
	return l[:min(n, len(l))]
}

// nameConn files a connection under its service. A recording made before the owner
// of an address was known gets the name after all.
func nameConn(c *model.ConnS) {
	if c.S == "" || c.S == know.Unnamed {
		c.S = know.SiteOf(c.H, c.A)
	}
}

// sitesOf adds up what each program moved, by service, and by address where
// there is no name.
func sitesOf(t *model.Tick) (sites, addrs map[string]map[string][2]float32) {
	if len(t.Conns) > 0 {
		sites = map[string]map[string][2]float32{}
		for i := range t.Conns {
			c := &t.Conns[i]
			nameConn(c)
			m := sites[c.K]
			if m == nil {
				m = map[string][2]float32{}
				sites[c.K] = m
			}
			o := m[c.S]
			m[c.S] = [2]float32{o[0] + c.I, o[1] + c.O}
			if c.S == know.Unnamed {
				if addrs == nil {
					addrs = map[string]map[string][2]float32{}
				}
				addUp(addrs, map[string]map[string][2]float32{c.K: {c.A: {c.I, c.O}}})
			}
		}
	}
	return sites, addrs
}

func (r *rowAcc) addTick(t *model.Tick) {
	sites, addrs := sitesOf(t)
	r.add(t.Apps, sites, addrs, [2]float32{t.CpuW, t.GpuW}, 1)
}

func (r *rowAcc) row() AppRow {
	w := float32(max(r.secs, 1))
	o := AppRow{T: r.t, S: r.secs, P: [2]float32{model.R1(r.watts[0] / w), model.R1(r.watts[1] / w)}}
	for _, a := range r.apps {
		x := *a
		x.C, x.G, x.HF, x.E = r2(x.C/w), r2(x.G/w), model.R1(x.HF/w), r2(x.E/w)
		x.R, x.W, x.I, x.O = model.R0(x.R/w), model.R0(x.W/w), model.R0(x.I/w), model.R0(x.O/w)
		o.A = append(o.A, x)
	}
	sort.Slice(o.A, func(i, j int) bool { return o.A[i].K < o.A[j].K })
	if len(r.sites) > 0 {
		o.N = map[string]map[string][2]float32{}
		for k, m := range r.sites {
			n := map[string][2]float32{}
			for s, v := range m {
				if v[0]+v[1] >= 1 {
					n[s] = [2]float32{model.R0(v[0]), model.R0(v[1])}
				}
			}
			if len(n) > 0 {
				o.N[k] = n
			}
		}
	}
	for k, m := range r.addrs {
		n := map[string][2]float32{}
		for _, a := range topAddrs(m, addrsKept) {
			if v := m[a]; v[0]+v[1] >= 1 {
				n[a] = [2]float32{model.R0(v[0]), model.R0(v[1])}
			}
		}
		if len(n) > 0 {
			if o.U == nil {
				o.U = map[string]map[string][2]float32{}
			}
			o.U[k] = n
		}
	}
	return o
}

func r2(v float32) float32 { return float32(math.Round(float64(v)*100) / 100) }

// ---- usual range ----

const nBin = 96

// idleAt is where "doing something" starts; from there bins grow by a fixed share of
// a doubling, fine enough to tell 165 W from 180 W.
var idleAt = [model.NRes]float64{.05, .2, 1, 2e3, 100, .3}
var binStep = [model.NRes]float64{8, 8, 5, 4, 4, 8}

type Habit struct {
	H     [model.NRes][nBin]float32 `json:"h"`
	Mins  float32                   `json:"m"` // minutes seen running
	Since int64                     `json:"s"`
}

func bin(r int, v float64) int {
	if v < idleAt[r] {
		return 0
	}
	return min(nBin-1, 1+int(math.Log2(v/idleAt[r])*binStep[r]))
}

func unbin(r, b int) float64 {
	if b == 0 {
		return 0
	}
	return idleAt[r] * math.Exp2((float64(b)-.5)/binStep[r])
}

func (h *Habit) see(s *model.AppS, w float32) {
	for r := 0; r < model.NRes; r++ {
		h.H[r][bin(r, s.Res(r))] += w
	}
	h.Mins += w
	if h.Mins > 30*1440 { // forget slowly, so habits can change
		for r := range h.H {
			for b := range h.H[r] {
				h.H[r][b] /= 2
			}
		}
		h.Mins /= 2
	}
}

// pct returns the value below which the given share of running minutes fall.
func (h *Habit) pct(r int, q float32) float64 {
	var tot, c float32
	for _, v := range h.H[r] {
		tot += v
	}
	if tot == 0 {
		return 0
	}
	for b, v := range h.H[r] {
		c += v
		if c >= tot*q {
			return unbin(r, b)
		}
	}
	return unbin(r, nBin-1)
}

// ---- what jumps together ----

// A jump is a program suddenly using clearly more of something than it was a
// moment ago. When jumps in two places keep landing within seconds of each
// other, far more often than chance would allow, they belong together.

var jumpAt = [model.NRes]float64{4, 8, 80, 4e6, 4e5, 15} // smallest rise that counts

type jumpState struct {
	mean, dev float64
	last      int64 // when it was last up
	n         int
	mem       [10]float64
}

type pairStat struct {
	Hits float32 `json:"h"`
	Lag  float32 `json:"l"` // seconds, summed
}

type Links struct {
	N    map[string]float32              `json:"n"` // jumps per program|resource
	Secs float32                         `json:"s"`
	P    map[string]map[string]*pairStat `json:"p"`
}

type jump struct {
	key string
	t   int64
}

type linker struct {
	Links
	st   map[string]*jumpState
	wait []jump // jumps whose window is still open
	past []jump // the last few seconds of jumps
}

const (
	linkBefore = 2000
	linkAfter  = 8000
)

func newLinker() *linker {
	return &linker{Links: Links{N: map[string]float32{}, P: map[string]map[string]*pairStat{}}, st: map[string]*jumpState{}}
}

func (l *linker) see(t int64, apps []model.AppS) {
	l.Secs++
	var now []jump
	for i := range apps {
		s := &apps[i]
		for r := 0; r < model.NRes; r++ {
			v := s.Res(r)
			k := s.K + model.ResKeys[r]
			st := l.st[k]
			if st == nil {
				if v < jumpAt[r]/4 && r != model.ResM {
					continue
				}
				st = &jumpState{mean: v, last: t - 60_000}
				if l.Secs > 30 && r != model.ResM { // it was idle until now, so this is a rise from nothing
					st.mean, st.n = 0, 5
				}
				l.st[k] = st
			}
			up := false
			if r == model.ResM {
				old := st.mem[st.n%10]
				st.mem[st.n%10] = v
				up = st.n >= 10 && v-old > math.Max(jumpAt[r], old*.05)
			} else {
				up = st.n >= 5 && v > st.mean+math.Max(jumpAt[r], 5*st.dev)
				a := .05
				if up {
					a = .01
				}
				st.dev += a * (math.Abs(v-st.mean) - st.dev)
				st.mean += a * (v - st.mean)
			}
			st.n++
			if up {
				if t-st.last > 6000 {
					now = append(now, jump{k, t})
				}
				st.last = t
			}
		}
	}
	hit := func(a, b jump) {
		if a.key == b.key {
			return
		}
		m := l.P[a.key]
		if m == nil {
			m = map[string]*pairStat{}
			l.P[a.key] = m
		}
		p := m[b.key]
		if p == nil {
			if len(m) > 60 {
				return
			}
			p = &pairStat{}
			m[b.key] = p
		}
		p.Hits++
		p.Lag += float32(b.t-a.t) / 1000
	}
	keep := l.wait[:0]
	for _, a := range l.wait { // earlier jumps still listening
		if t-a.t <= linkAfter {
			for _, b := range now {
				hit(a, b)
			}
			keep = append(keep, a)
		}
	}
	l.wait = keep
	for i, a := range now {
		l.N[a.key]++
		for _, b := range l.past { // what jumped just before
			if t-b.t <= linkBefore {
				hit(a, b)
			}
		}
		for j, b := range now {
			if i != j {
				hit(a, b)
			}
		}
	}
	l.wait = append(l.wait, now...)
	l.past = append(l.past, now...)
	for len(l.past) > 0 && t-l.past[0].t > linkBefore {
		l.past = l.past[1:]
	}
	if len(l.st) > 6000 {
		for k, s := range l.st {
			if t-s.last > 600_000 {
				delete(l.st, k)
			}
		}
	}
}

func (l *Links) merge(o *Links) {
	l.Secs += o.Secs
	for k, n := range o.N {
		l.N[k] += n
	}
	for a, m := range o.P {
		x := l.P[a]
		if x == nil {
			l.P[a] = m
			continue
		}
		for b, p := range m {
			if y := x[b]; y != nil {
				y.Hits += p.Hits
				y.Lag += p.Lag
			} else {
				x[b] = p
			}
		}
	}
}

// byChance is the probability of seeing at least this many matches if the two
// had nothing to do with each other. Hundreds of pairs are compared, so the bar
// for believing one is set high.
func byChance(hits, n int, luck float64) float64 {
	p := 0.0
	for k := hits; k <= n; k++ {
		c, _ := math.Lgamma(float64(n + 1))
		a, _ := math.Lgamma(float64(k + 1))
		b, _ := math.Lgamma(float64(n - k + 1))
		p += math.Exp(c - a - b + float64(k)*math.Log(math.Max(luck, 1e-9)) + float64(n-k)*math.Log(math.Max(1-luck, 1e-9)))
	}
	return p
}

type Link struct {
	K    string  `json:"k"`
	Res  string  `json:"r"`
	Hits int     `json:"h"`
	Of   int     `json:"n"`
	Lag  float32 `json:"l"`
}

// of lists what reliably jumps when this program's resource does.
func (l *Links) of(id string, r int) []Link {
	a := id + model.ResKeys[r]
	n := l.N[a]
	out := []Link{}
	if n < 3 {
		return out
	}
	for b, p := range l.P[a] {
		hits := min(p.Hits, n)
		// how often a match would happen by luck, given how jumpy the other one is
		luck := math.Min(1, float64(l.N[b])*float64(linkBefore+linkAfter)/1000/math.Max(float64(l.Secs), 60))
		ratio := float64(hits / n)
		if hits < 3 || ratio < .6 || byChance(int(hits), int(n), luck) > 1e-4 {
			continue
		}
		out = append(out, Link{K: b[:len(b)-1], Res: b[len(b)-1:], Hits: int(hits), Of: int(n), Lag: model.R1(p.Lag / p.Hits)})
	}
	sort.Slice(out, func(i, j int) bool {
		x, y := float64(out[i].Hits)/float64(out[i].Of), float64(out[j].Hits)/float64(out[j].Of)
		if x != y {
			return x > y
		}
		return out[i].K+out[i].Res < out[j].K+out[j].Res
	})
	if len(out) > 10 {
		out = out[:10]
	}
	return out
}

// ---- keeping it all ----

type History struct {
	mu     sync.Mutex
	dir    string
	min    *rowAcc
	hour   *rowAcc
	habits map[string]*Habit
	link   *linker
	info   func(string) *model.AppInfo
	fill   string // progress of the one-time look back
}

func NewHistory(st *store.Store, info func(string) *model.AppInfo) *History {
	h := &History{dir: st.Dir, habits: map[string]*Habit{}, link: newLinker(), info: info}
	os.MkdirAll(filepath.Join(st.Dir, "min"), 0o755)
	os.MkdirAll(filepath.Join(st.Dir, "hour"), 0o755)
	st.LoadJSON("habits.json", &h.habits)
	var l Links
	if st.LoadJSON("links.json", &l) && l.N != nil && l.P != nil {
		h.link.Links = l
	}
	return h
}

func (h *History) path(kind string, t int64) string {
	return filepath.Join(h.dir, kind, time.UnixMilli(t).UTC().Format("20060102")+".jsonl")
}

func (h *History) write(kind string, r AppRow) {
	f, err := os.OpenFile(h.path(kind, r.T), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	j, _ := json.Marshal(r)
	f.Write(append(j, '\n'))
}

// slim drops programs that did nothing, so idle background parts of Windows
// don't fill the disk. Ordinary programs stay, because "it was running" matters.
func (h *History) slim(r AppRow) AppRow {
	out := r.A[:0:0]
	for i := range r.A {
		a := &r.A[i]
		if a.C >= .02 || a.G >= .1 || a.R+a.W >= 1e3 || a.I+a.O >= 10 || a.M >= 150 {
			out = append(out, *a)
			continue
		}
		if i := h.info(a.K); i != nil && i.Kind == "app" {
			out = append(out, *a)
		}
	}
	r.A = out
	return r
}

// Add takes one live second.
func (h *History) Add(t *model.Tick) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.link.see(t.T, t.Apps)
	mt := t.T / 60000 * 60000
	if h.min != nil && h.min.t != mt {
		h.closeMinute()
	}
	if h.min == nil {
		h.min = newAcc(mt)
	}
	h.min.addTick(t)
}

func (h *History) closeMinute() {
	r := h.min.row()
	if h.min.secs >= 20 {
		w := float32(h.min.secs) / 60
		for i := range r.A {
			hb := h.habits[r.A[i].K]
			if hb == nil {
				hb = &Habit{Since: r.T}
				h.habits[r.A[i].K] = hb
			}
			hb.see(&r.A[i], w)
		}
	}
	r = h.slim(r)
	h.write("min", r)
	ht := r.T / 3600000 * 3600000
	if h.hour != nil && h.hour.t != ht {
		h.write("hour", h.slim(h.hour.row()))
		h.hour = nil
	}
	if h.hour == nil {
		h.hour = newAcc(ht)
		// carry on an hour that a restart cut in two
		for _, o := range h.read("min", ht, r.T-1) {
			h.hour.add(o.A, o.N, o.U, o.P, max(o.S, 1))
		}
	}
	h.hour.add(r.A, r.N, r.U, r.P, max(r.S, 1))
	h.min = nil
}

func (h *History) read(kind string, from, to int64) []AppRow {
	var out []AppRow
	const day = 86400000
	for d := from / day * day; d <= to; d += day {
		p := h.path(kind, d)
		var rd io.Reader
		f, err := os.Open(p)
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
		} else {
			rd = f
		}
		sc := bufio.NewScanner(rd)
		sc.Buffer(make([]byte, 256<<10), 8<<20)
		for sc.Scan() {
			b := sc.Bytes()
			// the time comes first in every line, so most lines can be skipped unread
			if i := strings.IndexByte(string(b[:min(len(b), 24)]), ','); i > 5 {
				var t int64
				if json.Unmarshal(b[5:i], &t) == nil && (t < from || t > to) {
					continue
				}
			}
			var r AppRow
			if json.Unmarshal(b, &r) == nil && r.T >= from && r.T <= to {
				out = append(out, r)
			}
		}
		f.Close()
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].T < out[j].T })
	// a restart can leave two rows for one minute or hour: join them
	j := 0
	for i := range out {
		if j > 0 && out[j-1].T == out[i].T {
			a := newAcc(out[i].T)
			a.add(out[j-1].A, out[j-1].N, out[j-1].U, out[j-1].P, max(out[j-1].S, 1))
			a.add(out[i].A, out[i].N, out[i].U, out[i].P, max(out[i].S, 1))
			out[j-1] = a.row()
			continue
		}
		out[j] = out[i]
		j++
	}
	return out[:j]
}

func (h *History) Save(st *store.Store) {
	h.mu.Lock()
	hb := make(map[string]*Habit, len(h.habits))
	for k, v := range h.habits {
		c := *v
		hb[k] = &c
	}
	lj, _ := json.Marshal(&h.link.Links)
	h.mu.Unlock()
	st.SaveJSON("habits.json", hb)
	os.WriteFile(filepath.Join(st.Dir, "links.json.tmp"), lj, 0o644)
	os.Rename(filepath.Join(st.Dir, "links.json.tmp"), filepath.Join(st.Dir, "links.json"))
}

// Close writes the minute and hour in progress. The next start joins them up.
func (h *History) Close(st *store.Store) {
	h.mu.Lock()
	if h.min != nil && h.min.secs > 0 {
		h.closeMinute()
	}
	h.hour = nil // rebuilt from its minutes next time
	h.mu.Unlock()
	h.Save(st)
}

// Tidy packs finished days and drops old ones.
func (h *History) Tidy(now int64) {
	today := time.UnixMilli(now).UTC().Format("20060102")
	for kind, keep := range map[string]int{"min": keepMin, "hour": keepHour} {
		cut := time.UnixMilli(now).UTC().AddDate(0, 0, -keep).Format("20060102")
		fs, _ := os.ReadDir(filepath.Join(h.dir, kind))
		for _, f := range fs {
			n := f.Name()
			if len(n) < 8 {
				continue
			}
			p := filepath.Join(h.dir, kind, n)
			if n[:8] < cut {
				os.Remove(p)
			} else if n[:8] < today && strings.HasSuffix(n, ".jsonl") && kind == "min" {
				store.Compress(p)
			}
		}
	}
}

// LookBack builds history from recordings made before this version existed.
func (h *History) LookBack(st *store.Store, before int64) {
	mark := filepath.Join(h.dir, "min", "lookback.done")
	if _, err := os.Stat(mark); err == nil {
		return
	}
	files, _ := filepath.Glob(filepath.Join(h.dir, "raw", "*", "*"))
	sort.Strings(files)
	old := &History{dir: h.dir, habits: map[string]*Habit{}, link: newLinker(), info: h.info}
	seen := map[string]bool{}
	for i, f := range files {
		if strings.HasSuffix(f, ".tmp") {
			continue
		}
		f = strings.TrimSuffix(f, ".gz")
		if seen[f] {
			continue
		}
		seen[f] = true
		store.ReadTicks(f, func(t *model.Tick) {
			if t.T < before {
				old.Add(t)
			}
		})
		h.mu.Lock()
		h.fill = fmt.Sprintf("Reading earlier recordings, %d%%", (i+1)*100/len(files))
		h.mu.Unlock()
		time.Sleep(15 * time.Millisecond) // stay out of the way
	}
	if old.min != nil {
		old.closeMinute()
	}
	if old.hour != nil {
		h.write("hour", old.slim(old.hour.row()))
	}
	h.mu.Lock()
	for k, v := range old.habits {
		if x := h.habits[k]; x != nil {
			for r := range x.H {
				for b := range x.H[r] {
					x.H[r][b] += v.H[r][b]
				}
			}
			x.Mins += v.Mins
			x.Since = min(x.Since, v.Since)
		} else {
			h.habits[k] = v
		}
	}
	h.link.Links.merge(&old.link.Links)
	h.fill = ""
	h.mu.Unlock()
	os.WriteFile(mark, nil, 0o644)
	h.Save(st)
}

// Heal writes any hour that a shutdown left without its summary.
func (h *History) Heal(now int64) {
	ht := now / 3600000 * 3600000
	have := map[int64]bool{}
	for _, r := range h.read("hour", ht-3*86400000, ht-1) {
		have[r.T] = true
	}
	acc := map[int64]*rowAcc{}
	for _, r := range h.read("min", ht-3*86400000, ht-1) {
		t := r.T / 3600000 * 3600000
		if have[t] {
			continue
		}
		if acc[t] == nil {
			acc[t] = newAcc(t)
		}
		acc[t].add(r.A, r.N, r.U, r.P, max(r.S, 1))
	}
	for _, a := range acc {
		h.write("hour", a.row())
	}
}
