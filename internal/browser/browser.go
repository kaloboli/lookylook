package browser

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"lookylook/internal/hub"
	"lookylook/internal/model"
)

const (
	file     = "browser.json"
	heap     = 2 << 20 // sent in a day to an extension's own address before it's worth a flag
	quietFor = 90_000  // the add-on reports every 15 s
	mostRows = 400
)

// Row is what one extension sent to one place, as the add-on tells it.
type Row struct {
	X     string `json:"x"`
	Name  string `json:"name"`
	To    string `json:"to"`
	First int64  `json:"first"`
	Last  int64  `json:"last"`
	N     int64  `json:"n"`
	Up    int64  `json:"up"`
	Live  int64  `json:"live,omitempty"`
	Sev   int    `json:"sev"`
	What  string `json:"what"` // quiet, pages, follows, names, heap
	Sites int    `json:"sites,omitempty"`
	Open  int    `json:"open,omitempty"`
	Size  int64  `json:"size,omitempty"`
	Known bool   `json:"known,omitempty"`

	Title string `json:"title,omitempty"`
	Why   string `json:"why,omitempty"`
	Flag  string `json:"flag,omitempty"`
}

func (r *Row) key() string { return r.X + " " + r.To }

type kept struct {
	Key  string `json:"key,omitempty"` // a hash of the add-on's key, once allowed
	Ver  string `json:"ver,omitempty"`
	Seen int64  `json:"seen,omitempty"`
	Rows []*Row `json:"rows,omitempty"`
}

type Watch struct {
	h    *hub.Hub
	root string // Firefox's folder

	mu    sync.Mutex
	k     kept
	dirty bool
	fresh bool // rows came from the add-on since this start
	wait  struct {
		key, code string
		t         int64
	}
	tell map[string]bool // "I know this", pressed here and not yet passed on

	scan  sync.Mutex
	at    time.Time
	had   map[string]*Ext
	exts  []*Ext
	priv  bool
	found bool
}

func New(h *hub.Hub, root string) *Watch {
	w := &Watch{h: h, root: root, tell: map[string]bool{}, had: map[string]*Ext{}}
	h.Store().LoadJSON(file, &w.k)
	w.k.Rows = slices.DeleteFunc(w.k.Rows, func(r *Row) bool { return r == nil })
	return w
}

// Root is where Firefox keeps its profiles for whoever is signed in.
func Root() string {
	if d := os.Getenv("APPDATA"); d != "" {
		return filepath.Join(d, "Mozilla", "Firefox")
	}
	return ""
}

func (w *Watch) Run(quit <-chan struct{}) {
	next := time.NewTimer(3 * time.Minute)
	defer next.Stop()
	for {
		select {
		case <-quit:
			w.save()
			return
		case <-next.C:
			w.look(time.Now().UnixMilli())
			w.save()
			next.Reset(20 * time.Minute)
		}
	}
}

func (w *Watch) save() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.dirty {
		w.h.Store().SaveJSON(file, w.k)
		w.dirty = false
	}
}

func hash(k string) string { s := sha256.Sum256([]byte(k)); return hex.EncodeToString(s[:]) }

// ---- the add-on ----

var goodKey = regexp.MustCompile(`^[0-9a-f]{32}$`)

type Report struct {
	Key  string `json:"key"`
	V    string `json:"v"`
	Rows []*Row `json:"rows"`
}

type Answer struct {
	Known map[string]bool `json:"known,omitempty"`
	Again bool            `json:"again,omitempty"` // send the whole list
}

// ErrWait means that somebody has to press Allow first.
var ErrWait = errors.New("waiting for you to allow it")

