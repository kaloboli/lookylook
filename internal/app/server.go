package app

import (
	"compress/gzip"
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"lookylook"
	"lookylook/internal/browser"
	"lookylook/internal/claude"
	"lookylook/internal/devices"
	"lookylook/internal/home"
	"lookylook/internal/hub"
	"lookylook/internal/model"
	"lookylook/internal/store"
	"lookylook/internal/tune"
	"lookylook/internal/update"
)

var uiFS = lookylook.UI

// Server is only reachable from this PC, and only by a page that LookyLook
// itself opened. Everything it serves is read-only apart from its own settings.
type Server struct {
	h        *hub.Hub
	cl       *claude.Client
	dv       *devices.Devices
	home     *home.Net
	tune     *tune.Tuner
	browser  *browser.Watch
	up       *update.Updater
	port     int
	secret   string
	mu       sync.Mutex
	keys     map[string]time.Time
	opened   time.Time
	before   bool // recordings from an earlier start were here already
	looksMu  sync.Mutex
	carrying sync.Mutex
}

func NewServer(h *hub.Hub) (*Server, net.Listener, error) {
	s := &Server{h: h, cl: claude.New(h, claude.KeySealer), dv: devices.New(h), keys: map[string]time.Time{}}
	if h.Demo() {
		s.dv.Demo()
		s.home = home.Demo(h, home.DemoFound)
	} else {
		s.home = home.New(h, home.System())
	}
	if h.Demo() {
		s.tune = tune.Demo(h)
		s.browser = browser.Demo(h)
	} else {
		s.browser = browser.New(h, browser.Root())
		go s.browser.Run(h.Quit())
		s.tune = tune.New(h, tune.System(s.dv.Hardware))
	}
	s.tune.RouterOf, s.tune.PCName = s.home.RouterInfo, func() string { return h.PC().Name }
	go s.tune.Run(h.Quit())
	s.up = update.New(func(u update.State) { h.Cast("update", u) })
	go s.up.Run(func() bool { return h.Settings().Updates == "on" }, h.Quit())
	h.SetHelp(hub.Help{Device: s.dv.Text, Home: s.home.Text, HomeSum: s.home.Report, Closing: s.home.Save})
	go s.home.Run(h.Quit())
	go store.GiveBack(h.Quit())
	p := filepath.Join(h.Store().Dir, "session.key")
	if b, err := os.ReadFile(p); err == nil && len(b) == 64 {
		s.secret, s.before = string(b), true
	} else {
		s.secret = model.RandHex(32)
		os.WriteFile(p, []byte(s.secret), 0o600)
	}
	var ln net.Listener
	var err error
	for _, port := range []int{47811, 47812, 47813, 0} {
		ln, err = net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", port))
		if err == nil {
			break
		}
	}
	if err != nil {
		return nil, nil, err
	}
	s.port = ln.Addr().(*net.TCPAddr).Port
	return s, ln, nil
}

// Link makes a single-use address for a new window.
func (s *Server) Link() string {
	k := model.RandHex(16)
	s.mu.Lock()
	for o, t := range s.keys {
		if time.Since(t) > 2*time.Minute {
			delete(s.keys, o)
		}
	}
	s.keys[k] = time.Now()
	s.mu.Unlock()
	return fmt.Sprintf("http://127.0.0.1:%d/in?k=%s", s.port, k)
}

func (s *Server) cookie() string { return fmt.Sprintf("lookylook%d", s.port) }

func (s *Server) allowed(r *http.Request) bool {
	c, err := r.Cookie(s.cookie())
	return err == nil && subtle.ConstantTimeCompare([]byte(c.Value), []byte(s.secret)) == 1
}

type gzw struct {
	http.ResponseWriter
	z *gzip.Writer
}

