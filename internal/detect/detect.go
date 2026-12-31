package detect

import (
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"
	"sync"

	"lookylook/internal/model"
	"lookylook/internal/store"
)

// The detector works from one idea: lag is always something waiting in a queue.
// It notices the wait (a late frame, a frozen PC, a slow ping), then looks at
// every queue in the same moment and ranks which one was backed up, and by whom.

type base struct {
	cpu, gpu, io, mem float64
	n                 int
}

type Detector struct {
	mu     sync.Mutex // a last reading can come in while LookyLook closes
	over   bool
	Name   func(id string) string
	Info   func(id string) *model.AppInfo
	Frames func(app string, t0, t1 int64) []model.FramePt
	Events func(t0, t1 int64) []model.RawEvent
	Emit   func(*model.Incident)
	Remove func(id string)

	Ring   []model.Tick
	apps   map[string]*base
	seen   map[string]int64
	pnBase float64
	pgBase float64
	clk    float64
	MaxNet float64
	open   map[string]*track
	done   []*model.Incident
	ticks  int

	drop    *dropout // connection trouble going on now
	AsksTwo bool     // the recorder asks a second address when the first is silent
	oneLost uint32   // the first address's pings in the same seconds as below
	twoLost uint32   // the second address's last pings, one bit each, set when lost
	mute    int      // seconds in a row in which only the first address was silent
	muted   bool
}

type track struct {
	hits, quiet int
	inc         *model.Incident
	t0          int64
}

type rule struct {
	kind string
	need int // seconds in a row before it counts
	hold int // quiet seconds before it is over
	test func(d *Detector, t *model.Tick) (bool, float32, float32, int)
}

var feltKinds = map[string]bool{"stutter": true, "freeze": true, "hang": true}

var rules = []rule{
	{"stutter", 1, 3, func(d *Detector, t *model.Tick) (bool, float32, float32, int) {
		if len(t.Hit) < 2 || t.Fg != t.Game || len(d.Ring) < 3 || d.Ring[len(d.Ring)-2].Fg != t.Game || d.Ring[len(d.Ring)-3].Fg != t.Game {
			return false, 0, 0, 0
		}
		var worst, lost float32
		for i := 1; i < len(t.Hit); i += 2 {
			worst = max(worst, t.Hit[i])
			lost += t.Hit[i]
		}
		return true, worst, lost, len(t.Hit) / 2
	}},
	{"freeze", 1, 3, func(d *Detector, t *model.Tick) (bool, float32, float32, int) {
		return t.Stall >= 200, t.Stall, t.Stall, 1
	}},
	{"hang", 1, 2, func(d *Detector, t *model.Tick) (bool, float32, float32, int) {
		return t.Hung && t.Fg != "", 0, 1000, 0
	}},
	{"heat", 5, 10, func(d *Detector, t *model.Tick) (bool, float32, float32, int) {
		return burning(t) || t.CpuT >= 95, max(t.GpuT, t.CpuT), 0, 0
	}},
	{"vram", 6, 10, func(d *Detector, t *model.Tick) (bool, float32, float32, int) {
		return t.VTot > 0 && t.VMem/t.VTot >= 0.97, t.VMem / max(t.VTot, 1) * 100, 0, 0
	}},
	{"mem", 4, 10, func(d *Detector, t *model.Tick) (bool, float32, float32, int) {
		return t.MTot > 0 && (t.Mem/t.MTot >= 0.94 || (t.CTot > 0 && t.Com/t.CTot >= 0.94)), t.Mem / max(t.MTot, 1) * 100, 0, 0
	}},
	{"cpu", 4, 4, func(d *Detector, t *model.Tick) (bool, float32, float32, int) { return t.CPU >= 92, t.CPU, 0, 0 }},
	{"disk", 3, 4, func(d *Detector, t *model.Tick) (bool, float32, float32, int) {
		return t.DLat >= 400 || (t.DAct >= 95 && t.DLat >= 80), t.DLat, 0, 0
	}},
}

func New() *Detector {
	return &Detector{apps: map[string]*base{}, seen: map[string]int64{}, open: map[string]*track{}}
}

