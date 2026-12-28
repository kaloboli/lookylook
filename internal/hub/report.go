package hub

import (
	"encoding/json"
	"fmt"
	"runtime"
	"strings"
	"time"

	"lookylook/internal/flags"
	"lookylook/internal/model"
)

// Report is a plain text health summary that is safe to paste to someone helping.
func (h *Hub) Report() string {
	home := ""
	if h.help.HomeSum != nil {
		home = h.help.HomeSum()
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