func (g gzw) Write(b []byte) (int, error) { return g.z.Write(b) }

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Host != fmt.Sprintf("127.0.0.1:%d", s.port) && r.Host != fmt.Sprintf("localhost:%d", s.port) {
		http.Error(w, "wrong host", 421)
		return
	}
	hd := w.Header()
	hd.Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
	hd.Set("X-Content-Type-Options", "nosniff")
	hd.Set("Referrer-Policy", "no-referrer")
	hd.Set("Cache-Control", "no-store")

	if r.URL.Path == "/ping" {
		w.Write([]byte("lookylook"))
		return
	}
	if r.URL.Path == "/version" {
		w.Write([]byte(model.Version))
		return
	}
	if r.Method == "POST" && r.Header.Get("X-LookyLook") != "1" {
		http.Error(w, "no", 403)
		return
	}
	if r.URL.Path == "/open" && r.Method == "POST" {
		s.mu.Lock()
		ok := time.Since(s.opened) > 2*time.Second
		if ok {
			s.opened = time.Now()
		}
		s.mu.Unlock()
		if ok && s.h.Control() != nil {
			go s.h.Control().OpenUI()
		}
		w.WriteHeader(204)
		return
	}
	if r.URL.Path == "/in" {
		home := "/"
		if s.h.Settings().Bare {
			home = "/bare.html"
		}
		k := r.URL.Query().Get("k")
		s.mu.Lock()
		t, ok := s.keys[k]
		delete(s.keys, k)
		s.mu.Unlock()
		if !ok || time.Since(t) > 2*time.Minute {
			if s.allowed(r) {
				http.Redirect(w, r, home, 302)
				return
			}
			s.lockedOut(w)
			return
		}
		http.SetCookie(w, &http.Cookie{Name: s.cookie(), Value: s.secret, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: 400 * 86400})
		// A page, not a redirect, so that the strict cookie is sent on the next request.
		hd.Set("Content-Type", "text/html; charset=utf-8")
		to := home
		if r.URL.Query().Has("carry") {
			to = "/carry.html"
		}
		hd.Set("Refresh", "0; url="+to)
		w.Write([]byte("<!doctype html><title>LookyLook</title><body style='background:#1f262d'>"))
		return
	}
	if r.URL.Path == "/addon" && r.Method == "POST" {
		s.addon(w, r)
		return
	}
	if !s.allowed(r) {
		s.lockedOut(w)
		return
	}
	if r.Method == "POST" {
		s.post(w, r)
		return
	}
	switch {
	case r.URL.Path == "/api/stream":
		s.stream(w, r)
	case strings.HasPrefix(r.URL.Path, "/api/"):
		s.get(w, r)
	case r.URL.Path == "/chosen.js":
		s.serveLooks(w)
	case strings.HasPrefix(r.URL.Path, "/icon/"):
		s.icon(w, r)
	default:
		sub, _ := fs.Sub(uiFS, "ui")
		if strings.HasSuffix(r.URL.Path, ".woff2") {
			hd.Set("Cache-Control", "max-age=31536000")
			hd.Set("Content-Type", "font/woff2")
		}
		http.FileServer(http.FS(sub)).ServeHTTP(w, r)
	}
}

// addon takes what LookyLook's own browser add-on saw. It has a key instead of
// the cookie, and the key counts once somebody pressed Allow on the page. Web
// pages can't get here: the X-LookyLook header makes their browser ask first,
// and nothing answers that.
func (s *Server) addon(w http.ResponseWriter, r *http.Request) {
	if o := r.Header.Get("Origin"); o != "" && !strings.HasPrefix(o, "moz-extension://") {
		http.Error(w, "no", 403)
		return
	}
	var b browser.Report
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 512<<10)).Decode(&b); err != nil {
		http.Error(w, "bad request", 400)
		return
	}
	a, err := s.browser.Hear(b, time.Now().UnixMilli())
	switch {
	case errors.Is(err, browser.ErrWait):
		w.WriteHeader(202)
	case err != nil:
		http.Error(w, err.Error(), 400)
	default:
		s.json(w, r, a)
	}
}

func (s *Server) lockedOut(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(401)
	w.Write([]byte(`<!doctype html><meta charset="utf-8"><title>LookyLook</title><body style="margin:0;height:100vh;display:grid;place-items:center;background:#1f262d;color:#e9eef2;font:16px system-ui"><p>Open LookyLook from its icon next to the clock.</p>`))
}

var zips = sync.Pool{New: func() any { z, _ := gzip.NewWriterLevel(io.Discard, 1); return z }}

func (s *Server) json(w http.ResponseWriter, r *http.Request, v any) {
	w.Header().Set("Content-Type", "application/json")
	if strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
		w.Header().Set("Content-Encoding", "gzip")
		z := zips.Get().(*gzip.Writer) // each one is close to a megabyte, so they get reused
		z.Reset(w)
		json.NewEncoder(gzw{w, z}).Encode(v)
		z.Close()
		z.Reset(io.Discard)
		zips.Put(z)
		return
	}
	json.NewEncoder(w).Encode(v)
}

func span(w http.ResponseWriter, num func(string) int64) (int64, int64, bool) {
	from, to := num("from"), num("to")
	if to <= from || to-from > 100*86400_000 {
		http.Error(w, "bad range", 400)
		return 0, 0, false
	}
	return from, to, true
}