func (d *Detector) Push(t *model.Tick) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.over {
		return
	}
	if n := len(d.Ring); n > 0 && (float32(t.T-d.Ring[n-1].T) > 5000+t.Stall*1.5 || t.T < d.Ring[n-1].T) {
		// The PC slept or the clock moved. Nothing before this can explain anything after.
		d.Ring = d.Ring[:0]
		for k, tr := range d.open {
			if tr.inc != nil {
				d.finish(tr.inc)
			}
			delete(d.open, k)
		}
		d.CloseNet()
	}
	t.Heard = t.PN == -1 && t.Outside()
	d.Ring = append(d.Ring, *t)
	d.Ring[len(d.Ring)-1].Conns = nil // verdicts never look at single connections
	if len(d.Ring) > 120 {
		d.Ring = append(d.Ring[:0], d.Ring[len(d.Ring)-120:]...)
	}
	d.ticks++
	busy := false
	for i := range rules {
		r := &rules[i]
		tr := d.open[r.kind]
		on, worst, lost, cnt := r.test(d, t)
		if on {
			busy = true
			if tr == nil {
				tr = &track{t0: t.T}
				if r.kind == "stutter" && t.Hit[0] < 0 {
					tr.t0 += int64(t.Hit[0]) // a long hitch is only seen once it ends
				}
				if r.kind == "freeze" && t.Stall > 1000 {
					tr.t0 -= int64(t.Stall)
				}
				d.open[r.kind] = tr
			}
			tr.hits++
			tr.quiet = 0
			if tr.inc == nil && tr.hits >= r.need {
				tr.inc = &model.Incident{ID: model.HashID(fmt.Sprint(r.kind, tr.t0)), Kind: r.kind, T0: tr.t0, Open: true}
				if r.kind == "hang" {
					tr.inc.T0 -= 5000 // Windows waits five seconds before calling it hung
				}
			}
			if in := tr.inc; in != nil {
				in.T1 = t.T + 999
				in.Worst = max(in.Worst, worst)
				in.Lost += lost
				in.Count += cnt
				if in.App == "" {
					in.App = d.victim(r.kind, t)
				}
			}
			continue
		}
		if tr == nil {
			continue
		}
		tr.quiet++
		if tr.inc == nil {
			delete(d.open, r.kind)
		} else if tr.quiet >= r.hold {
			delete(d.open, r.kind)
			d.finish(tr.inc)
		}
	}
	busy = d.watchNet(t) || busy
	d.Learn(t, busy)
}

func (d *Detector) victim(kind string, t *model.Tick) string {
	switch kind {
	case "stutter":
		return t.Game
	case "hang":
		return t.Fg
	case "freeze":
		if t.Game != "" && t.Game == t.Fg {
			return t.Game
		}
	}
	return ""
}

// Learn keeps track of what normal looks like, slowly, and not while something is wrong.
func (d *Detector) Learn(t *model.Tick, busy bool) {
	a := 0.03
	if busy {
		a = 0.004
	}
	for i := range t.Apps {
		s := &t.Apps[i]
		b := d.apps[s.K]
		if b == nil {
			b = &base{cpu: float64(s.C) * 0.2, gpu: float64(s.G), io: float64(s.R+s.W) * 0.2, mem: float64(s.M)}
			d.apps[s.K] = b
		}
		b.n++
		b.cpu += a * (float64(s.C) - b.cpu)
		b.gpu += a * (float64(s.G) - b.gpu)
		b.io += a * (float64(s.R+s.W) - b.io)
		b.mem += a * (float64(s.M) - b.mem)
		d.seen[s.K] = t.T
	}
	if d.ticks%600 == 0 {
		for k, at := range d.seen {
			if t.T-at > 3600_000 {
				delete(d.seen, k)
				delete(d.apps, k)
			}
		}
	}
	ew := func(p *float64, v float32) {
		if v <= 0 {
			return
		}
		if *p == 0 {
			*p = float64(v)
			return
		}
		r := 0.02
		if float64(v) > *p*2 {
			r = 0.002 // a spike should not become the new normal
		}
		*p += r * (float64(v) - *p)
	}
	ew(&d.pnBase, t.PN)
	ew(&d.pgBase, t.PG)
	if t.CPU > 15 {
		ew(&d.clk, t.Clk)
	}
	d.MaxNet = math.Max(d.MaxNet*0.99998, float64(t.NI+t.NO))
}

// Carried tells it what the connection is known to manage, so that a restart
// doesn't make the first bit of traffic look like a lot.
func (d *Detector) Carried(most float64) {
	d.mu.Lock()
	d.MaxNet = math.Max(d.MaxNet, most)
	d.mu.Unlock()
}

func (d *Detector) Window(t0, t1 int64) []model.Tick {
	var w []model.Tick
	for _, t := range d.Ring {
		if t.T >= t0-1000 && t.T <= t1+1000 {
			w = append(w, t)
		}
	}
	return w
}

