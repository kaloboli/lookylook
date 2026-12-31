package hub

import (
	"encoding/json"
	"fmt"
	"log"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"lookylook/internal/detect"
	"lookylook/internal/events"
	"lookylook/internal/flags"
	"lookylook/internal/know"
	"lookylook/internal/model"
	"lookylook/internal/store"
)

type Settings struct {
	Ping     bool    `json:"ping"`
	PingHost string  `json:"pingHost"`
	Drivers  bool    `json:"drivers"`
	Keep     int     `json:"keep"`
	Cap      int     `json:"cap"` // most the folder may take, MB
	OpenUI   bool    `json:"openUI"`
	Welcomed bool    `json:"welcomed"`
	Price    float64 `json:"price"` // per kWh, 0 when not set
	Money    string  `json:"money"`
	Avg      int     `json:"avg"`     // seconds the average looks back while Ctrl is held
	Pct      float64 `json:"pct"`     // the percentile shown while Alt is held
	Bare     bool    `json:"bare"`    // the text-only Board, drawn without the graphics card
	Updates  string  `json:"updates"` // look for new versions: "on", "off", or "" when not asked yet
	Mode     string  `json:"mode"`    // "full" or "mini", or "" when not chosen yet
	Ask      bool    `json:"ask"`     // choose between them at every start
}

// RecordedBy takes the PC that is recorded, and where its frame times can be had.
// Whoever records asks a second address when the first is silent.
func (h *Hub) RecordedBy(pc model.PCInfo, frames func(app string, t0, t1 int64) []model.FramePt) {
	h.pc, h.det.Frames, h.det.AsksTwo = pc, frames, true
}

// Launch notes who started a program and when.
func (h *Hub) Launch(id, by string, began int64) {
	h.mu.Lock()
	a := h.apps[id]
	if a == nil || (a.By == by || by == "" || by == id) && a.Began == began {
		h.mu.Unlock()
		return
	}
	if by != "" && by != id {
		a.By = by
	}
	if began > 0 {
		a.Began = began
	}
	h.appsDirty = true
	c := *a
	h.mu.Unlock()
	h.Cast("app", c)
}

// Autos notes which programs are set to start with Windows, by file.
func (h *Hub) Autos(where map[string]string) {
	var out []model.AppInfo
	h.mu.Lock()
	for _, a := range h.apps {
		w := where[strings.ToLower(a.Path)]
		if a.Path == "" || a.Svc != "" || a.Auto == w {
			continue
		}
		a.Auto = w
		h.appsDirty = true
		out = append(out, *a)
	}
	h.mu.Unlock()
	for _, a := range out {
		h.Cast("app", a)
	}
}

// Control is what the page can ask the program itself to do.
type Control interface {
	Autostart() (bool, string)
	SetAutostart(on bool) error
	OpenUI()
	Icon(a *model.AppInfo) []byte
	Show(what, arg string) error
	Apply(Settings)
	Dress(colours map[string]string)
}

type Hub struct {
	mu      sync.RWMutex
	store   *store.Store
	hist    *History
	mins    *store.Minutes
	det     *detect.Detector
	fl      *flags.Flagger
	ev      *events.EventLog
	apps    map[string]*model.AppInfo
	ring    store.Recent
	incs    []*model.Incident
	sources map[string]*model.SourceState
	order   []string
	set     Settings
	pc      model.PCInfo
	subs    map[chan []byte]bool
	ctl     Control
	demo    bool
	started int64
	ins     insightCache
	help    Help
	quit    chan struct{}

	appsDirty bool
	incDirty  bool
	put       put
	marks     marks
	beats     beats
	trimmed   time.Time
	storeErr  string
}