func (s *Server) get(w http.ResponseWriter, r *http.Request) {
	h := s.h
	q := r.URL.Query()
	num := func(k string) int64 { n, _ := strconv.ParseInt(q.Get(k), 10, 64); return n }
	switch r.URL.Path {
	case "/api/boot":
		auto, autoNote, app := false, "", true
		if h.Control() != nil {
			auto, autoNote = h.Control().Autostart()
			app = h.Control().ClaudeApp()
		}
		out := h.State()
		out["autostart"], out["autostartNote"] = auto, autoNote
		out["claude"] = s.cl.State(app)
		out["update"] = s.up.State()
		s.json(w, r, out)
	case "/api/range":
		n := int(num("n"))
		if n < 10 || n > 8000 {
			n = 900
		}
		from, to := num("from"), num("to")
		if to <= from || to-from > 40*86400_000 {
			http.Error(w, "bad range", 400)
			return
		}
		v := h.Range(from, to, n)
		if v == nil {
			v = []model.Tick{}
		}
		s.json(w, r, v)
	case "/api/at":
		s.json(w, r, h.At(num("t")))
	case "/api/span":
		s.json(w, r, h.Span(num("from"), num("to")))
	case "/api/who":
		from, to, ok := span(w, num)
		if ok {
			s.json(w, r, h.Who(model.ResIndex(q.Get("res")), from, to, int(max(20, min(num("n"), 600)))))
		}
	case "/api/score":
		from, to, ok := span(w, num)
		if ok {
			s.json(w, r, h.Score(from, to, int(max(20, min(num("n"), 600))), int(max(4, min(num("most"), 40)))))
		}
	case "/api/program":
		id := q.Get("id")
		if !model.HexID.MatchString(id) {
			http.Error(w, "bad id", 400)
			return
		}
		from, to, ok := span(w, num)
		if ok {
			s.json(w, r, h.Program(id, from, to, int(max(20, min(num("n"), 900)))))
		}
	case "/api/calm":
		if from, to, ok := span(w, num); ok {
			p, _ := strconv.ParseFloat(q.Get("p"), 64)
			if !(p > 0 && p < 100) {
				p = 0
			}
			s.json(w, r, h.Calm(from, to, p))
		}
	case "/api/hours":
		id := q.Get("id")
		if !model.HexID.MatchString(id) {
			http.Error(w, "bad id", 400)
			return
		}
		s.json(w, r, h.Hours(id, time.Now().UnixMilli()))
	case "/api/incident":
		id := q.Get("id")
		if !model.HexID.MatchString(id) {
			http.Error(w, "bad id", 400)
			return
		}
		ft := []model.FramePt{}
		h.Store().LoadJSON(filepath.Join("inc", id+".json"), &ft)
		s.json(w, r, map[string]any{"ft": ft})
	case "/api/lags":
		s.json(w, r, h.Lags())
	case "/api/devices":
		v, err := s.dv.List()
		if err != nil {
			http.Error(w, err.Error(), 503)
			return
		}
		s.json(w, r, v)
	case "/api/tune":
		s.json(w, r, s.tune.View(time.Now().UnixMilli()))
	case "/api/fonts":
		s.json(w, r, fontNames())
	case "/api/net":
		s.json(w, r, s.home.View(q.Get("watch") == "1"))
	case "/api/browser":
		s.json(w, r, s.browser.View(time.Now().UnixMilli()))
	case "/api/insights":
		s.json(w, r, h.Findings())
	case "/api/about":
		id := q.Get("id")
		if !model.HexID.MatchString(id) {
			http.Error(w, "bad id", 400)
			return
		}
		s.json(w, r, h.About(id))
	case "/api/brief", "/api/asked":
		a := hub.Ask{From: num("from"), To: num("to"), Focus: q.Get("focus"), About: q.Get("about"), Dev: q.Get("dev"), Home: q.Get("home"), Sites: q.Get("sites") == "1", Q: q.Get("q")}
		if !a.OK(time.Now().UnixMilli()) {
			http.Error(w, "bad range", 400)
			return
		}
		if r.URL.Path == "/api/asked" {
			s.json(w, r, s.cl.Past(&a))
			return
		}
		m := hub.ModelOf(h.Settings().Model)
		b := h.Brief(a)
		s.json(w, r, map[string]any{"text": b, "cost": claude.Cost(len(b), m), "model": m.Name})
	case "/api/licences":
		s.json(w, r, licences())
	case "/api/report":
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Write([]byte(h.Report()))
	default:
		http.NotFound(w, r)
	}
}