type peak struct {
	model.AppS
	base  *base
	start bool
	bytes float64
}

// peaks finds each program's worst second in the window.
func (d *Detector) peaks(w []model.Tick) map[string]*peak {
	m := map[string]*peak{}
	for i := range w {
		for _, s := range w[i].Apps {
			p := m[s.K]
			if p == nil {
				b := d.apps[s.K]
				if b == nil {
					b = &base{}
				}
				p = &peak{AppS: model.AppS{K: s.K}, base: b}
				m[s.K] = p
			}
			p.C, p.P, p.G = max(p.C, s.C), max(p.P, s.P, s.C), max(p.G, s.G)
			p.V, p.M = max(p.V, s.V), max(p.M, s.M)
			p.R, p.W, p.L = max(p.R, s.R), max(p.W, s.W), max(p.L, s.L)
			p.I, p.O, p.HF = max(p.I, s.I), max(p.O, s.O), max(p.HF, s.HF)
			p.bytes += float64(s.R + s.W)
			p.start = p.start || s.S
		}
	}
	return m
}

func sorted(m map[string]*peak, by func(*peak) float64) []*peak {
	v := make([]*peak, 0, len(m))
	for _, p := range m {
		v = append(v, p)
	}
	sort.Slice(v, func(i, j int) bool {
		a, b := by(v[i]), by(v[j])
		if a != b {
			return a > b
		}
		return v[i].K < v[j].K
	})
	return v
}

func (d *Detector) finish(in *model.Incident) {
	in.Open = false
	w := d.Window(in.T0, in.T1)
	if len(w) == 0 {
		return
	}
	in.Causes = d.Causes(in, w)
	d.describe(in, w)
	in.V, in.Aside = Rules, d.aside(in)
	if d.Frames != nil && in.App != "" && (in.Kind == "stutter" || in.Kind == "freeze") {
		in.FT = thin(d.Frames(in.App, in.T0-2000, in.T1+2000), 900)
	}

	// A resource being maxed out is only evidence if lag was actually felt then.
	for i := len(d.done) - 1; i >= 0 && i >= len(d.done)-12; i-- {
		o := d.done[i]
		if in.T0 > o.T1+3000 || o.T0 > in.T1+3000 {
			continue
		}
		switch {
		case !feltKinds[in.Kind] && feltKinds[o.Kind]:
			return
		case in.Kind == "stutter" && o.Kind == "freeze":
			return
		case (feltKinds[in.Kind] && !feltKinds[o.Kind]) || (in.Kind == "freeze" && o.Kind == "stutter"):
			d.done = append(d.done[:i], d.done[i+1:]...)
			if d.Remove != nil {
				d.Remove(o.ID)
			}
		}
	}
	// The same thing again within half a minute is one episode, not two.
	if n := len(d.done); n > 0 {
		if o := d.done[n-1]; o.Sig == in.Sig && in.T0-o.T1 < 30000 {
			o.T1 = in.T1
			o.Worst = max(o.Worst, in.Worst)
			o.Lost += in.Lost
			o.Count += in.Count
			o.Sev = max(o.Sev, in.Sev)
			if in.Aside == "" {
				o.Aside = ""
			}
			o.FT = thin(append(o.FT, in.FT...), 900)
			if len(in.Causes) > 0 && in.Causes[0].Score > o.Causes[0].Score {
				o.Causes, o.Conf = in.Causes, in.Conf
			}
			if o.Aside != "" && unexplained(o) && o.Aside == in.Aside && !d.switched(in) {
				o.Aside = d.byItself(o) // many small ones add up
			}
			d.what(o)
			d.Emit(o)
			return
		}
	}
	d.done = append(d.done, in)
	if len(d.done) > 40 {
		d.done = d.done[len(d.done)-40:]
	}
	d.Emit(in)
}

func thin(v []model.FramePt, n int) []model.FramePt {
	if len(v) <= n {
		return v
	}
	out := make([]model.FramePt, 0, n)
	step := float64(len(v)) / float64(n)
	for i := 0; i < n; i++ {
		a, b := int(float64(i)*step), int(float64(i+1)*step)
		m := v[a]
		for j := a; j < b && j < len(v); j++ {
			if v[j].Ms > m.Ms {
				m = v[j]
			}
		}
		out = append(out, m)
	}
	return out
}