func New(dir string, demo bool) (*Hub, error) {
	st, err := store.NewStore(dir)
	if err != nil {
		return nil, err
	}
	os.MkdirAll(filepath.Join(dir, "inc"), 0o755)
	h := &Hub{store: st, det: detect.New(), fl: flags.NewFlagger(), ev: events.NewEventLog(), apps: map[string]*model.AppInfo{},
		sources: map[string]*model.SourceState{}, subs: map[chan []byte]bool{}, quit: make(chan struct{}), demo: demo, started: time.Now().UnixMilli(),
		set: Settings{Ping: true, PingHost: "1.1.1.1", Drivers: true, Keep: 7, OpenUI: true, Avg: 30, Pct: 95, Money: "€"}}
	st.LoadJSON("settings.json", &h.set)
	if h.set.Cap < 200 {
		h.set.Cap = 1000
	}
	if h.set.Keep < 1 {
		h.set.Keep = 7
	}
	st.LoadJSON("apps.json", &h.apps)
	for k, a := range h.apps {
		if a == nil {
			delete(h.apps, k)
			continue
		}
		if a.Signed == 2 && flags.StoreApp(a.Path) {
			a.Signed, a.Signer = 0, "" // earlier versions called these unsigned
		}
		know.Describe(a)
	}
	st.LoadJSON("incidents.json", &h.incs)
	h.incs = slices.DeleteFunc(h.incs, func(i *model.Incident) bool { return i == nil })
	for _, i := range h.incs { // whatever was still going on when the PC went off is over now
		i.Open, i.What = false, strings.TrimSuffix(i.What, " so far")
	}
	var fs []*model.Flag
	st.LoadJSON("flags.json", &fs)
	var b flags.Baseline
	st.LoadJSON("baseline.json", &b)
	h.fl.Open(fs, b, func(f *model.Flag) { h.Cast("flag", f) }, func(list []*model.Flag, b flags.Baseline) {
		st.SaveJSON("flags.json", list)
		st.SaveJSON("baseline.json", b)
	})
	st.LoadJSON("archived.json", &h.put.m)
	if h.put.m == nil {
		h.put.m = map[string]int64{}
	}
	if st.LoadJSON("logmarks.json", &h.put.v); h.put.v == nil {
		h.put.v = map[string]int{}
	}
	if st.LoadJSON("findings.json", &h.marks.m); h.marks.m == nil {
		h.marks.m = map[string]*mark{}
	}
	maps.DeleteFunc(h.marks.m, func(_ string, m *mark) bool { return m == nil })
	st.LoadJSON("beats.json", &h.beats.list)
	h.beats.list = slices.DeleteFunc(h.beats.list, func(b *Beat) bool { return b == nil })
	h.hist = NewHistory(st, h.App)
	h.mins = store.NewMinutes(dir)
	h.det.Name = h.AppName
	h.det.Info = h.App
	h.det.Events = h.ev.Between
	h.det.Emit = h.addIncident
	h.det.Remove = h.dropIncident
	return h, nil
}

func (h *Hub) App(id string) *model.AppInfo {
	h.mu.RLock()
	defer h.mu.RUnlock()
	if a := h.apps[id]; a != nil {
		c := *a
		return &c
	}
	return nil
}

// AppByExe finds a program by its file name. With several copies, the one seen
// in front last.
func (h *Hub) AppByExe(exe string) (id string) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	at := int64(-1)
	for k, a := range h.apps {
		if strings.EqualFold(a.Exe, exe) && (a.Front > at || a.Front == at && k < id) {
			id, at = k, a.Front
		}
	}
	return id
}

func (h *Hub) AppName(id string) string {
	h.mu.RLock()
	defer h.mu.RUnlock()
	if a := h.apps[id]; a != nil {
		return a.Name
	}
	return ""
}

// PutApp adds or refreshes a program's description.
func (h *Hub) PutApp(a model.AppInfo) {
	h.mu.Lock()
	old := h.apps[a.ID]
	if old != nil {
		a.Front = max(a.Front, old.Front)
		for _, p := range [][2]*string{{&a.Co, &old.Co}, {&a.Prod, &old.Prod}, {&a.Ver, &old.Ver}, {&a.Auto, &old.Auto}, {&a.By, &old.By}} {
			if *p[0] == "" {
				*p[0] = *p[1]
			}
		}
		if a.Began == 0 {
			a.Began = old.Began
		}
		if old.Tag == "game" && a.Tag == "" {
			a.Tag = "game"
		}
		if a.First == 0 || old.First < a.First {
			a.First = old.First
		}
		if a.Net == 0 {
			a.Net = old.Net
		}
		if a.Signed == 0 {
			a.Signed, a.Signer = old.Signed, old.Signer
		}
	}
	know.Describe(&a)
	if old != nil && *old == a {
		h.mu.Unlock()
		return
	}
	h.apps[a.ID] = &a
	h.appsDirty = true
	h.mu.Unlock()
	h.Cast("app", a)
}

