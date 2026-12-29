package tune

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"sync"
	"time"

	"lookylook/internal/home"
	"lookylook/internal/hub"
	"lookylook/internal/model"
	"lookylook/internal/store"
)

// Tuning: which settings of this PC and its router hold it back, what changing
// each could do, and afterwards what it really did.

type Source struct {
	T string `json:"t"`
	U string `json:"u"`
}

type ScreenFact struct {
	Name string
	W, H int
	Hz   int
	Max  int // fastest it can go at this size
}

type DiskFact struct {
	Name      string // C:
	Free, All float64
	Windows   bool
}

// Facts is what the PC says about its own settings. -1 means it can't be read.
type Facts struct {
	Boot     int64
	Eleven   bool // Windows 11
	Screens  []ScreenFact
	GPU      string
	VRAM     int // MB
	Bar      int // MB of it the processor can reach at once
	Lanes    int // PCI Express lanes in use
	LanesMax int
	RAMType  string
	RAMNow   int
	RAMRated int
	Board    string
	Laptop   bool
	Sched    int // the graphics card schedules its own work
	Guard    int // Memory integrity
	Locked   int // Windows started from an encrypted drive. Only 1 is certain
	GameMode int
	Replay   int // recording the last minutes of play all the time
	Windowed int // optimisations for windowed games
	Saver    int // the Power saver plan is on
	Plan     string
	Wifi     bool
	Band     string // 2.4, 5, 6
	Signal   int    // %
	Link     int64  // bits a second
	LinkMax  int64  // fastest the adapter can do, 0 unknown
	Adapter  string
	MyIP     string
	Trim     int
	Doze     int // the network card may sleep between packets
	Disks    []DiskFact

	CPU      string
	WattNow  int // what the graphics card may draw, W. 0 unknown
	WattStd  int // as it left the factory
	WattMax  int
	Offset   int // MHz added to the graphics card's clock
	OffsetOK bool
	SSDs     []SSDFact
	Aspm     int // the power plan lets PCI Express links sleep: 0 never, 1 a little, 2 as much as possible
	NvTol    int // ms an SSD may take to wake up again, by the power plan
	WifiSave int // the power plan saves power on Wi-Fi: 0 not at all, up to 3
	Nic      []NicSet
	Air      *Air // the Wi-Fi around this PC, once asked for
}

// SSDFact is how an SSD is connected. The slot's own limit is taken into account.
type SSDFact struct {
	Name          string
	Gen, GenMax   int // PCI Express generation
	Lanes, LanMax int
}

// NicSet is one setting of the network card, in the words of its driver.
type NicSet struct{ Key, Name, Now, Raw string }

// Air is what the Wi-Fi card hears.
type Air struct {
	Denied bool // Windows hides it until Location is on
	Mine   *Net5
	Others []Net5
}

// Net5 is one network on the air: the channels it covers and how loud it is here.
type Net5 struct {
	Freq   int // MHz, the channel it calls on
	Mid    int // MHz, the middle of what it covers
	Width  int // MHz
	Signal int // dBm
}

// Prev is how a setting was before LookyLook changed it.
type Prev struct {
	Had bool   `json:"had"`
	V   string `json:"v"`
}

// Tuning is what the setting needs from Windows.
type IO interface {
	Facts() (*Facts, error)
	// Switch turns a setting to the suggested value and says how it was.
	Switch(id string) (Prev, error)
	Restore(id string, p Prev) error
	// Listen lets Facts look at the Wi-Fi networks around this PC. Windows can
	// ask for permission then, so it only happens after someone pressed for it.
	Listen(on bool)
}

type Gain struct {
	Text string  `json:"text"`
	Kind string  `json:"kind"` // yours: from this PC's own recording, tests: measured by others, sure: follows from the numbers, none: nobody knows
	Lo   float64 `json:"lo"`
	Hi   float64 `json:"hi"` // for sorting
}