// quick fixes for programs that people meet again and again
var appFix = []struct{ match, fix string }{
	{"msmpeng.exe", "Move Defender's scan to a time you're not playing: open Task Scheduler, go to Microsoft > Windows > Windows Defender, and change the Scheduled Scan trigger."},
	{"mpdefendercoreservice", "Move Defender's scan to a time you're not playing: open Task Scheduler, go to Microsoft > Windows > Windows Defender, and change the Scheduled Scan trigger."},
	{"tiworker.exe", "This is Windows Update installing. Set active hours in Windows Update so it waits."},
	{"trustedinstaller.exe", "This is Windows Update installing. Set active hours in Windows Update so it waits."},
	{"mousocoreworker.exe", "This is Windows Update checking. Set active hours in Windows Update so it waits."},
	{"wuauserv", "This is Windows Update. Pause it or set active hours before you play."},
	{"searchindexer.exe", "Windows is indexing files. Exclude your games folder in Indexing Options."},
	{"searchprotocolhost.exe", "Windows is indexing files. Exclude your games folder in Indexing Options."},
	{"steam", "In Steam, Settings, Downloads: turn off downloads during gameplay."},
	{"battle.net", "In Battle.net, Settings, Downloads: set a limit or pause updates while playing."},
	{"onedrive.exe", "Pause OneDrive syncing from its tray icon before you play."},
	{"dropbox.exe", "Pause Dropbox syncing from its tray icon before you play."},
	{"compattelrunner.exe", "This is Windows collecting compatibility data. It runs briefly and is harmless."},
	{"chrome.exe", "Close heavy tabs or turn on Memory Saver in Chrome's Performance settings."},
	{"msedge.exe", "Turn on sleeping tabs in Edge's System and performance settings."},
	{"lghub", "Try closing Logitech G HUB. It is a known source of short spikes."},
	{"discord.exe", "Turn off hardware acceleration or the overlay in Discord's settings."},
	{"nvcontainer.exe", "Turn off the NVIDIA overlay and instant replay if you don't use them."},
	{"nvidia overlay.exe", "Turn off the NVIDIA overlay and instant replay if you don't use them."},
	{"dwm.exe", "Windows' own screen drawing. Mixed refresh rates between screens can trigger this."},
}

const (
	PlayFix = "Close it while you play, or check its settings for background work."
	GameFix = "That's the game itself. Lower its settings a step, or limit its frame rate."
)

func (d *Detector) FixFor(id string) string {
	i := d.appInfo(id)
	if i == nil {
		return ""
	}
	s := strings.ToLower(i.Exe + " " + i.Svc)
	for _, f := range appFix {
		if strings.Contains(s, f.match) {
			return f.fix
		}
	}
	if i.Kind == "windows" || i.Kind == "service" {
		return ""
	}
	if i.Tag == "game" {
		return GameFix
	}
	return PlayFix
}

func (d *Detector) appInfo(id string) *model.AppInfo {
	if d.Info == nil {
		return nil
	}
	return d.Info(id)
}

func (d *Detector) nm(id string) string {
	if d.Name != nil {
		if n := d.Name(id); n != "" {
			return n
		}
	}
	return "A program"
}

// drivers people will actually see named here
var driverNames = map[string][2]string{
	"nvlddmkm.sys": {"the NVIDIA graphics driver", "Update or roll back the NVIDIA driver. A clean install often clears this."},
	"amdkmdag.sys": {"the AMD graphics driver", "Update or roll back the AMD graphics driver."},
	"dxgkrnl.sys":  {"the Windows graphics system", "Usually follows the graphics driver. Update that first."},
	"dxgmms2.sys":  {"the Windows graphics scheduler", "Try turning Hardware-accelerated GPU scheduling off, then on, in Graphics settings."},
	"ndis.sys":     {"the network system", "Update the network or Wi-Fi driver."},
	"tcpip.sys":    {"the network system", "Update the network or Wi-Fi driver."},
	"rt640x64.sys": {"the Realtek network driver", "Update the Realtek LAN driver from your motherboard maker."},
	"rtwlane.sys":  {"the Realtek Wi-Fi driver", "Update the Wi-Fi driver, or use a cable."},
	"rtkvhd64.sys": {"the Realtek audio driver", "Update the Realtek audio driver."},
	"hdaudbus.sys": {"the audio system", "Update the audio driver. Turn off unused audio devices, including the monitor's."},
	"portcls.sys":  {"the audio system", "Update the audio driver."},
	"usbport.sys":  {"the USB system", "Unplug USB devices one by one to find the noisy one."},
	"usbxhci.sys":  {"the USB system", "Unplug USB devices one by one to find the noisy one."},
	"storport.sys": {"the storage system", "Check the drive's health and firmware."},
	"stornvme.sys": {"the SSD driver", "Check the SSD's health and firmware."},
	"wdf01000.sys": {"a device driver", "A plugged-in device is behind this. Unplug extras to find it."},
	"acpi.sys":     {"the motherboard's power control", "Update the BIOS and chipset driver."},
	"ntoskrnl.exe": {"Windows itself", "Usually a side effect of another driver. Look for a second cause."},
	"hal.dll":      {"Windows itself", "Usually a side effect of another driver. Look for a second cause."},
	"bthport.sys":  {"the Bluetooth driver", "Update the Bluetooth driver, or try with Bluetooth off."},
}