func (w *Watch) Hear(r Report, now int64) (*Answer, error) {
	if !goodKey.MatchString(r.Key) {
		return nil, errors.New("bad key")
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.k.Key != hash(r.Key) {
		if w.wait.key != r.Key && now-w.wait.t < quietFor { // one at a time, so the code shown is the one that's asking
			return nil, ErrWait
		}
		w.wait.key, w.wait.code, w.wait.t = r.Key, strings.ToUpper(r.Key[:4]), now
		return nil, ErrWait
	}
	w.k.Ver, w.k.Seen, w.dirty = model.Short(r.V, 20), now, true
	if r.Rows != nil {
		w.k.Rows, w.fresh = w.k.Rows[:0:0], true
		for _, x := range r.Rows[:min(len(r.Rows), mostRows)] {
			if x == nil || x.X == "" || x.To == "" {
				continue
			}
			x.X, x.Name, x.To = model.Short(x.X, 120), model.Short(x.Name, 80), model.Short(x.To, 120)
			x.Title, x.Why, x.Flag = "", "", ""
			x.describe()
			if on, ok := w.tell[x.key()]; ok {
				x.Known = on
			}
			w.k.Rows = append(w.k.Rows, x)
			w.flag(x, now)
		}
	}
	a := &Answer{Again: !w.fresh, Known: w.tell}
	w.tell = map[string]bool{}
	return a, nil
}

// describe says it in words. The add-on's popup.js has the same sentences.
func (r *Row) describe() {
	n := func() string {
		return fmt.Sprintf("It did so on %d of the %d sites opened, about %s each time, to %s.", r.Sites, r.Open, model.FmtBytes(float64(r.Size)), r.To)
	}
	switch r.What {
	case "pages":
		r.Sev, r.Title = 3, "sends a page’s worth of data when you open a site"
		r.Why = n() + " That is how an extension that copies your pages behaves."
	case "follows":
		r.Sev, r.Title = 2, "reports to its maker when you open a site"
		r.Why = n() + " That is enough for the address of the page, not for the page itself."
	case "names":
		r.Sev, r.Title = 2, "tells "+r.To+" which sites you visit"
		r.Why = fmt.Sprintf("The name of the site was in the address it called, on %d sites.", r.Sites)
	case "heap":
		r.Sev, r.Title = 2, "sent "+model.FmtBytes(float64(r.Size))+" to "+r.To
		r.Why = "Not tied to the pages you open. Sync and backup look like this."
	default:
		r.Sev, r.What = 1, "quiet"
	}
}

func (w *Watch) flag(r *Row, now int64) {
	if r.Sev < 2 {
		return
	}
	next := "If it doesn't need your pages for what it does, turn it off or remove it under Add-ons in Firefox. Otherwise press I know this."
	if strings.HasPrefix(r.X, "?") {
		next = "Firefox doesn't say which extension it is. Turn them off one at a time until it stops."
	}
	fl := model.Flag{T: now, Sev: r.Sev, Rule: "browser-ext", App: w.app(), Title: r.Name + " " + r.Title, Why: r.Why,
		Benign: "Translators, spelling checkers, password managers and shopping helpers need some of this to work.", Next: next, Detail: r.Name + ", to " + r.To}
	if r.Known {
		r.Flag = model.HashID(fl.Rule + "|" + fl.App + "|" + fl.Detail)
		if f := w.h.Flags().SetKnown(r.Flag, true); f != nil {
			return
		}
		r.Flag = ""
		return
	}
	r.Flag = w.h.Flags().Home(fl)
}

// app is Firefox among the recorded programs.
func (w *Watch) app() string { return w.h.AppByExe("firefox.exe") }

// ---- without the add-on ----

func (w *Watch) read() {
	w.scan.Lock()
	defer w.scan.Unlock()
	if time.Since(w.at) < 5*time.Minute || w.root == "" {
		return
	}
	w.at = time.Now()
	by := map[string]*Ext{}
	w.found, w.priv = false, false
	for _, p := range profiles(w.root) {
		l, err := extensions(p, w.had)
		if err != nil {
			continue
		}
		w.found, w.priv = true, w.priv || private(p)
		for _, e := range l {
			if o := by[e.ID]; o == nil || e.On && !o.On {
				by[e.ID] = e
			}
		}
	}
	w.exts = w.exts[:0:0]
	for _, e := range by {
		w.exts = append(w.exts, e)
	}
}

type Guess struct {
	To string  `json:"to"`
	I  float64 `json:"i"`
	O  float64 `json:"o"`
}

type Line struct {
	*Ext
	Guess []Guess `json:"guess,omitempty"` // places only its code names, that Firefox talked to
	Rows  []*Row  `json:"rows,omitempty"`
}

type Addon struct {
	State string `json:"state"` // none, waiting, on, off
	Code  string `json:"code,omitempty"`
	Ver   string `json:"ver,omitempty"`
	Seen  int64  `json:"seen,omitempty"`
}

type View struct {
	Found   bool    `json:"found"`
	Private bool    `json:"private"`
	App     string  `json:"app"`
	Exts    []*Line `json:"exts"`
	Addon   Addon   `json:"addon"`
}

// guesses matches where Firefox sent things in the past day with the addresses
// that only one extension's code names.
func (w *Watch) guesses(exts []*Ext, now int64) map[string][]Guess {
	owner := map[string]string{}
	for _, e := range exts {
		for _, h := range e.Hosts {
			if _, ok := owner[h]; ok || !e.On {
				owner[h] = ""
			} else {
				owner[h] = e.ID
			}
		}
	}
	out := map[string][]Guess{}
	id := w.app()
	if id == "" {
		return out
	}
	for s, v := range w.h.Sites(id, now-86400_000, now) {
		if x := owner[s]; x != "" {
			out[x] = append(out[x], Guess{s, v[0], v[1]})
		}
	}
	for _, l := range out {
		slices.SortFunc(l, func(a, b Guess) int { return cmp.Or(cmp.Compare(b.O, a.O), cmp.Compare(a.To, b.To)) })
	}
	return out
}

// look raises what can be told without the add-on. With it, guessing would only
// say the same thing twice.
func (w *Watch) look(now int64) {
	v := w.View(now)
	if v.Addon.State == "on" {
		return
	}
	for _, e := range v.Exts {
		for _, g := range e.Guess {
			if e.Reach != "every" || g.O < heap || g.O < g.I { // a site you visit sends far more than it gets
				continue
			}
			w.h.Flags().Home(model.Flag{T: now, Sev: 2, Rule: "browser-ext", App: v.App, Title: fmt.Sprintf("%s has probably sent %s to %s", e.Name, model.FmtBytes(g.O), g.To),
				Why:    "It may read every site you open, only its code names that address, and Firefox sent more there today than came back.",
				Benign: "Sync, backup, translating or checking your spelling. Or you used that site yourself.",
				Next:   "Install LookyLook's add-on for Firefox to know for sure. It's on the Network page, under Browser extensions.", Detail: e.Name + ", to " + g.To})
		}
	}
}

func (w *Watch) View(now int64) *View {
	w.read()
	w.scan.Lock()
	exts := slices.Clone(w.exts)
	v := &View{Found: w.found, Private: w.priv, App: w.app(), Exts: []*Line{}}
	w.scan.Unlock()
	guess := w.guesses(exts, now)

	w.mu.Lock()
	defer w.mu.Unlock()
	by := map[string]*Line{}
	for _, e := range exts {
		by[e.ID] = &Line{Ext: e, Guess: guess[e.ID]}
	}
	for _, r := range w.k.Rows {
		l := by[r.X]
		if l == nil { // loaded for a try, or gone since
			l = &Line{Ext: &Ext{ID: r.X, Name: r.Name, On: true}}
			by[r.X] = l
		}
		c := *r
		l.Rows = append(l.Rows, &c)
	}
	for _, l := range by {
		v.Exts = append(v.Exts, l)
	}
	slices.SortFunc(v.Exts, func(a, b *Line) int {
		return cmp.Or(cmp.Compare(b.sev(), a.sev()), cmp.Compare(rank(b), rank(a)), cmp.Compare(b.sent(), a.sent()), cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)), cmp.Compare(a.ID, b.ID))
	})
	v.Addon = Addon{State: "none", Ver: w.k.Ver, Seen: w.k.Seen}
	switch {
	case w.wait.key != "" && now-w.wait.t < quietFor:
		v.Addon.State, v.Addon.Code = "waiting", w.wait.code
	case w.k.Key != "" && now-w.k.Seen < quietFor:
		v.Addon.State = "on"
	case w.k.Key != "":
		v.Addon.State = "off"
	}
	return v
}