type Item struct {
	ID      string   `json:"id"`
	Area    string   `json:"area"`  // play, net, disk, all: which numbers it can move
	Part    string   `json:"part"`  // gpu, board, disk, nic, router, win: where it sits
	Where   string   `json:"where"` // the program or page the setting is in
	Icon    string   `json:"icon"`
	Title   string   `json:"t"`
	Now     string   `json:"now"`
	To      string   `json:"to"`
	Why     []string `json:"why"`
	Gain    Gain     `json:"gain"`
	Risk    int      `json:"risk"` // 1 low, 2 medium
	Danger  string   `json:"danger"`
	Undo    string   `json:"undo"`
	Steps   []string `json:"steps"`
	Src     []Source `json:"src,omitempty"`
	Restart bool     `json:"restart,omitempty"`
	Can     bool     `json:"can,omitempty"`  // LookyLook can switch it
	Open    string   `json:"open,omitempty"` // the Windows page it's on
	Metric  string   `json:"metric"`
	Call    bool     `json:"call,omitempty"`  // it costs something other than time, so it isn't recommended
	Sight   bool     `json:"sight,omitempty"` // LookyLook can see for itself whether it's done
	Blind   bool     `json:"blind,omitempty"` // it can't see whether it's already so
	Hidden  bool     `json:"hidden,omitempty"`
	Trial   string   `json:"trial,omitempty"`
	sig     string
}

type Fine struct {
	Part  string `json:"part"`
	Title string `json:"t"`
	Say   string `json:"say"`
}

// Trial is one change being held against the time before it.
type Trial struct {
	ID     string `json:"id"`
	Item   string `json:"item,omitempty"`
	Title  string `json:"t"`
	Area   string `json:"area"`
	Icon   string `json:"icon"`
	Metric string `json:"metric"`
	Sig    string `json:"sig,omitempty"`
	Made   int64  `json:"made"`
	At     int64  `json:"at"` // when the change took effect; 0 while waiting for it
	From   int64  `json:"from"`
	End    int64  `json:"end,omitempty"`
	By     string `json:"by"` // lookylook, you, seen
	Prev   *Prev  `json:"prev,omitempty"`
	Undone bool   `json:"undone,omitempty"`
	Kept   bool   `json:"kept,omitempty"`
	Wait   string `json:"wait,omitempty"` // restart, or do: not done yet

	Game    string   `json:"game,omitempty"`
	Results []Result `json:"results,omitempty"`
	Mixed   []string `json:"mixed,omitempty"` // other changes that overlap with it
	Before  string   `json:"before,omitempty"`
	After   string   `json:"after,omitempty"`
}

type tuneState struct {
	Router home.RouterInfo  `json:"router"`
	Trials []*Trial         `json:"trials"`
	Hide   map[string]int64 `json:"hide"`
	Air    bool             `json:"air,omitempty"`
	Seen   map[string]bool  `json:"seen"` // suggestions that stood open at the last look
}

type Tuner struct {
	h        *hub.Hub
	io       IO
	RouterOf func() home.RouterInfo // from the home network
	PCName   func() string

	mu    sync.Mutex
	st    tuneState
	facts *Facts
	err   error
	read  int64
	week  *weekStat
	weekT int64
	res   map[string]cachedRes
}

type cachedRes struct {
	min  int64
	res  []Result
	game string
}

func New(h *hub.Hub, io IO) *Tuner {
	t := &Tuner{h: h, io: io, res: map[string]cachedRes{}, RouterOf: func() home.RouterInfo { return home.RouterInfo{} }, PCName: func() string { return "" }}
	h.Store().LoadJSON("tune.json", &t.st)
	for _, tr := range t.st.Trials {
		if tr.By == "blackbox" { // the name until 1.5.3
			tr.By = "lookylook"
		}
	}
	if t.st.Hide == nil {
		t.st.Hide = map[string]int64{}
	}
	if t.st.Seen == nil {
		t.st.Seen = map[string]bool{}
	}
	if io != nil {
		io.Listen(t.st.Air)
	}
	h.Minutes().Hold(t.held)
	return t
}

// held is the time before every change that is still being measured. Without it
// the side to compare with would shrink once the minutes in it are old enough to
// be deleted. A finished one has its results and needs them no longer.
func (t *Tuner) held() (l [][2]int64) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, tr := range t.st.Trials {
		if tr.At != 0 && tr.End == 0 {
			l = append(l, [2]int64{tr.From, tr.At})
		}
	}
	return
}

func (t *Tuner) save() { t.h.Store().SaveJSON("tune.json", &t.st) }