func DriverName(sys string) (string, string) {
	l := strings.ToLower(sys)
	if n, ok := driverNames[l]; ok {
		return n[0], n[1]
	}
	if strings.HasPrefix(l, "netwtw") {
		return "the Intel Wi-Fi driver", "Update the Intel Wi-Fi driver, or use a cable."
	}
	if strings.HasPrefix(l, "e1") || strings.HasPrefix(l, "e2f") {
		return "the Intel network driver", "Update the Intel network driver."
	}
	if sys == "" {
		return "a driver", "Update chipset, network and graphics drivers."
	}
	return "the driver " + sys, "Search for " + sys + " to see which device it belongs to, then update it."
}

type evCause struct {
	prov      string
	ids       []int
	kind      string
	lane      string
	text, fix string
	score     float64
}

var evCauses = []evCause{
	{"display", []int{4101}, "gpudrv", "gpu", "The graphics driver crashed and Windows restarted it", "Update or roll back the graphics driver. Undo any overclock first.", .97},
	{"nvlddmkm", []int{13, 14, 153}, "gpudrv", "gpu", "The NVIDIA driver reported a graphics card fault", "Update or roll back the NVIDIA driver. Undo any overclock first.", .96},
	{"storahci", []int{129}, "drive", "disk", "A drive stopped answering and Windows reset it", "Back up that drive now, then check its cable, health and firmware.", .97},
	{"stornvme", []int{129, 11}, "drive", "disk", "The SSD stopped answering and Windows reset it", "Back up that drive now, then check its health and firmware.", .97},
	{"disk", []int{7, 11, 51, 153}, "drive", "disk", "A drive had to retry a read or write", "Back up that drive now, then check its health.", .95},
	{"microsoft-windows-whea-logger", []int{1, 17, 18, 19, 20, 46, 47}, "hw", "intr", "The hardware itself reported an error", "Undo overclocks and memory profiles (EXPO/XMP) and test again.", .93},
	{"microsoft-windows-kernel-processor-power", []int{37}, "clock", "cpu", "The motherboard held the processor back", "Check the power plan, cooling and BIOS power limits.", .72},
}