func (l *Line) sev() (n int) {
	for _, r := range l.Rows {
		if r.Sev > 1 && !r.Known {
			n = max(n, r.Sev)
		}
	}
	return
}

func (l *Line) sent() (n float64) {
	for _, r := range l.Rows {
		n += float64(r.Up)
	}
	if len(l.Rows) == 0 {
		for _, g := range l.Guess {
			n += g.O
		}
	}
	return
}

func rank(l *Line) int {
	n := map[string]int{"every": 2, "some": 1}[l.Reach]
	if l.On {
		n += 3
	}
	return n
}

// Do is what the page can ask for.
func (w *Watch) Do(what, id string, on bool, now int64) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	switch what {
	case "allow":
		if w.wait.key == "" || w.wait.code != id || now-w.wait.t >= quietFor {
			return errors.New("The add-on isn't asking any more. Press Connect in it again.")
		}
		w.k, w.fresh = kept{Key: hash(w.wait.key), Seen: now}, false
		w.wait.key = ""
	case "forget":
		w.k, w.fresh = kept{}, false
	case "known":
		i := slices.IndexFunc(w.k.Rows, func(r *Row) bool { return r.key() == id })
		if i < 0 {
			return errors.New("That one is gone")
		}
		w.know(w.k.Rows[i], on)
	default:
		return errors.New("bad request")
	}
	w.dirty = true
	return nil
}

func (w *Watch) know(r *Row, on bool) {
	r.Known, w.tell[r.key()], w.dirty = on, on, true
	if f := w.h.Flags().SetKnown(r.Flag, on); f != nil {
		w.h.Cast("flag", f)
	}
}

// FlagKnown keeps an extension in step with its warning on the Flags page.
func (w *Watch) FlagKnown(id string, on bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, r := range w.k.Rows {
		if id != "" && r.Flag == id {
			r.Known, w.tell[r.key()], w.dirty = on, on, true
		}
	}
}