// Run looks at the settings after the start and every hour, so that a change
// made in the BIOS or in Windows is noticed and measured from the right moment.
func (t *Tuner) Run(stop <-chan struct{}) {
	wait := 20 * time.Second
	for {
		select {
		case <-stop:
			return
		case <-time.After(wait):
		}
		wait = time.Hour
		t.mu.Lock()
		t.look(time.Now().UnixMilli())
		t.mu.Unlock()
	}
}

// look reads the settings again and starts what was waiting for them.
func (t *Tuner) look(now int64) {
	if t.io == nil {
		t.err = errors.New("Settings can only be read on Windows")
		return
	}
	f, err := t.io.Facts()
	t.read, t.err = now, err
	if err != nil {
		return
	}
	t.facts = f
	open := map[string]*Item{}
	items, _, right := t.items(now)
	for i := range items {
		open[items[i].ID] = &items[i]
	}
	changed := false
	for _, tr := range t.st.Trials {
		if tr.At != 0 || tr.End != 0 || tr.Item == "" {
			continue
		}
		it := open[tr.Item]
		switch {
		case tr.Wait == "restart" && f.Boot > tr.Made:
			tr.At, tr.Wait, changed = f.Boot, "", true
		case tr.Wait == "do" && it == nil && right[tr.Item]: // LookyLook can see it's done
			tr.At, tr.Wait, changed = max(tr.Made, min(f.Boot, now)), "", true
		}
	}
	for id := range t.st.Seen {
		if open[id] != nil || !right[id] || t.trialFor(id) != nil {
			continue
		}
		// Someone made this change without telling: measure it anyway.
		if d := itemNames[strings.SplitN(id, "-", 2)[0]]; d.title != "" {
			at := now
			if d.boot {
				at = f.Boot
			}
			t.st.Trials = append(t.st.Trials, &Trial{ID: model.RandHex(6), Item: id, Title: d.title, Area: d.area, Icon: d.icon, Metric: d.metric, Made: now, At: at, From: t.since(d.area, at), By: "seen"})
		}
		delete(t.st.Seen, id)
		changed = true
	}
	for id, it := range open {
		if it.Sight && !t.st.Seen[id] {
			t.st.Seen[id], changed = true, true
		}
	}
	if changed {
		t.save()
	}
}

// itemNames is what is needed to start measuring a change nobody announced.
var itemNames = map[string]struct {
	title, area, icon, metric string
	boot                      bool
}{
	"hz": {"Screen at its full speed", "play", "screen", "fps", false}, "expo": {"Memory at its rated speed", "play", "mem", "slow", true}, "rebar": {"Resizable BAR", "play", "gpu", "fps", true},
	"lanes": {"Graphics card on all its lanes", "play", "gpu", "fps", true}, "sched": {"Graphics card schedules its own work", "play", "gpu", "slow", true}, "guard": {"Memory integrity off", "play", "chip", "fps", true},
	"mode": {"Game Mode", "play", "console", "slow", false}, "replay": {"No recording in the background", "play", "gpu", "slow", false}, "windowed": {"Optimisations for windowed games", "play", "screen", "slow", false},
	"saver": {"Power saver off", "all", "power", "slow", false}, "band": {"Wi-Fi on 5 GHz", "net", "radio", "router", false}, "trim": {"TRIM", "disk", "disk", "disk", true},
	"gpupower": {"A lower power limit for the graphics card", "play", "gpu", "fpw", false}, "ssdawake": {"The SSD stays awake", "disk", "disk", "disk", false}, "ssdlink": {"SSD at its full link speed", "disk", "disk", "disk", true},
	"wsave": {"No power saving on Wi-Fi", "net", "wifi", "rspike", false}, "eee": {"Network card doesn't doze off", "net", "jack", "rloss", false},
	"wscan": {"Fewer searches for other networks", "net", "wifi", "rspike", false}, "duplex": {"Network cable speed on automatic", "net", "jack", "busy", false},
}

func (t *Tuner) trialFor(item string) *Trial {
	for i := len(t.st.Trials) - 1; i >= 0; i-- {
		if tr := t.st.Trials[i]; tr.Item == item && tr.End == 0 {
			return tr
		}
	}
	return nil
}