func (d *Detector) Causes(in *model.Incident, w []model.Tick) []model.Cause {
	m := store.MergeTicks(w)
	pk := d.peaks(w)
	vic := in.App
	cores := float64(len(w[0].Cores))
	if cores == 0 {
		cores = 12
	}
	var cs []model.Cause
	add := func(c model.Cause) {
		c.Score = model.Clamp(c.Score, 0, .98)
		cs = append(cs, c)
	}
	started := func(p *peak) []string {
		if p.start {
			return []string{"It had only just started"}
		}
		return nil
	}

	// What Windows itself wrote down in those seconds.
	if d.Events != nil {
		for _, e := range d.Events(in.T0-8000, in.T1+8000) {
			for _, c := range evCauses {
				if c.prov == strings.ToLower(e.Prov) {
					for _, id := range c.ids {
						if id == e.ID {
							add(model.Cause{Kind: c.kind, Lane: c.lane, Text: c.text, Fix: c.fix, Score: c.score,
								Ev: []string{fmt.Sprintf("Windows logged %s %d at that moment", e.Prov, e.ID)}})
						}
					}
				}
			}
		}
	}

	// Drivers
	if m.DpcMs >= 1 || m.Dpc >= 8 {
		who, fix := DriverName(m.DpcDrv)
		s := .35
		switch {
		case m.DpcMs >= 8:
			s = .93
		case m.DpcMs >= 4:
			s = .82
		case m.DpcMs >= 2:
			s = .6
		}
		if m.Dpc >= 8 {
			s = math.Max(s, .76)
		}
		ev := []string{fmt.Sprintf("Held a processor core for %s in one go", model.FmtMs(float64(m.DpcMs)))}
		if m.Dpc >= 3 {
			ev = append(ev, fmt.Sprintf("Drivers took %.0f%% of all processor time", m.Dpc))
		}
		add(model.Cause{Kind: "driver:" + strings.ToLower(m.DpcDrv), Lane: "intr", Text: model.UpFirst(who) + " blocked everything else", Fix: fix, Score: s, Ev: ev})
	}

	// Processor
	if in.Kind == "cpu" {
		for i, p := range sorted(pk, func(p *peak) float64 { return float64(p.C) }) {
			if i > 2 || p.C < 10 {
				break
			}
			add(model.Cause{Kind: "cpu", App: p.K, Lane: "cpu", Text: fmt.Sprintf("%s used %.0f%% of the processor", d.nm(p.K), p.C),
				Fix: d.FixFor(p.K), Score: .35 + float64(p.C)/100*.65, Ev: append([]string{fmt.Sprintf("Normally around %.0f%%", p.base.cpu)}, started(p)...)})
		}
	} else {
		for i, p := range sorted(pk, func(p *peak) float64 { return float64(p.P) - p.base.cpu }) {
			jump := float64(p.P) - p.base.cpu
			if i > 3 || jump < bigJump {
				break
			}
			if p.K == vic {
				continue
			}
			s := .3 + .4*model.Clamp((float64(m.CPUp)-65)/30, 0, 1) + .25*model.Clamp(jump/45, 0, 1)
			if p.start {
				s += .06
			}
			if m.CPUp < fullAt { // there was processor to spare, so nobody waited for this one
				s = min(s, .33)
			}
			add(model.Cause{Kind: "cpu", App: p.K, Lane: "cpu", Text: fmt.Sprintf("%s jumped to %.0f%% of the processor", d.nm(p.K), p.P),
				Fix: d.FixFor(p.K), Score: s,
				Ev: append([]string{fmt.Sprintf("Normally around %.0f%%", p.base.cpu), fmt.Sprintf("Processor peaked at %.0f%% overall", m.CPUp)}, started(p)...)})
		}
		if v := pk[vic]; v != nil && m.Core >= 97 && float64(v.C) >= 80/cores && m.GPU < 85 && in.Kind == "stutter" {
			add(model.Cause{Kind: "corebound", App: vic, Lane: "cpu", Text: d.nm(vic) + " maxed out one processor core", Score: .46,
				Fix: "The game is limited by its main thread. Lower view distance, crowd and shadow settings, or addons.",
				Ev:  []string{"One core at 100% while the graphics card sat at " + fmt.Sprintf("%.0f%%", m.GPU)}})
		}
	}
	if d.clk > 0 && m.Clk > 0 {
		lo := m.Clk
		for _, t := range w {
			if t.Clk > 0 && t.CPU > 20 {
				lo = min(lo, t.Clk)
			}
		}
		if float64(lo) < d.clk*.62 && m.CPU > 25 {
			add(model.Cause{Kind: "clock", Lane: "cpu", Text: fmt.Sprintf("The processor slowed itself to %.0f%% speed", lo), Score: .66,
				Fix: "Check temperatures and the Windows power plan.", Ev: []string{fmt.Sprintf("Normally runs at %.0f%% of its rated speed", d.clk)}})
		}
	}

	// Disk
	if m.DLat >= 40 {
		s := .46 + .34*model.Clamp(float64(m.DLat)/300, 0, 1) + .14*model.Clamp(float64(m.DAct)/100, 0, 1)
		by, sys := sorted(pk, func(p *peak) float64 { return p.bytes }), 0.0
		by = slices.DeleteFunc(by, func(p *peak) bool {
			if d.kernel(p.K) {
				sys = p.bytes
				return true
			}
			return false
		})
		if len(by) > 0 && by[0].bytes >= 2e6 && by[0].bytes >= sys/4 {
			p := by[0]
			ev := append([]string{fmt.Sprintf("One disk request took %s, normally a few ms at most", model.FmtMs(float64(m.DLat))),
				fmt.Sprintf("Moved %s in those seconds", model.FmtBytes(p.bytes))}, started(p)...)
			if p.K == vic {
				add(model.Cause{Kind: "loading", App: p.K, Lane: "disk", Text: d.nm(p.K) + " was loading from disk", Score: s * .8, Ev: ev,
					Fix: "Normal when entering a new area. If it happens constantly, check the drive's health."})
			} else {
				if p.start {
					s += .05
				}
				add(model.Cause{Kind: "disk", App: p.K, Lane: "disk", Text: d.nm(p.K) + " kept the disk busy", Score: s, Ev: ev, Fix: d.FixFor(p.K)})
			}
		} else if sys >= 2e6 {
			add(slowDrive(&m, s))
		}
		if len(pk) > 0 && m.DLat >= 400 && m.DR+m.DW < 5e6 {
			add(model.Cause{Kind: "drive", Lane: "disk", Text: "The drive itself was slow to answer", Score: .8,
				Ev:  []string{fmt.Sprintf("One request took %s with almost nothing else going on", model.FmtMs(float64(m.DLat)))},
				Fix: "Check the drive's health and firmware. A drive that sleeps can also do this."})
		}
	}

	if v := pk[vic]; v != nil && in.Kind == "stutter" && v.bytes >= 150e6 && m.DLat < 40 {
		add(model.Cause{Kind: "loading", App: vic, Lane: "disk", Text: d.nm(vic) + " was loading", Score: .6,
			Ev:  []string{fmt.Sprintf("It read %s from disk in those seconds", model.FmtBytes(v.bytes))},
			Fix: "Normal when entering a new area. Nothing on the PC got in its way."})
	}

	// Memory
	full := m.MTot > 0 && m.Mem/m.MTot >= .9
	if in.Kind == "mem" || m.HF >= 1500 || full {
		by := func(p *peak) float64 { return float64(p.M) }
		if m.HF >= 1500 && !full {
			by = func(p *peak) float64 { return float64(p.HF) }
		}
		for i, p := range sorted(pk, by) {
			if i > 0 {
				break
			}
			ev := []string{fmt.Sprintf("Memory %.0f%% full", m.Mem/max(m.MTot, 1)*100)}
			if m.HF >= 500 {
				ev = append(ev, fmt.Sprintf("%.0f pages a second had to come back from disk", m.HF))
			}
			if full || in.Kind == "mem" {
				add(model.Cause{Kind: "mem", App: p.K, Lane: "mem", Text: fmt.Sprintf("Memory ran out, %s held %s", d.nm(p.K), model.FmtMB(p.M)),
					Score: .7 + .2*model.Clamp(float64(m.HF)/4000, 0, 1), Ev: ev, Fix: "Close programs you're not using. If one keeps growing, it is leaking memory: restart it."})
			} else {
				add(model.Cause{Kind: "fault", App: p.K, Lane: "mem", Text: d.nm(p.K) + " was pulling itself back from disk", Score: .3 + .2*model.Clamp(float64(m.HF)/8000, 0, 1), Ev: ev})
			}
		}
	}

	// Graphics card
	t, hot := d.tooHot(in)
	what := "graphics card"
	if !hot && in.Kind == "heat" && m.CpuT >= 95 {
		t, what, hot = m.CpuT, "processor", true
	}
	if hot {
		add(model.Cause{Kind: "heat", Lane: "gpu", Text: fmt.Sprintf("The %s got too hot and slowed down", what), Score: .85,
			Ev: []string{fmt.Sprintf("%.0f °C", t)}, Fix: HeatFix})
	}
	if m.VTot > 0 && m.VMem/m.VTot >= .95 {
		c := model.Cause{Kind: "vram", Lane: "gpu", Text: "Graphics memory was full", Score: .74,
			Ev: []string{fmt.Sprintf("%.1f of %.1f GB used", m.VMem/1024, m.VTot/1024)}, Fix: "Lower texture quality one step."}
		for i, p := range sorted(pk, func(p *peak) float64 { return float64(p.V) }) {
			if i > 2 {
				break
			}
			if p.K != vic && p.V > 700 {
				c.Ev = append(c.Ev, fmt.Sprintf("%s was holding %.1f GB of it", d.nm(p.K), p.V/1024))
				c.Fix = "Close " + d.nm(p.K) + " or lower texture quality one step."
				break
			}
		}
		add(c)
	}
	for i, p := range sorted(pk, func(p *peak) float64 { return float64(p.G) - p.base.gpu }) {
		if i > 1 {
			break
		}
		if p.K != vic && !d.kernel(p.K) && float64(p.G)-p.base.gpu >= 20 && m.GPU >= 90 {
			add(model.Cause{Kind: "gpu", App: p.K, Lane: "gpu", Text: fmt.Sprintf("%s took %.0f%% of the graphics card", d.nm(p.K), p.G), Score: .55 + .25*model.Clamp(float64(p.G)/50, 0, 1),
				Ev: []string{fmt.Sprintf("Normally around %.0f%%", p.base.gpu)}, Fix: d.FixFor(p.K)})
		}
	}

	return d.dedupe(cs)
}

