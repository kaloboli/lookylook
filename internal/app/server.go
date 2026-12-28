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
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"lookylook"
	"lookylook/internal/flags"
	"lookylook/internal/model"
	"lookylook/internal/store"
)

var uiFS = lookylook.UI

// Server is only reachable from this PC, and only by a page that LookyLook
// itself opened. Everything it serves is read-only apart from its own settings.
type Server struct {
	h        *Hub
	cl       *Claude
	dv       *Devices
	home     *HomeNet
	tune     *Tuner
	up       *Updater
	port     int
	secret   string
	mu       sync.Mutex
	keys     map[string]time.Time
	opened   time.Time
	before   bool // recordings from an earlier start were here already
	looksMu  sync.Mutex
	carrying sync.Mutex
}

func NewServer(h *Hub) (*Server, net.Listener, error) {
	s := &Server{h: h, cl: NewClaude(h, keySealer), dv: NewDevices(h), keys: map[string]time.Time{}}
	h.devText = s.dv.Text
	if h.demo {
		s.dv.demo()
		s.home = demoHome(h, demoFound)
	} else {
		s.home = NewHomeNet(h, homeIO())
	}
	h.homeText = s.home.Text
	if h.demo {
		s.tune = demoTuner(h)
	} else {
		s.tune = NewTuner(h, tuneIO(s.dv.Hardware))
	}
	s.tune.router, s.tune.pc = s.home.RouterInfo, func() string { return h.pc.Name }
	go s.tune.Run(h.quit)
	h.closing = s.home.Save
	s.up = NewUpdater(func(u updateState) { h.cast("update", u) })
	go s.up.Run(func() bool {
		h.mu.RLock()
		defer h.mu.RUnlock()
		return h.set.Updates == "on"
	}, h.quit)
	h.homeSays = s.home.Report
	go s.home.Run(h.quit)
	go store.GiveBack(h.quit)
	p := filepath.Join(h.store.Dir, "session.key")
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
		if ok && s.h.ctl != nil {
			go s.h.ctl.OpenUI()
		}
		w.WriteHeader(204)
		return
	}
	if r.URL.Path == "/in" {
		k := r.URL.Query().Get("k")
		s.mu.Lock()
		t, ok := s.keys[k]
		delete(s.keys, k)
		s.mu.Unlock()
		if !ok || time.Since(t) > 2*time.Minute {
			if s.allowed(r) {
				http.Redirect(w, r, "/", 302)
				return
			}
			s.lockedOut(w)
			return
		}
		http.SetCookie(w, &http.Cookie{Name: s.cookie(), Value: s.secret, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: 400 * 86400})
		// A page, not a redirect, so that the strict cookie is sent on the next request.
		hd.Set("Content-Type", "text/html; charset=utf-8")
		to := "/"
		if r.URL.Query().Has("carry") {
			to = "/carry.html"
		}
		hd.Set("Refresh", "0; url="+to)
		w.Write([]byte("<!doctype html><title>LookyLook</title><body style='background:#1f262d'>"))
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
		if h.ctl != nil {
			auto, autoNote = h.ctl.Autostart()
			app = h.ctl.ClaudeApp()
		}
		groups, total := h.ev.Groups()
		for _, g := range groups {
			g.Arch = h.put.covers(g.Key, g.Last)
		}
		size, oldest := h.store.Size(), h.store.Oldest()
		h.mu.RLock()
		var src []model.SourceState
		for _, k := range h.order {
			src = append(src, *h.sources[k])
		}
		incs := h.incs
		if len(incs) > 800 {
			incs = incs[len(incs)-800:]
		}
		apps := make(map[string]model.AppInfo, len(h.apps))
		for k, v := range h.apps {
			apps[k] = *v
		}
		var last *model.Tick
		if !h.ring.Empty() {
			c := h.ring.Last
			last = &c
		}
		out := map[string]any{"version": model.Version, "demo": h.demo, "now": time.Now().UnixMilli(), "started": h.started, "pc": h.pc, "settings": h.set,
			"autostart": auto, "autostartNote": autoNote, "sources": src, "incidents": append([]*model.Incident{}, incs...), "apps": apps, "last": last,
			"events": groups, "eventTotal": total, "size": size, "oldest": oldest}
		h.mu.RUnlock()
		out["flags"] = h.fl.List()
		out["boards"] = h.boards()
		out["claude"] = s.cl.State(app)
		out["update"] = s.up.State()
		out["learning"] = !h.fl.Base.Ready
		h.hist.mu.Lock()
		out["fill"], out["learned"] = h.hist.fill, h.hist.link.Secs
		h.hist.mu.Unlock()
		s.json(w, r, out)
	case "/api/range":
		n := int(num("n"))
		if n < 10 || n > 4000 {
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
		h.store.LoadJSON(filepath.Join("inc", id+".json"), &ft)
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
	case "/api/insights":
		s.json(w, r, h.Insights())
	case "/api/about":
		id := q.Get("id")
		if !model.HexID.MatchString(id) {
			http.Error(w, "bad id", 400)
			return
		}
		s.json(w, r, h.About(id))
	case "/api/brief", "/api/asked":
		a := ask{From: num("from"), To: num("to"), Focus: q.Get("focus"), About: q.Get("about"), Dev: q.Get("dev"), Home: q.Get("home"), Sites: q.Get("sites") == "1", Q: q.Get("q")}
		if !a.ok(time.Now().UnixMilli()) {
			http.Error(w, "bad range", 400)
			return
		}
		if r.URL.Path == "/api/asked" {
			s.json(w, r, s.cl.Past(&a))
			return
		}
		h.mu.RLock()
		m := modelOf(h.set.Model)
		h.mu.RUnlock()
		b := h.Brief(a)
		s.json(w, r, map[string]any{"text": b, "cost": est(len(b), m), "model": m.Name})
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
		Set    *Settings         `json:"settings"`
		Key    string            `json:"key"`
		What   string            `json:"what"`
		Ask    *ask              `json:"ask"`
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
		if f := h.fl.SetKnown(b.ID, b.Known); f != nil {
			h.cast("flag", f)
			s.home.FlagKnown(b.ID, b.Known)
		}
	case "/api/looks":
		if err := s.keepLooks(b.Looks); err != nil {
			http.Error(w, "Couldn't keep them", 500)
			return
		}
	case "/api/boards":
		if !h.keepBoards(b.Boards) {
			http.Error(w, "Couldn't keep the arrangement", 400)
			return
		}
	case "/api/archive":
		s.json(w, r, map[string]any{"ids": h.Archive(b.What, b.IDs, b.On, time.Now().UnixMilli())})
		return
	case "/api/vote":
		if !h.Vote(b.ID, b.Vote) {
			http.NotFound(w, r)
			return
		}
	case "/api/autostart":
		if h.ctl == nil {
			http.Error(w, "Not available here", 400)
			return
		}
		if err := h.ctl.SetAutostart(b.On); err != nil {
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
		s.json(w, r, map[string]any{"note": note, "claude": s.cl.State(h.ctl == nil || h.ctl.ClaudeApp())})
		return
	case "/api/claude/hand", "/api/claude/text", "/api/claude/ask":
		if b.Ask == nil || !b.Ask.ok(time.Now().UnixMilli()) {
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
		n.Model = modelOf(n.Model).ID
		if n.Updates != "on" && n.Updates != "off" {
			n.Updates = ""
		}
		if ip := net.ParseIP(strings.TrimSpace(n.PingHost)); ip == nil || ip.To4() == nil {
			http.Error(w, "That needs to be an address such as 1.1.1.1", 400)
			return
		}
		h.mu.Lock()
		h.set = n
		h.mu.Unlock()
		h.store.SaveJSON("settings.json", n)
		if h.ctl != nil {
			h.ctl.Apply(n)
		}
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
	if s.h.ctl == nil {
		return errors.New("This works in the Windows app, not in the demo")
	}
	switch what {
	case "folder":
		a := s.h.App(id)
		if a == nil || a.Path == "" {
			return errors.New("Windows doesn't say where this file is")
		}
		return s.h.ctl.Show("folder", a.Path)
	case "device":
		d := s.dv.find(id)
		if d == nil || d.inst == "" {
			return errors.New("This part has no page in Device Manager")
		}
		return s.h.ctl.Show("device", d.inst)
	case "page":
		if p := winPages[id]; p != "" {
			return s.h.ctl.Show("page", p)
		}
	}
	return errors.New("Nothing to open")
}

// answer streams Claude's reply, one JSON object per line.
func (s *Server) answer(w http.ResponseWriter, r *http.Request, a ask, more bool) {
	fl, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "no stream", 500)
		return
	}
	w.Header().Set("Content-Type", "application/x-ndjson")
	enc := json.NewEncoder(w)
	send := func(e piece) { enc.Encode(e); fl.Flush() }
	send(piece{"start": true})
	if err := s.cl.Ask(r.Context(), a, more, send); err != nil && r.Context().Err() == nil {
		t := err.Error()
		if errors.Is(err, context.DeadlineExceeded) {
			t = "Claude took too long to answer. Try again."
		}
		send(piece{"err": t})
	}
}

func (s *Server) icon(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/icon/"), ".png")
	if !model.HexID.MatchString(id) {
		http.NotFound(w, r)
		return
	}
	p := filepath.Join(s.h.store.Dir, "icons", id+".png")
	b, err := os.ReadFile(p)
	if err != nil {
		if a := s.h.App(id); a != nil && s.h.ctl != nil {
			b = s.h.ctl.Icon(a)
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
	c := make(chan []byte, 128)
	s.h.mu.Lock()
	s.h.subs[c] = true
	s.h.mu.Unlock()
	defer func() {
		s.h.mu.Lock()
		delete(s.h.subs, c)
		s.h.mu.Unlock()
	}()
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

// Report is a plain text health summary that is safe to paste to someone helping.
func (h *Hub) Report() string {
	home := ""
	if h.homeSays != nil {
		home = h.homeSays()
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	var b strings.Builder
	fmt.Fprintf(&b, "LookyLook %s\n%s, %s, %d threads, %s, %d GB\nAdministrator: %v\nRunning since %s\n\nSources\n", model.Version, h.pc.OS, h.pc.CPU, h.pc.Cores, h.pc.GPU, h.pc.RAM, h.pc.Admin, time.UnixMilli(h.started).Format("2006-01-02 15:04:05"))
	for _, k := range h.order {
		s := h.sources[k]
		st := []string{"off", "ok", "FAILED"}[s.OK]
		fmt.Fprintf(&b, "  %-7s %-26s %s\n", st, s.Name, s.Note)
	}
	if !h.ring.Empty() {
		t := h.ring.Last
		t.Apps, t.Conns = nil, nil
		j, _ := json.Marshal(t)
		fmt.Fprintf(&b, "\nLast second\n  %s\n  %d programs, %d connections\n", j, len(h.ring.Last.Apps), len(h.ring.Last.Conns))
	}
	right, wrong := 0, 0
	for _, i := range h.incs {
		if i.Vote > 0 {
			right++
		} else if i.Vote < 0 {
			wrong++
		}
	}
	fmt.Fprintf(&b, "\n%d lag events on record, verdicts rated: %d right, %d wrong\n", len(h.incs), right, wrong)
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	mb := func(v uint64) float64 { return float64(v) / (1 << 20) }
	self := float32(0)
	for _, x := range h.ring.Last.Apps {
		if a := h.apps[x.K]; a != nil && strings.EqualFold(a.Path, flags.OwnPath) {
			self = x.M
		}
	}
	fmt.Fprintf(&b, "\nMemory\n  %.1f MB in Windows' books, %.1f MB in use, %.1f MB spare, %.1f MB for Go itself, %d tasks\n", self, mb(m.HeapInuse), mb(m.HeapIdle-m.HeapReleased), mb(m.StackSys+m.MSpanSys+m.MCacheSys+m.GCSys+m.OtherSys+m.BuckHashSys), runtime.NumGoroutine())
	fmt.Fprintf(&b, "\nHome network\n  %s\n", home)
	return b.String()
}