// since is where the time before begins: two weeks back, but not beyond the
// last change to the same part, because that was another PC, so to speak.
func (t *Tuner) since(area string, at int64) int64 {
	from := at - 14*86400_000
	for _, tr := range t.st.Trials {
		if tr.At != 0 && tr.At < at && (tr.Area == area || tr.Area == "all" || area == "all") {
			from = max(from, tr.At)
			if tr.Undone && tr.End < at {
				from = max(from, tr.End)
			}
		}
	}
	return from
}

// ---- what the recording says ----

type weekStat struct {
	hours      float64
	play       int // minutes in games
	game       string
	fps        float64
	cardFull   float64 // share of play in which the graphics card was the limit
	quiet      float64
	busy       float64
	busyMins   int
	busyWorst  float64
	routerMid  float64
	routerLoss int // minutes with a lost ping to the router
	spikes     int // minutes in which it took long to answer
	top        float64
	down, up   float64
}

func (t *Tuner) readWeek(now int64) *weekStat {
	if t.week != nil && now-t.weekT < 10*60_000 {
		return t.week
	}
	w := &weekStat{}
	var q, b, r, f []float32
	games := map[string]int{}
	full := 0
	t.h.Minutes().Each(now-7*86400_000, now, func(m *store.Minute) {
		w.hours += float64(m.N) / 3600
		if m.G != "" {
			games[m.G] += m.GN
			full += m.GB
			w.play += m.GN
			f = append(f, m.F)
		}
		if m.QN > 0 {
			q = append(q, m.Q)
		}
		if m.LN >= 8 {
			b = append(b, m.L)
			w.busyMins++
		}
		if m.RN > m.RX {
			r = append(r, m.R)
		}
		if m.RX > 0 {
			w.routerLoss++
		}
		if m.RW >= spikeMs {
			w.spikes++
		}
		w.top = math.Max(w.top, float64(m.B))
	})
	for g, n := range games {
		if n > games[w.game] || w.game == "" {
			w.game = g
		}
	}
	if w.play > 0 {
		w.cardFull = float64(full) / float64(w.play)
	}
	w.play /= 60
	w.fps, w.quiet, w.busy, w.routerMid = float64(model.Mid(f)), float64(model.Mid(q)), float64(model.Mid(b)), float64(model.Mid(r))
	if n := len(b); n > 0 {
		w.busyWorst = float64(b[n*9/10])
	}
	t.week, t.weekT = w, now
	return w
}

// limit says what a faster processor or memory can still do, given who the bottleneck is.
func (t *Tuner) limit(w *weekStat) string {
	if w.play < 30 {
		return ""
	}
	g := t.h.AppName(w.game)
	switch {
	case w.cardFull >= .8:
		return fmt.Sprintf("In %s your graphics card was already flat out %.0f%% of the time this week, so expect the low end: this helps when the processor is the one being waited for.", g, w.cardFull*100)
	case w.cardFull <= .35:
		return fmt.Sprintf("In %s your graphics card was flat out only %.0f%% of the time this week. The rest of the time it waited for the processor and memory, which is where this helps.", g, w.cardFull*100)
	}
	return fmt.Sprintf("In %s your graphics card was flat out %.0f%% of the time this week. In the rest, the processor and memory set the pace, and that's where this helps.", g, w.cardFull*100)
}

func orNothing(a, s, b string) string {
	if s == "" {
		return ""
	}
	return a + s + b
}

func fmtLink(v int64) string {
	if v >= 1e9 {
		return strings.Replace(fmt.Sprintf("%.1f Gbit/s", float64(v)/1e9), ".0", "", 1)
	}
	return fmt.Sprintf("%d Mbit/s", v/1e6)
}

// barCards are the ones whose maker supports reaching all memory at once.
func barCards(name string) bool {
	n := strings.ToUpper(name)
	for _, s := range []string{"RTX 30", "RTX 40", "RTX 50", "RTX 60", "RX 6", "RX 7", "RX 9", "ARC"} {
		if strings.Contains(n, s) {
			return true
		}
	}
	return false
}

func (t *Tuner) routerInfo() home.RouterInfo {
	r := t.RouterOf()
	if t.st.Router.Told {
		r.Maker, r.Model, r.Told = t.st.Router.Maker, t.st.Router.Model, true
	}
	r.Known = guideFor(r.Maker, r.Model) != anyRouter
	return r
}