func (h *Hub) Source(key, name string, ok int, note string) {
	h.mu.Lock()
	s := h.sources[key]
	if s == nil {
		s = &model.SourceState{Key: key}
		h.sources[key] = s
		h.order = append(h.order, key)
	}
	same := s.OK == ok && s.Note == note && s.Name == name
	s.Name, s.OK, s.Note = name, ok, note
	c := *s
	h.mu.Unlock()
	if !same {
		if ok == 2 {
			log.Printf("source %s: %s", key, note)
		}
		h.Cast("source", c)
	}
}

// Cast tells every open window about something.
func (h *Hub) Cast(kind string, d any) {
	h.mu.RLock()
	alone := len(h.subs) == 0
	h.mu.RUnlock()
	if alone {
		return // no window is open, so there is nobody to write this out for
	}
	b, err := json.Marshal(struct {
		K string `json:"k"`
		D any    `json:"d"`
	}{kind, d})
	if err != nil {
		return
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	for c := range h.subs {
		select {
		case c <- b:
		default: // the page is asleep; it reloads its state when it wakes
		}
	}
}

func worthKeeping(s *model.AppS) bool {
	return s.S || s.C >= .3 || s.P >= 1.5 || s.G >= .5 || s.R+s.W >= 50e3 || s.I+s.O >= 500 || s.HF >= 20 || s.V >= 200 || s.E >= 1
}

// Push takes one finished second from the recorder.
func (h *Hub) Push(t *model.Tick) {
	for i := range t.Conns {
		t.Conns[i].S = know.SiteOf(t.Conns[i].H, t.Conns[i].A)
	}
	h.mu.Lock()
	h.ring.Push(t)
	if a := h.apps[t.Fg]; a != nil {
		if t.T-a.Front > 60_000 {
			h.appsDirty = true
		}
		a.Front = t.T
	}
	if a := h.apps[t.Game]; a != nil && a.Tag == "" {
		a.Tag, h.appsDirty = "game", true // it draws frames like a game
	}
	h.mu.Unlock()
	h.Cast("tick", t)

	h.det.Push(t)
	h.hist.Add(t)
	h.mins.Add(t)
	h.fl.Traffic(t, h.App)
	h.fl.Tick(t.T)

	s := *t
	mem := make([]model.AppS, len(t.Apps))
	copy(mem, t.Apps)
	sort.Slice(mem, func(i, j int) bool { return mem[i].M > mem[j].M })
	s.Apps = nil
	for i := range mem {
		if i < 8 || worthKeeping(&mem[i]) {
			s.Apps = append(s.Apps, mem[i])
		}
	}
	if err := h.store.Add(&s); err != nil {
		if e := err.Error(); e != h.storeErr {
			h.storeErr = e
			h.Source("store", "Recording to disk", 2, e)
		}
	} else {
		h.storeErr = ""
		h.Source("store", "Recording to disk", 1, "")
	}
	h.beatTick(t)
	if t.T/1000%30 == 0 {
		h.Flush()
		h.store.Rest()
	}
	if t.T/1000%600 == 0 {
		h.hist.Save(h.store)
	}
}

func (h *Hub) Flush() {
	h.mu.Lock()
	a, i := h.appsDirty, h.incDirty
	h.appsDirty, h.incDirty = false, false
	var apps map[string]*model.AppInfo
	var incs []model.Incident
	if a {
		apps = make(map[string]*model.AppInfo, len(h.apps))
		for k, v := range h.apps {
			c := *v
			apps[k] = &c
		}
	}
	if i {
		for _, x := range h.incs {
			c := *x
			c.FT = nil
			incs = append(incs, c)
		}
	}
	h.mu.Unlock()
	if a {
		h.store.SaveJSON("apps.json", apps)
	}
	if i {
		h.store.SaveJSON("incidents.json", incs)
	}
}

func (h *Hub) addIncident(in *model.Incident) {
	c := *in
	c.Causes = append([]model.Cause(nil), in.Causes...)
	if len(c.FT) > 0 {
		h.store.SaveJSON(filepath.Join("inc", c.ID+".json"), c.FT)
	}
	c.FT = nil
	h.mu.Lock()
	found := false
	for i := len(h.incs) - 1; i >= 0 && i >= len(h.incs)-50; i-- {
		if h.incs[i].ID == c.ID {
			c.Vote, c.Arch = h.incs[i].Vote, h.incs[i].Arch
			h.incs[i] = &c
			found = true
			break
		}
	}
	if !found {
		h.incs = append(h.incs, &c)
		h.trim()
	}
	h.incDirty = true
	h.mu.Unlock()
	h.Cast("incident", &c)
}

func (h *Hub) dropIncident(id string) {
	h.mu.Lock()
	for i, x := range h.incs {
		if x.ID == id {
			h.incs = append(h.incs[:i], h.incs[i+1:]...)
			break
		}
	}
	h.incDirty = true
	h.mu.Unlock()
	os.Remove(filepath.Join(h.store.Dir, "inc", id+".json"))
	h.Cast("drop", id)
}

func (h *Hub) AddEvent(e *model.RawEvent) {
	g := h.ev.Add(e)
	h.fl.Event(e)
	g.Arch, g.Mark = h.put.covers(g.Key, g.Last), h.put.mark(g.Key)
	h.Cast("event", g)
}

// CheckRestart works out whether the PC went down without a proper shutdown,
// and if so what the last recorded seconds looked like.
func (h *Hub) CheckRestart(last *model.Tick, boot int64) {
	if last == nil || last.T > boot || boot-last.T > 14*86400_000 {
		return
	}
	bad := false
	for _, e := range h.ev.Between(last.T-60_000, boot+15*60_000) {
		p := strings.ToLower(e.Prov)
		if (p == "microsoft-windows-kernel-power" && e.ID == 41) || (p == "eventlog" && e.ID == 6008) {
			bad = true
		}
	}
	if !bad {
		return
	}
	id := model.HashID(fmt.Sprint("restart", last.T))
	h.mu.RLock()
	for _, x := range h.incs {
		if x.ID == id {
			h.mu.RUnlock()
			return
		}
	}
	h.mu.RUnlock()
	d := detect.New()
	d.Name, d.Info, d.Events = h.AppName, h.App, h.ev.Between
	h.store.Each(last.T-110_000, last.T, func(t *model.Tick) {
		c := t.Full()
		d.Ring = append(d.Ring, c)
		d.Learn(&c, false)
	})
	in := &model.Incident{ID: id, Kind: "restart", T0: last.T, T1: last.T + 999, Sev: 3, Title: "The PC went down without shutting down",
		What: "Recording stopped at " + time.UnixMilli(last.T).Format("15:04:05") + ", Windows came back at " + time.UnixMilli(boot).Format("15:04")}
	if k := d.Window(last.T-6000, last.T); len(k) > 0 {
		in.Causes = d.Causes(in, k)
	}
	if len(in.Causes) == 0 || in.Causes[0].Score < .6 {
		in.Causes = append([]model.Cause{{Kind: "none", Lane: "intr", Text: "Nothing stood out in the last seconds, which points at power or hardware", Score: .4,
			Ev:  []string{fmt.Sprintf("Processor %.0f%%, graphics card %.0f%%, drawing %.0f W just before", last.CPU, last.GPU, last.CpuW+last.GpuW)},
			Fix: "Check the power supply and cables, temperatures, and undo any overclock or EXPO/XMP."}}, in.Causes...)
	}
	in.Conf = "guess"
	if in.Causes[0].Score >= .78 {
		in.Conf = "strong"
	} else if in.Causes[0].Score >= .55 {
		in.Conf = "likely"
	}
	in.Sig = "restart||" + in.Causes[0].Kind
	h.addIncident(in)
}

// Range returns the timeline between two moments with at most n points.
func (h *Hub) Range(from, to int64, n int) []model.Tick {
	if to-from > 2*3600_000 {
		return store.Bucket(h.store.Roll(from, to), from, to, n)
	}
	out := make([]model.Tick, 0, max(0, min((to-from)/1000+1, 7300)))
	h.each(from, to, func(t *model.Tick) {
		l := *t
		l.Apps, l.Conns, l.Cores = nil, nil, nil
		out = append(out, l)
	})
	if len(out) == 0 { // the seconds are dropped before the minutes are
		out = h.store.Roll(from, to)
	}
	return store.Bucket(out, from, to, n)
}

// each goes over the seconds in a span, from memory if they're all still
// there and from disk if not. t is reused for the next second.
func (h *Hub) each(from, to int64, fn func(t *model.Tick)) {
	h.mu.RLock()
	if h.ring.Covers(from) {
		defer h.mu.RUnlock()
		h.ring.Each(from, to, fn)
		return
	}
	h.mu.RUnlock()
	h.store.Each(from, to, func(t *model.Tick) {
		for i := range t.Conns {
			nameConn(&t.Conns[i])
		}
		fn(t)
	})
}

// At returns the full picture for one second.
func (h *Hub) At(t int64) *model.Tick {
	var best *model.Tick
	from := t - 90_000
	h.mu.RLock()
	if h.ring.Covers(t) && !h.ring.Covers(from) {
		from = h.ring.First()
	}
	h.mu.RUnlock()
	h.each(from, t+500, func(x *model.Tick) {
		if best == nil {
			best = &model.Tick{}
		}
		*best, *x = *x, *best // only the newest is wanted, and trading places saves a copy
	})
	return best
}

// longSpan averages hours or days, from the minute and hour records.
func (h *Hub) longSpan(from, to int64) *model.Tick {
	v := h.store.Roll(from, to)
	rows := h.rows(from, to)
	if len(v) == 0 || len(rows) == 0 {
		return nil
	}
	o := store.MergeTicks(v)
	m, cm := map[string]*model.AppS{}, map[string]*model.ConnS{}
	secs := float32(0)
	for i := range rows {
		secs += float32(max(rows[i].S, 1))
	}
	for i := range rows {
		w := float32(max(rows[i].S, 1)) / secs
		for _, s := range rows[i].A {
			a := m[s.K]
			if a == nil {
				a = &model.AppS{K: s.K}
				m[s.K] = a
			}
			a.C += s.C * w
			a.G += s.G * w
			a.R += s.R * w
			a.W += s.W * w
			a.I += s.I * w
			a.O += s.O * w
			a.HF += s.HF * w
			a.E += s.E * w
			a.P, a.M, a.V, a.N = max(a.P, s.P), max(a.M, s.M), max(a.V, s.V), max(a.N, s.N)
		}
		for k, sites := range rows[i].N {
			for a, b := range rows[i].U[k] { // each address in its own right, and what is left of them together below
				x := cm[k+"|"+a]
				if x == nil {
					x = &model.ConnS{K: k, S: know.Unnamed, A: a}
					cm[k+"|"+a] = x
				}
				x.I += b[0] / secs
				x.O += b[1] / secs
			}
			for site, b := range sites {
				if site == know.Unnamed {
					for _, v := range rows[i].U[k] {
						b[0], b[1] = max(0, b[0]-v[0]), max(0, b[1]-v[1])
					}
					if b[0]+b[1] < 1 {
						continue
					}
				}
				x := cm[k+"|"+site]
				if x == nil {
					x = &model.ConnS{K: k, S: site, A: site}
					cm[k+"|"+site] = x
				}
				x.I += b[0] / secs
				x.O += b[1] / secs
			}
		}
	}
	for _, a := range m {
		o.Apps = append(o.Apps, *a)
	}
	for _, c := range cm {
		o.Conns = append(o.Conns, *c)
	}
	return &o
}

// Span adds up what every program did between two moments.
func (h *Hub) Span(from, to int64) *model.Tick {
	if to-from > 2*3600_000 {
		return h.longSpan(from, to)
	}
	type connID struct {
		k, a string
		p    uint16
	}
	var f store.Fold
	m := map[string]*model.AppS{}
	cm := map[connID]*model.ConnS{}
	h.each(from, to, func(t *model.Tick) {
		f.Add(t)
		for i := range t.Apps {
			s := &t.Apps[i]
			a := m[s.K]
			if a == nil {
				a = &model.AppS{K: s.K}
				m[s.K] = a
			}
			a.C += s.C
			a.G += s.G
			a.R += s.R
			a.W += s.W
			a.I += s.I
			a.O += s.O
			a.HF += s.HF
			a.E += s.E
			a.P, a.M, a.V, a.L, a.N = max(a.P, s.P), max(a.M, s.M), max(a.V, s.V), max(a.L, s.L), max(a.N, s.N)
		}
		for i := range t.Conns {
			c := &t.Conns[i]
			k := connID{c.K, c.A, c.P}
			x := cm[k]
			if x == nil {
				y := *c
				y.I, y.O = 0, 0
				x = &y
				cm[k] = x
			}
			x.I += c.I
			x.O += c.O
			x.RT = max(x.RT, c.RT)
		}
	})
	if f.N == 0 {
		return nil
	}
	o := f.Done()
	for _, a := range m {
		for _, v := range []*float32{&a.C, &a.G, &a.R, &a.W, &a.I, &a.O, &a.HF, &a.E} {
			*v /= f.N
		}
		o.Apps = append(o.Apps, *a)
	}
	for _, c := range cm {
		c.I /= f.N
		c.O /= f.N
		o.Conns = append(o.Conns, *c)
	}
	return &o
}

func (h *Hub) Close() {
	close(h.quit)
	h.det.Close()
	if h.help.Closing != nil {
		h.help.Closing()
	}
	h.fl.Close()
	h.mu.Lock()
	h.appsDirty, h.incDirty = true, true
	h.mu.Unlock()
	h.Flush()
	h.hist.Close(h.store)
	h.mins.Close()
	h.store.Close()
}

// Vote records whether a verdict matched what the person saw.
func (h *Hub) Vote(id string, v int) bool {
	h.mu.Lock()
	var c *model.Incident
	for _, x := range h.incs {
		if x.ID == id {
			y := *x
			y.Vote = max(-1, min(1, v))
			*x = y
			c = &y
		}
	}
	h.incDirty = true
	h.mu.Unlock()
	if c != nil {
		h.Cast("incident", c)
	}
	return c != nil
}

// Sweep removes what nothing refers to any more: frame records of forgotten lag
// moments, and half-written files from a PC that went down.
func (h *Hub) Sweep() {
	h.mu.RLock()
	have := make(map[string]bool, len(h.incs))
	for _, i := range h.incs {
		have[i.ID+".json"] = true
	}
	h.mu.RUnlock()
	old := time.Now().Add(-24 * time.Hour)
	fs, _ := os.ReadDir(filepath.Join(h.store.Dir, "inc"))
	for _, f := range fs {
		if i, err := f.Info(); err == nil && !have[f.Name()] && i.ModTime().Before(old) {
			os.Remove(filepath.Join(h.store.Dir, "inc", f.Name()))
		}
	}
	for _, p := range []string{"*.tmp", "*/*.tmp", "raw/*/*.tmp"} {
		l, _ := filepath.Glob(filepath.Join(h.store.Dir, filepath.FromSlash(p)))
		for _, f := range l {
			if i, err := os.Stat(f); err == nil && i.ModTime().Before(old) {
				os.Remove(f)
			}
		}
	}
}
