package hub

import (
	"slices"
	"time"

	"lookylook/internal/events"
	"lookylook/internal/flags"
	"lookylook/internal/model"
	"lookylook/internal/store"
)

// What the rest of LookyLook asks the hub for. The parts that change while it
// runs are handed out as copies, or for as long as a function takes.

func (h *Hub) Store() *store.Store      { return h.store }
func (h *Hub) Events() *events.EventLog { return h.ev }
func (h *Hub) Flags() *flags.Flagger    { return h.fl }
func (h *Hub) History() *History        { return h.hist }
func (h *Hub) Minutes() *store.Minutes  { return h.mins }
func (h *Hub) Demo() bool               { return h.demo }
func (h *Hub) Quit() <-chan struct{}    { return h.quit }

func (h *Hub) PC() model.PCInfo {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.pc
}

// NameGPU sets the graphics card's name as its own driver gives it.
func (h *Hub) NameGPU(name string) {
	h.mu.Lock()
	h.pc.GPU = name
	h.mu.Unlock()
}

func (h *Hub) Settings() Settings {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.set
}

func (h *Hub) KeepSettings(n Settings) {
	h.mu.Lock()
	h.set = n
	h.mu.Unlock()
	h.store.SaveJSON("settings.json", n)
	if h.ctl != nil {
		h.ctl.Apply(n)
	}
}

// Control is nil when there is no program window to ask, as in the demo on Linux.
func (h *Hub) Control() Control     { return h.ctl }
func (h *Hub) SetControl(c Control) { h.ctl = c }

// Help is what other parts add to the hub's own texts, and do when it closes.
type Help struct {
	Device  func(id string) string // one device of the PC in words, for Claude
	Home    func(id string) string // the home network in words, for Claude
	HomeSum func() string
	Closing func()
}

func (h *Hub) SetHelp(p Help) { h.help = p }

// Recent lets fn read the last quarter of an hour while nothing is added to it.
func (h *Hub) Recent(fn func(r *store.Recent)) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	fn(&h.ring)
}

// Incidents are the lag moments on record, oldest first. They must not be changed.
func (h *Hub) Incidents() []*model.Incident {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return slices.Clone(h.incs)
}

// Listen gives everything that is cast from now on, until done is called.
func (h *Hub) Listen() (news <-chan []byte, done func()) {
	c := make(chan []byte, 128)
	h.mu.Lock()
	h.subs[c] = true
	h.mu.Unlock()
	return c, func() {
		h.mu.Lock()
		delete(h.subs, c)
		h.mu.Unlock()
	}
}

// State is everything the page needs to know from the hub when it opens.
func (h *Hub) State() map[string]any {
	groups, total := h.ev.Groups()
	for _, g := range groups {
		g.Arch, g.Mark = h.put.covers(g.Key, g.Last), h.put.mark(g.Key)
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
		"sources": src, "incidents": append([]*model.Incident{}, incs...), "apps": apps, "last": last,
		"events": groups, "eventTotal": total, "size": size, "oldest": oldest}
	h.mu.RUnlock()
	out["flags"] = h.fl.List()
	out["boards"] = h.boards()
	out["learning"] = !h.fl.Base.Ready
	h.hist.mu.Lock()
	out["fill"], out["learned"] = h.hist.fill, h.hist.link.Secs
	h.hist.mu.Unlock()
	return out
}