// ---- measuring ----

type TuneView struct {
	Why     string          `json:"why,omitempty"` // it can't be read
	Items   []Item          `json:"items"`
	Fine    []Fine          `json:"fine"`
	Trials  []*Trial        `json:"trials"`
	Router  home.RouterInfo `json:"router"`
	Parts   []Part          `json:"parts"`
	Back    string          `json:"back,omitempty"` // progress of the look back
	Hours   float64         `json:"hours"`          // recorded this week
	Game    string          `json:"game,omitempty"`
	Metrics [][3]string     `json:"metrics"` // key, name, area
	Oldest  int64           `json:"oldest"`
	BusyAt  float64         `json:"busyAt"` // from how many bytes a second the line counts as busy
}

func (t *Tuner) View(now int64) *TuneView {
	t.mu.Lock()
	defer t.mu.Unlock()
	if now-t.read > 60_000 {
		t.look(now)
	}
	v := &TuneView{Items: []Item{}, Fine: []Fine{}, Trials: []*Trial{}, Router: t.routerInfo()}
	if t.err != nil && t.facts == nil {
		v.Why = t.err.Error()
	}
	if l, f, _ := t.items(now); l != nil || f != nil {
		v.Items, v.Fine = append(v.Items, l...), append(v.Fine, f...)
	}
	v.Parts = t.parts()
	v.Back = t.h.Minutes().Back()
	w := t.readWeek(now)
	v.Hours, v.Game, v.BusyAt = w.hours, w.game, math.Max(1.5e6, w.top*.4)
	for _, m := range allMetrics {
		a := "all"
		if m.Game {
			a = "play"
		} else if m.Net {
			a = "net"
		}
		v.Metrics = append(v.Metrics, [3]string{m.Key, m.Name, a})
	}
	for _, tr := range t.st.Trials {
		c := *tr
		c.Mixed = t.mixed(tr)
		if tr.End == 0 || tr.Results == nil {
			c.Results, c.Game = t.results(tr, now)
		}
		v.Trials = append(v.Trials, &c)
	}
	slices.SortStableFunc(v.Trials, func(a, b *Trial) int { // running first, newest first
		if (a.End == 0) != (b.End == 0) {
			return model.B2i(b.End == 0) - model.B2i(a.End == 0)
		}
		return model.B2i(b.Made > a.Made) - model.B2i(b.Made < a.Made)
	})
	return v
}

// mixed names other changes that happened while this one was being measured.
func (t *Tuner) mixed(tr *Trial) (l []string) {
	for _, o := range t.st.Trials {
		if o == tr || o.At == 0 || tr.At == 0 || o.At <= tr.At || (tr.End != 0 && o.At > tr.End) {
			continue
		}
		if o.Area == tr.Area || o.Area == "all" || tr.Area == "all" {
			l = append(l, o.Title)
		}
	}
	return
}

func (t *Tuner) results(tr *Trial, now int64) ([]Result, string) {
	if tr.At == 0 {
		return nil, ""
	}
	if c, ok := t.res[tr.ID]; ok && c.min == now/60000 {
		return c.res, c.game
	}
	end := now
	if tr.End != 0 {
		end = tr.End
	}
	var a, b []store.Minute
	ga, gb := map[string]int{}, map[string]int{}
	t.h.Minutes().Each(tr.From, end, func(m *store.Minute) {
		if m.T+60_000 <= tr.At {
			a = append(a, *m)
			if m.G != "" {
				ga[m.G]++
			}
		} else if m.T > tr.At { // the minute of the change itself counts for neither
			b = append(b, *m)
			if m.G != "" {
				gb[m.G]++
			}
		}
	})
	// One game only: two games side by side say nothing about the change.
	game, best := "", -1
	for g, n := range ga {
		if s := min(n, max(gb[g]*4, 1)); s > best || s == best && g < game {
			game, best = g, s
		}
	}
	if len(ga) == 0 {
		for g, n := range gb {
			if n > best {
				game, best = g, n
			}
		}
	}
	one := func(l []store.Minute) (o []store.Minute) {
		for _, m := range l {
			if m.G == game && game != "" {
				o = append(o, m)
			}
		}
		return
	}
	pa, pb := one(a), one(b)
	var out []Result
	if tr.Sig != "" {
		out = append(out, t.lagRate(tr, a, b, end))
	}
	order := slices.Clone(allMetrics)
	slices.SortStableFunc(order, func(x, y *Metric) int { return model.B2i(y.Key == tr.Metric) - model.B2i(x.Key == tr.Metric) })
	for _, m := range order {
		fits := tr.Area == "all" || m.Game && (tr.Area == "play" || tr.Area == "disk" && m.Key == "hitch") || m.Net && tr.Area == "net" || !m.Game && !m.Net && (tr.Area == "disk" || tr.Area == "play" && m.Key == "stall")
		if m.Key != tr.Metric && !fits {
			continue
		}
		var r Result
		if m.Game {
			r = m.compare(pa, pb)
		} else {
			r = m.compare(a, b)
		}
		out = append(out, r)
	}
	for i := range out {
		if i > 0 { // only the one that decides is drawn
			out[i].Before, out[i].After = nil, nil
		}
	}
	t.res[tr.ID] = cachedRes{now / 60000, out, game}
	return out, game
}