func (s *Server) post(w http.ResponseWriter, r *http.Request) {
	h := s.h
	var b struct {
		ID     string            `json:"id"`
		Known  bool              `json:"known"`
		On     bool              `json:"on"`
		Vote   int               `json:"vote"`
		Set    *hub.Settings     `json:"settings"`
		Key    string            `json:"key"`
		What   string            `json:"what"`
		Ask    *hub.Ask          `json:"ask"`
		More   bool              `json:"more"`
		Text   string            `json:"text"`
		Looks  map[string]string `json:"looks"`
		N      int               `json:"n"`
		At     float64           `json:"at"`
		IDs    []string          `json:"ids"`
		Boards json.RawMessage   `json:"boards"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256<<10)).Decode(&b); err != nil {
		http.Error(w, "bad request", 400)
		return
	}
	switch r.URL.Path {
	case "/api/flag":
		if f := h.Flags().SetKnown(b.ID, b.Known); f != nil {
			h.Cast("flag", f)
			s.home.FlagKnown(b.ID, b.Known)
			s.browser.FlagKnown(b.ID, b.Known)
		}
	case "/api/looks":
		if err := s.keepLooks(b.Looks); err != nil {
			http.Error(w, "Couldn't keep them", 500)
			return
		}
	case "/api/boards":
		if !h.KeepBoards(b.Boards) {
			http.Error(w, "Couldn't keep the arrangement", 400)
			return
		}
	case "/api/archive":
		s.json(w, r, map[string]any{"ids": h.Archive(b.What, b.IDs, b.On, time.Now().UnixMilli())})
		return
	case "/api/mark":
		s.json(w, r, map[string]any{"ids": h.Mark(b.What, b.IDs, b.Vote, time.Now().UnixMilli())})
		return
	case "/api/vote":
		if !h.Vote(b.ID, b.Vote) {
			http.NotFound(w, r)
			return
		}
	case "/api/autostart":
		if h.Control() == nil {
			http.Error(w, "Not available here", 400)
			return
		}
		if err := h.Control().SetAutostart(b.On); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
	case "/api/devices/check":
		if err := s.dv.Check(); err != nil {
			http.Error(w, err.Error(), 503)
			return
		}
	case "/api/net":
		if err := s.home.Do(b.What, b.ID, b.Text, b.N); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		s.json(w, r, s.home.View(true))
		return
	case "/api/browser":
		if err := s.browser.Do(b.What, b.ID, b.On, time.Now().UnixMilli()); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		s.json(w, r, s.browser.View(time.Now().UnixMilli()))
		return
	case "/api/tune":
		if err := s.tune.Do(b.What, b.ID, b.Text, int64(b.At), time.Now().UnixMilli()); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		s.json(w, r, s.tune.View(time.Now().UnixMilli()))
		return
	case "/api/update":
		var err error
		switch b.What {
		case "check":
			err = s.up.Check()
		case "install":
			err = s.up.Install()
		default:
			err = errors.New("bad request")
		}
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		s.json(w, r, s.up.State())
		return
	case "/api/open":
		if err := s.open(b.What, b.ID); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
	case "/api/claude/key":
		note, err := s.cl.SetKey(r.Context(), b.Key)
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		s.json(w, r, map[string]any{"note": note, "claude": s.cl.State(h.Control() == nil || h.Control().ClaudeApp())})
		return
	case "/api/claude/hand", "/api/claude/text", "/api/claude/ask":
		if b.Ask == nil || !b.Ask.OK(time.Now().UnixMilli()) {
			http.Error(w, "bad range", 400)
			return
		}
		if b.Ask.Q == "" {
			http.Error(w, "Type a question first", 400)
			return
		}
		switch r.URL.Path {
		case "/api/claude/hand":
			link, _, err := s.cl.Hand(*b.Ask)
			if err != nil {
				http.Error(w, err.Error(), 500)
				return
			}
			s.json(w, r, map[string]any{"link": link})
		case "/api/claude/text":
			s.json(w, r, map[string]any{"text": s.cl.Text(*b.Ask)})
		default:
			s.answer(w, r, *b.Ask, b.More)
		}
		return
	case "/api/settings":
		if b.Set == nil {
			http.Error(w, "bad request", 400)
			return
		}
		n := *b.Set
		n.Keep = max(1, min(n.Keep, 60))
		n.Cap = max(200, min(n.Cap, 20000))
		n.Price = max(0, min(n.Price, 100))
		n.Money = model.Short(n.Money, 4)
		if n.Avg == 0 {
			n.Avg = 30
		}
		n.Avg = max(5, min(n.Avg, 600))
		if !(n.Pct >= 1 && n.Pct <= 99.9) {
			n.Pct = 95
		}
		n.Model = hub.ModelOf(n.Model).ID
		if n.Updates != "on" && n.Updates != "off" {
			n.Updates = ""
		}
		if ip := net.ParseIP(strings.TrimSpace(n.PingHost)); ip == nil || ip.To4() == nil {
			http.Error(w, "That needs to be an address such as 1.1.1.1", 400)
			return
		}
		h.KeepSettings(n)
	default:
		http.NotFound(w, r)
		return
	}
	w.WriteHeader(204)
}

// Windows pages the menus can open. Nothing else is accepted.
var winPages = map[string]string{
	"startup": "ms-settings:startupapps", "updates": "ms-settings:windowsupdate-optionalupdates", "power": "ms-settings:powersleep",
	"sound": "ms-settings:sound", "display": "ms-settings:display", "bluetooth": "ms-settings:bluetooth", "network": "ms-settings:network-status",
	"graphics": "ms-settings:display-advancedgraphics", "screen": "ms-settings:display-advanced", "captures": "ms-settings:gaming-gamedvr", "gamemode": "ms-settings:gaming-gamemode", "storage": "ms-settings:storagesense", "guard": "windowsdefender://coreisolation/", "plans": "control.exe", "location": "ms-settings:privacy-location",
	"devmgr": "devmgmt.msc", "events": "eventvwr.msc", "taskmgr": "taskmgr.exe",
}

// open shows something in Windows. The page names it by id; the path always
// comes from the recording, never from the page.
func (s *Server) open(what, id string) error {
	if s.h.Control() == nil {
		return errors.New("This works in the Windows app, not in the demo")
	}
	switch what {
	case "folder":
		a := s.h.App(id)
		if a == nil || a.Path == "" {
			return errors.New("Windows doesn't say where this file is")
		}
		return s.h.Control().Show("folder", a.Path)
	case "device":
		d := s.dv.Find(id)
		if d == nil || d.Inst == "" {
			return errors.New("This part has no page in Device Manager")
		}
		return s.h.Control().Show("device", d.Inst)
	case "page":
		if p := winPages[id]; p != "" {
			return s.h.Control().Show("page", p)
		}
	}
	return errors.New("Nothing to open")
}

// answer streams Claude's reply, one JSON object per line.
func (s *Server) answer(w http.ResponseWriter, r *http.Request, a hub.Ask, more bool) {
	fl, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "no stream", 500)
		return
	}
	w.Header().Set("Content-Type", "application/x-ndjson")
	enc := json.NewEncoder(w)
	send := func(e claude.Piece) { enc.Encode(e); fl.Flush() }
	send(claude.Piece{"start": true})
	if err := s.cl.Ask(r.Context(), a, more, send); err != nil && r.Context().Err() == nil {
		t := err.Error()
		if errors.Is(err, context.DeadlineExceeded) {
			t = "Claude took too long to answer. Try again."
		}
		send(claude.Piece{"err": t})
	}
}

func (s *Server) icon(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/icon/"), ".png")
	if !model.HexID.MatchString(id) {
		http.NotFound(w, r)
		return
	}
	p := filepath.Join(s.h.Store().Dir, "icons", id+".png")
	b, err := os.ReadFile(p)
	if err != nil {
		if a := s.h.App(id); a != nil && s.h.Control() != nil {
			b = s.h.Control().Icon(a)
			if len(b) > 0 {
				os.WriteFile(p, b, 0o644)
			}
		}
	}
	if len(b) == 0 {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "max-age=86400")
	w.Write(b)
}

func (s *Server) stream(w http.ResponseWriter, r *http.Request) {
	fl, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "no stream", 500)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	c, done := s.h.Listen()
	defer done()
	fmt.Fprint(w, "retry: 1500\n\n")
	fl.Flush()
	beat := time.NewTicker(10 * time.Second)
	defer beat.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case b := <-c:
			w.Write([]byte("data: "))
			w.Write(b)
			w.Write([]byte("\n\n"))
			fl.Flush()
		case <-beat.C:
			fmt.Fprint(w, ": beat\n\n")
			fl.Flush()
		}
	}
}