// dedupe joins causes that point at the same program and sorts by strength.
func (d *Detector) dedupe(cs []model.Cause) []model.Cause {
	sort.SliceStable(cs, func(i, j int) bool { return cs[i].Score > cs[j].Score })
	var out []model.Cause
	at := map[string]int{}
	for _, c := range cs {
		k := c.App
		if k == "" {
			k = c.Kind
		}
		if i, ok := at[k]; ok {
			if out[i].Kind != c.Kind {
				out[i].Score = model.Clamp(out[i].Score+.06, 0, .98)
				out[i].Ev = append(out[i].Ev, c.Text)
			}
			continue
		}
		at[k] = len(out)
		out = append(out, c)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Score > out[j].Score })
	if len(out) > 4 {
		out = out[:4]
	}
	return out
}

func (d *Detector) describe(in *model.Incident, w []model.Tick) {
	vic := ""
	if in.App != "" {
		vic = d.nm(in.App)
	}
	m := store.MergeTicks(w)
	if len(in.Causes) == 0 || in.Causes[0].Score < .34 {
		c := model.Cause{Kind: "none", Lane: "", Score: .2}
		switch in.Kind {
		case "stutter":
			c.App, c.Lane = in.App, "frames"
			c.Text = "Nothing else was in the way, so it came from inside " + vic
			c.Ev = []string{fmt.Sprintf("Processor %.0f%%, graphics card %.0f%%, disk quiet, no driver delays", m.CPU, m.GPU)}
			c.Fix = "Usually the game building shaders or loading. If it repeats in the same spot, it is the game or an addon."
		case "freeze":
			c.Lane = "intr"
			c.Text = "Nothing on record was busy, which points at hardware or firmware"
			c.Ev = []string{"No program, disk or driver stood out"}
			c.Fix = "Update the BIOS and chipset driver. Undo overclocks and EXPO/XMP and see if it stops."
		case "hang":
			c.App = in.App
			c.Text = vic + " got stuck on its own"
			c.Ev = []string{fmt.Sprintf("Processor %.0f%%, disk %.0f%% busy", m.CPU, m.DAct)}
			c.Fix = "Often waiting for a network share, printer or online account."
		default:
			c.Text = "No single program stood out"
		}
		in.Causes = append([]model.Cause{c}, in.Causes...)
	}
	top := in.Causes[0]
	switch {
	case top.Score >= .78:
		in.Conf = "strong"
	case top.Score >= .55:
		in.Conf = "likely"
	default:
		in.Conf = "guess"
	}
	in.Sig = in.Kind + "|" + in.App + "|" + top.Kind + "|" + top.App

	switch in.Kind {
	case "stutter":
		in.Title = vic + " stuttered"
		in.Sev = 1
		if in.Worst >= 250 || in.Count >= 8 {
			in.Sev = 2
		}
		if in.Worst >= 1000 {
			in.Sev = 3
		}
	case "freeze":
		in.Title, in.Sev = "The whole PC froze", 2
		if in.Worst >= 1000 {
			in.Sev = 3
		}
	case "hang":
		in.Title, in.Sev = vic+" stopped responding", 2
	case "heat":
		in.Title, in.Sev = "Running too hot", 2
	case "vram":
		in.Title, in.Sev = "Graphics memory full", 1
	case "mem":
		in.Title, in.Sev = "Memory nearly full", 2
	case "cpu":
		in.Title, in.Sev = "Processor maxed out", 1
	case "disk":
		in.Title, in.Sev = "Disk maxed out", 1
	}
	d.what(in)
}

func (d *Detector) what(in *model.Incident) {
	dur := model.FmtMs(math.Round(float64(in.T1-in.T0+1)/1000) * 1000)
	switch in.Kind {
	case "stutter":
		if in.Count <= 1 {
			in.What = fmt.Sprintf("One hitch of %s", model.FmtMs(float64(in.Worst)))
		} else {
			in.What = fmt.Sprintf("%d hitches, worst %s", in.Count, model.FmtMs(float64(in.Worst)))
		}
	case "freeze":
		in.What = "Nothing ran for " + model.FmtMs(float64(in.Worst))
	case "hang":
		in.What = "For " + dur
	case "heat":
		in.What = fmt.Sprintf("%.0f °C for %s", in.Worst, dur)
	case "disk":
		in.What = fmt.Sprintf("Requests waited up to %s", model.FmtMs(float64(in.Worst)))
	default:
		in.What = fmt.Sprintf("%.0f%% for %s", in.Worst, dur)
	}
}