// lagRate compares how often one cause of lag came back.
func (t *Tuner) lagRate(tr *Trial, a, b []store.Minute, end int64) Result {
	at := map[int64]int{}
	for _, in := range t.h.Incidents() {
		if in.Sig == tr.Sig && in.T0 >= tr.From && in.T0 <= end {
			at[in.T0/60000*60000]++
		}
	}
	m := Metric{Key: "sig", Name: "Times it caused lag, an hour", Unit: "h", need: 120, rate: func(r *store.Minute) (int, float64) { return at[r.T], float64(r.N) }}
	return m.compare(a, b)
}

// Do carries out what the page asks for.
func (t *Tuner) Do(what, id, text string, n int64, now int64) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.facts == nil {
		t.look(now)
	}
	find := func() (*Item, error) {
		l, _, _ := t.items(now)
		for i := range l {
			if l[i].ID == id {
				return &l[i], nil
			}
		}
		return nil, errors.New("That setting is already right")
	}
	trial := func() (*Trial, error) {
		for _, tr := range t.st.Trials {
			if tr.ID == id {
				return tr, nil
			}
		}
		return nil, errors.New("That comparison isn't there any more")
	}
	start := func(it *Item, by string) *Trial {
		tr := &Trial{ID: model.RandHex(6), Item: it.ID, Title: it.Title, Area: it.Area, Icon: it.Icon, Metric: it.Metric, Sig: it.sig, Made: now, At: now, From: t.since(it.Area, now), By: by}
		t.st.Trials = append(t.st.Trials, tr)
		delete(t.st.Seen, it.ID)
		return tr
	}
	defer func() { t.save(); clear(t.res) }()
	switch what {
	case "switch":
		it, err := find()
		if err != nil {
			return err
		}
		if !it.Can || it.Call {
			return errors.New("LookyLook can't change this one for you")
		}
		if t.trialFor(it.ID) != nil {
			return errors.New("You're already measuring this one")
		}
		p, err := t.io.Switch(it.ID)
		if err != nil {
			return err
		}
		tr := start(it, "lookylook")
		tr.Prev = &p
		if it.Restart {
			tr.At, tr.Wait = 0, "restart"
		}
		t.read = 0
	case "begin": // the person is going to do it, or just did
		it, err := find()
		if err != nil {
			return err
		}
		if t.trialFor(it.ID) != nil {
			return errors.New("You're already measuring this one")
		}
		if it.Metric == "" {
			return errors.New("There's nothing to measure for this one")
		}
		tr := start(it, "you")
		if it.Sight { // wait until it can be seen
			tr.At, tr.Wait = 0, "do"
		}
	case "own": // any other change, now or in the past
		text = model.Short(strings.TrimSpace(text), 80)
		if text == "" {
			return errors.New("Say what you changed first")
		}
		if n <= 0 || n > now {
			n = now
		}
		m := metricOf(id)
		if m == nil {
			return errors.New("Choose what it should improve")
		}
		area, icon := "all", "chip"
		if m.Game {
			area, icon = "play", "console"
		} else if m.Net {
			area, icon = "net", "router"
		}
		t.st.Trials = append(t.st.Trials, &Trial{ID: model.RandHex(6), Title: text, Area: area, Icon: icon, Metric: m.Key, Made: now, At: n, From: t.since(area, n), By: "you"})
	case "done": // a waiting one, and the person says it's in place
		tr, err := trial()
		if err != nil {
			return err
		}
		if tr.At == 0 {
			tr.At, tr.Wait = now, ""
		}
	case "undo":
		tr, err := trial()
		if err != nil {
			return err
		}
		if tr.Prev != nil && !tr.Undone {
			if err := t.io.Restore(tr.Item, *tr.Prev); err != nil {
				return err
			}
			t.read = 0
		}
		t.finish(tr, now)
		tr.Undone = true
	case "keep":
		tr, err := trial()
		if err != nil {
			return err
		}
		t.finish(tr, now)
		tr.Kept = true
	case "forget":
		t.st.Trials = slices.DeleteFunc(t.st.Trials, func(x *Trial) bool { return x.ID == id })
	case "hide":
		t.st.Hide[id] = now
	case "show":
		delete(t.st.Hide, id)
	case "router":
		p := strings.SplitN(text, "|", 2)
		t.st.Router = home.RouterInfo{Maker: model.Short(strings.TrimSpace(p[0]), 40)}
		if len(p) == 2 {
			t.st.Router.Model = model.Short(strings.TrimSpace(p[1]), 60)
		}
		t.st.Router.Told = t.st.Router.Maker+t.st.Router.Model != ""
	case "air": // look at the Wi-Fi networks around this PC from now on
		t.st.Air = true
		if t.io != nil {
			t.io.Listen(true)
		}
		t.read = 0
	case "look":
		t.read = 0
	default:
		return errors.New("Nothing to do")
	}
	return nil
}

// finish freezes what was found, so it stays when the recordings are gone.
func (t *Tuner) finish(tr *Trial, now int64) {
	if tr.End != 0 {
		return
	}
	clear(t.res)
	tr.Results, tr.Game = t.results(tr, now)
	tr.End, tr.Wait = now, ""
	if tr.At == 0 {
		tr.At = now
	}
}

// ---- small readers, kept apart from Windows so they can be tested anywhere ----

// Windows keeps some choices as one line: "VRROptimizeEnable=0;SwapEffectUpgradeEnable=1;"
func getPref(s, name string) string {
	for _, p := range strings.Split(s, ";") {
		if k, v, ok := strings.Cut(p, "="); ok && strings.EqualFold(strings.TrimSpace(k), name) {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// setPref changes one choice in such a line, or takes it out when v is empty.
func setPref(s, name, v string) string {
	var out []string
	done := v == ""
	for _, p := range strings.Split(s, ";") {
		k, _, ok := strings.Cut(p, "=")
		if !ok {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(k), name) {
			if done {
				continue
			}
			p, done = name+"="+v, true
		}
		out = append(out, p)
	}
	if !done {
		out = append(out, name+"="+v)
	}
	if len(out) == 0 {
		return ""
	}
	return strings.Join(out, ";") + ";"
}

// edidName finds the product name a screen carries.
func edidName(b []byte) string {
	if len(b) < 128 || b[0] != 0 || b[1] != 0xFF {
		return ""
	}
	for i := 54; i+18 <= 126; i += 18 {
		if b[i] == 0 && b[i+1] == 0 && b[i+3] == 0xFC {
			s, _, _ := strings.Cut(string(b[i+5:i+18]), "\n")
			return strings.TrimSpace(s)
		}
	}
	return ""
}

// adapterTop reads a network card's top speed from its name.
func adapterTop(name string) int64 {
	n := strings.ToLower(strings.ReplaceAll(name, " ", ""))
	for _, x := range []struct {
		s string
		v int64
	}{{"2.5g", 25e8}, {"i225", 25e8}, {"i226", 25e8}, {"5gb", 5e9}, {"10g", 1e10}, {"e3100", 25e8}, {"gigabit", 1e9}, {"gbe", 1e9}, {"i219", 1e9}, {"i211", 1e9}} {
		if strings.Contains(n, x.s) {
			return x.v
		}
	}
	return 0
}
