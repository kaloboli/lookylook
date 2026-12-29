//go:build windows

package record

import (
	"fmt"
	"log"
	"net/netip"
	"os"
	"path/filepath"
	"runtime/debug"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"lookylook/internal/decode"
	"lookylook/internal/flags"
	"lookylook/internal/hub"
	"lookylook/internal/model"
	"lookylook/internal/power"
	"lookylook/internal/win"
)

type Recorder struct {
	hub   *hub.Hub
	agg   *Agg
	procs *procTable
	hosts *hostBook
	stop  chan struct{}

	qpc0  atomic.Int64
	wall0 atomic.Int64 // microseconds

	kernel, user *traceSession
	diskOn       atomic.Bool
	drivers      atomic.Bool
	ping         atomic.Bool
	pingTo       atomic.Value
	net          atomic.Pointer[netInfo]
	fg           atomic.Uint32
	drives       atomic.Pointer[[]model.DriveT]

	descMu sync.Mutex
	desc   map[string]string
	facts  map[string][3]string
	signMu sync.Mutex
	signs  map[string]signed

	rttMu sync.RWMutex
	rtt   map[connKey]float32

	wg sync.WaitGroup
}

type signed struct {
	State int    `json:"s"`
	Who   string `json:"w"`
	Mod   int64  `json:"m"`
	Size  int64  `json:"z"`
}

func New(h *hub.Hub) *Recorder {
	r := &Recorder{hub: h, agg: NewAgg(), hosts: &hostBook{m: map[netip.Addr]string{}}, stop: make(chan struct{}), desc: map[string]string{}, signs: map[string]signed{}, rtt: map[connKey]float32{}}
	r.procs = newProcTable(r)
	r.agg.self = uint32(os.Getpid())
	r.syncClock()
	h.Store().LoadJSON("signatures.json", &r.signs)
	r.agg.appOf = r.procs.appOf
	r.agg.hostOf = r.hosts.get
	r.agg.hasDisk = r.diskOn.Load
	r.agg.rttOf = func(k connKey) float32 {
		r.rttMu.RLock()
		defer r.rttMu.RUnlock()
		return r.rtt[k]
	}
	r.Apply(h.Settings())
	return r
}

func (r *Recorder) Apply(s hub.Settings) {
	r.ping.Store(s.Ping)
	r.pingTo.Store(s.PingHost)
	was := r.drivers.Swap(s.Drivers)
	if was != s.Drivers && r.kernel != nil {
		r.kernel.Stop() // the loop starts it again with the new choice
	}
}

func (r *Recorder) syncClock() {
	a := win.Qpc()
	w := time.Now().UnixMicro()
	b := win.Qpc()
	r.qpc0.Store((a + b) / 2)
	r.wall0.Store(w)
}

// clock turns a performance counter value into unix milliseconds.
func (r *Recorder) clock(q int64) float64 {
	return float64(r.wall0.Load())/1000 + float64(q-r.qpc0.Load())/float64(win.Qpf)*1000
}

func (r *Recorder) describe(path string) string {
	if path == "" {
		return ""
	}
	r.descMu.Lock()
	d, ok := r.desc[path]
	r.descMu.Unlock()
	if !ok {
		d = fileDescription(path)
		r.descMu.Lock()
		r.desc[path] = d
		r.descMu.Unlock()
	}
	return d
}

// about reads the company, product and version a file names for itself.
func (r *Recorder) about(path string) (co, prod, ver string) {
	if path == "" {
		return
	}
	r.descMu.Lock()
	f, ok := r.facts[path]
	r.descMu.Unlock()
	if !ok {
		f = [3]string{model.Short(fileFact(path, "CompanyName"), 60), model.Short(fileFact(path, "ProductName"), 60), model.Short(fileFact(path, "ProductVersion", "FileVersion"), 30)}
		r.descMu.Lock()
		if r.facts == nil {
			r.facts = map[string][3]string{}
		}
		r.facts[path] = f
		r.descMu.Unlock()
	}
	return f[0], f[1], f[2]
}

// sign checks a file's publisher once and remembers it until the file changes.
func (r *Recorder) sign(path string) (int, string) {
	st, err := os.Stat(path)
	if err != nil || st.IsDir() {
		return 0, ""
	}
	k := strings.ToLower(path)
	r.signMu.Lock()
	c, ok := r.signs[k]
	r.signMu.Unlock()
	if ok && c.Mod == st.ModTime().Unix() && c.Size == st.Size() && !(c.State == 2 && flags.StoreApp(path)) {
		return c.State, c.Who
	}
	s, who := checkSignature(path)
	if l := strings.ToLower(path); s == 2 && strings.HasPrefix(l, strings.ToLower(win.WindowsDir())+`\`) && flags.LooseFolder(path) == "" {
		s = 0 // Windows' own files are signed through catalogs; a miss there is ours, not theirs
	} else if s == 2 && flags.StoreApp(path) {
		s = 0 // signed as a package, not file by file
	}
	r.signMu.Lock()
	r.signs[k] = signed{s, who, st.ModTime().Unix(), st.Size()}
	r.signMu.Unlock()
	return s, who
}

// guard keeps one broken collector from taking the rest down. If a collector
// ever crashed the whole program, it is skipped once on the next start.
func (r *Recorder) guard(key, name string, fn func() error) {
	mark := filepath.Join(r.hub.Store().Dir, "trying-"+key)
	r.wg.Add(1)
	go func() {
		defer r.wg.Done()
		if _, err := os.Stat(mark); err == nil {
			os.Remove(mark)
			r.hub.Source(key, name, 2, "Turned off this time because it crashed LookyLook last time. Restart LookyLook to try again.")
			return
		}
		for try := 0; ; try++ {
			os.WriteFile(mark, nil, 0o644)
			settled := time.AfterFunc(12*time.Second, func() { os.Remove(mark) })
			err := func() (err error) {
				defer func() {
					if p := recover(); p != nil {
						log.Printf("%s: %v\n%s", key, p, debug.Stack())
						err = fmt.Errorf("internal error: %v", p)
					}
				}()
				debug.SetPanicOnFault(true)
				return fn()
			}()
			settled.Stop()
			os.Remove(mark)
			select {
			case <-r.stop:
				return
			default:
			}
			if err == nil {
				return
			}
			r.hub.Source(key, name, 2, model.UpFirst(err.Error()))
			wait := time.Duration(min(5+try*10, 120)) * time.Second
			if strings.Contains(err.Error(), "administrator") || strings.Contains(err.Error(), "NVIDIA") {
				return
			}
			select {
			case <-r.stop:
				return
			case <-time.After(wait):
			}
		}
	}()
}

func (r *Recorder) every(d time.Duration, fn func() error) error {
	t := time.NewTicker(d)
	defer t.Stop()
	for {
		if err := fn(); err != nil {
			return err
		}
		select {
		case <-r.stop:
			return nil
		case <-t.C:
		}
	}
}

func (r *Recorder) Start() {
	h := r.hub
	pc := pcInfo()
	h.RecordedBy(pc, r.agg.Frames)
	r.agg.cpuBand[0], r.agg.cpuBand[1] = power.Range(pc.CPU)
	admin := pc.Admin
	if admin {
		win.EnablePrivilege("SeDebugPrivilege")
		win.EnablePrivilege("SeSystemProfilePrivilege")
		win.EnablePrivilege("SeSecurityPrivilege")
	}
	p, _, _ := win.ProcCurProcess.Call()
	win.ProcSetPrioClass.Call(p, 0x8000)

	r.procs.Services()

	r.guard("proc", "Programs", func() error {
		h.Source("proc", "Programs", 1, "Four samples a second")
		var stat time.Time
		return r.every(250*time.Millisecond, func() error {
			if time.Since(stat) > 20*time.Second {
				r.syncClock()
				stat = time.Now()
			}
			return r.procs.Sample(time.Now().UnixMilli())
		})
	})

	r.guard("svc", "Windows services", func() error {
		h.Source("svc", "Windows services", 1, "")
		return r.every(20*time.Second, r.procs.Services)
	})

	r.guard("sys", "Memory, disk, network totals and power", r.systemLoop)
	r.guard("gpu", "Graphics card per program", r.gpuLoop)
	r.guard("drives", "Drive temperatures", r.driveLoop)

	r.guard("stall", "Whole-PC freezes", func() error {
		h.Source("stall", "Whole-PC freezes", 1, "Checks 100 times a second")
		return watchStalls(r.agg.Stall, r.stop, r.clock)
	})

	if admin {
		r.guard("kernel", "Disk, network and driver detail", r.kernelLoop)
		r.guard("frames", "Game frames and website names", r.userLoop)
	} else {
		r.hub.Source("kernel", "Disk, network and driver detail", 2, "Needs administrator rights")
		r.hub.Source("frames", "Game frames and website names", 2, "Needs administrator rights")
	}
	r.guard("ping", "Ping", r.pingLoop)
	r.guard("conn", "Open connections", r.connLoop)
	r.guard("sign", "Publisher check", r.signLoop)
	r.guard("auto", "Startup programs", r.autoLoop)

	first := make(chan struct{})
	r.guard("events", "Windows logs", func() error { return r.eventLoop(first) })

	// Did the PC go down hard last time?
	last := h.Store().Last()
	go func() {
		select {
		case <-first:
			safely(func() { h.CheckRestart(last, pc.Boot) })
		case <-r.stop:
		case <-time.After(3 * time.Minute):
		}
	}()

	r.wg.Add(1)
	go func() {
		defer r.wg.Done()
		next := time.Now().Unix()
		t := time.NewTicker(100 * time.Millisecond)
		defer t.Stop()
		for {
			select {
			case <-r.stop:
				return
			case <-t.C:
			}
			now := time.Now().UnixMilli()
			if now/1000-next > 120 || next > now/1000+2 { // slept, or the clock was changed
				next = now/1000 - 2
			}
			for (next+1)*1000+850 <= now {
				if k := r.agg.Finish(next); k != nil {
					h.Push(k)
				}
				next++
			}
		}
	}()

	go func() {
		now := time.Now().UnixMilli()
		h.History().LookBack(h.Store(), now)
		h.Minutes().LookBack(h.Store(), now/60000*60000)
		h.Minutes().Router(h.Store(), now/60000*60000)
		h.History().Heal(now)
		h.Store().CompressLeftovers(time.Now().UnixMilli())
		h.Rejudge(time.Now().UnixMilli())
		r.every(time.Hour, func() error {
			set := h.Settings()
			keep, most := set.Keep, set.Cap
			h.Store().Prune(keep, time.Now().UnixMilli())
			h.History().Tidy(time.Now().UnixMilli())
			h.Minutes().Tidy(time.Now().UnixMilli())
			h.Sweep()
			h.Store().Shrink(int64(most)<<20, time.Now().UnixMilli())
			r.signMu.Lock()
			c := make(map[string]signed, len(r.signs))
			for k, v := range r.signs {
				c[k] = v
			}
			r.signMu.Unlock()
			h.Store().SaveJSON("signatures.json", c)
			return nil
		})
	}()
}

func (r *Recorder) Stop() {
	close(r.stop)
	if r.kernel != nil {
		r.kernel.Stop()
	}
	if r.user != nil {
		r.user.Stop()
	}
	done := make(chan struct{})
	go func() { r.wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(4 * time.Second):
	}
}

func (r *Recorder) systemLoop() error {
	c, err := newCounters()
	var notes []string
	if err == nil {
		if e := c.add(cDisk); e != nil {
			notes = append(notes, "disk load missing")
		}
		if e := c.add(cPerf); e != nil {
			notes = append(notes, "processor speed missing")
		}
		c.add(cEnergy)
		c.collect()
	} else {
		notes = append(notes, "counters unavailable")
	}
	var ad adapters
	tempFrom, wattsFrom := "", ""
	n := 0
	note := func() {
		s := append([]string(nil), notes...)
		switch wattsFrom {
		case "":
			s = append(s, "processor power is estimated from load")
		default:
			s = append(s, "processor power from "+wattsFrom)
		}
		if tempFrom != "" {
			s = append(s, "processor temperature from "+tempFrom)
		} else {
			s = append(s, "no processor temperature, because Windows doesn't give it out")
		}
		if wattsFrom == "" || tempFrom == "" {
			s = append(s, "to measure what's missing, leave Core Temp running, or AIDA64 with Shared Memory turned on under File, Preferences, External Applications")
		}
		r.hub.Source("sys", "Memory, disk, network totals and power", 1, model.UpFirst(strings.Join(s, "; ")))
	}
	note()
	return r.every(time.Second, func() error {
		s := &sysSnap{}
		readMemory(s)
		if err := ad.read(s); err != nil {
			return err
		}
		s.fg, s.hung = foreground()
		r.fg.Store(s.fg)
		if c != nil && c.collect() {
			c.each(cDisk, func(in string, v float64) {
				if in == "_Total" {
					return
				}
				if a := model.Clampf(float32(100-v), 0, 100); a > s.dact {
					s.dact, s.dnam = a, in
				}
			})
			c.each(cPerf, func(_ string, v float64) { s.clk = float32(v) })
			s.cpuW = c.packageWatts()
		}
		from := ""
		if s.cpuW > 0 {
			from = "Windows"
		}
		if n%2 == 0 || tempFrom != "" || wattsFrom == "AIDA64" || wattsFrom == "Core Temp" {
			t, w, _ := readAida()
			who := "AIDA64"
			if t == 0 {
				t, w = readCoreTemp()
				who = "Core Temp"
			}
			s.cpuT = t
			if s.cpuW == 0 && w > 0 {
				s.cpuW, from = w, who
			}
			if t == 0 {
				who = ""
			}
			if who != tempFrom {
				tempFrom = who
				note()
			}
		}
		if d := r.drives.Load(); d != nil {
			s.drives = *d
		}
		if from != wattsFrom && n > 3 {
			wattsFrom = from
			note()
		}
		n++
		r.agg.Sys(time.Now().UnixMilli(), s)
		return nil
	})
}

func (r *Recorder) gpuLoop() error {
	c, err := newCounters()
	if err != nil {
		return err
	}
	if err := c.add(cGpuEng); err != nil {
		return err
	}
	c.add(cGpuMem)
	c.add(cGpuTot)
	c.collect()
	nv, name, nerr := win.OpenNvml()
	note := "Temperature, power and speed from the NVIDIA driver"
	if nerr != nil {
		note = "No temperature or power: " + nerr.Error()
	} else {
		r.hub.NameGPU(name)
	}
	r.hub.Source("gpu", "Graphics card per program", 1, note)
	return r.every(time.Second, func() error {
		if !c.collect() {
			return nil
		}
		g := c.gpu()
		if nv != nil {
			readNvml(nv, g)
		}
		r.agg.Gpu(time.Now().UnixMilli(), g)
		return nil
	})
}

func (r *Recorder) kernelLoop() error {
	flags := uint32(flagProcess | flagDiskIO | flagTcpip)
	mods, derr := r.procs.drivers()
	drv := r.drivers.Load()
	if drv {
		flags |= flagDpc | flagIntr
	}
	s, err := startSession("LookyLook kernel", win.NewGuid(0xb1acb0c5, 0x4b1d, 0x4d0e, [8]byte{0x9a, 0x11, 1, 2, 3, 4, 5, 6}), modeRealTime|modeSystem, flags)
	if err != nil && drv {
		flags &^= flagDpc | flagIntr
		s, err = startSession("LookyLook kernel", win.NewGuid(0xb1acb0c5, 0x4b1d, 0x4d0e, [8]byte{0x9a, 0x11, 1, 2, 3, 4, 5, 6}), modeRealTime|modeSystem, flags)
		drv = false
	}
	if err != nil {
		return err
	}
	r.kernel = s
	defer s.Stop()
	sort.Slice(mods, func(i, j int) bool { return mods[i].base < mods[j].base })
	known := map[uint64]string{}
	driverOf := func(a uint64) string {
		if n, ok := known[a]; ok {
			return n
		}
		i := sort.Search(len(mods), func(i int) bool { return mods[i].base > a }) - 1
		n := ""
		if i >= 0 && a < mods[i].end {
			n = mods[i].name
		} else if i < 0 || a >= mods[i].end { // loaded since we started
			if m, err := r.procs.drivers(); err == nil && len(known) < 5000 {
				sort.Slice(m, func(i, j int) bool { return m[i].base < m[j].base })
				mods = m
				if i := sort.Search(len(mods), func(i int) bool { return mods[i].base > a }) - 1; i >= 0 && a < mods[i].end {
					n = mods[i].name
				}
			}
		}
		known[a] = n
		return n
	}
	note := "Live from the Windows kernel"
	if !drv {
		note += ", driver delays off"
	} else if derr != nil {
		note += ". Driver names missing: " + derr.Error()
	}
	r.hub.Source("kernel", "Disk, network and driver detail", 1, note)
	r.diskOn.Store(true)
	defer r.diskOn.Store(false)
	done := make(chan struct{})
	defer close(done)
	go s.flushEvery(400*time.Millisecond, done)

	per := 1000 / float64(win.Qpf)
	err = s.read(func(e *event) {
		switch *e.prov {
		case gPerf:
			if e.op != 50 && (e.op < 67 || e.op > 69) { // 66 runs like a normal thread and blocks nothing
				return
			}
			st, fn, ok := decode.Dpc(e.data)
			if !ok {
				return
			}
			if d := float64(e.ts-st) * per; d >= .05 && d < 60_000 {
				r.agg.Dpc(int64(r.clock(e.ts)), float32(d), func() string { return driverOf(fn) })
			}
		case gDisk:
			if e.op != 10 && e.op != 11 {
				return
			}
			d, ok := decode.Disk(e.data)
			if !ok {
				return
			}
			pid := r.procs.pidOfThread(d.Tid)
			if pid == 0 {
				pid = 4
			}
			lat := float64(d.Resp) * per
			if lat < 0 || lat > 120_000 {
				lat = 0
			}
			r.agg.Disk(int64(r.clock(e.ts)), pid, float64(d.Size), e.op == 11, float32(lat), d.Disk)
		case gTcp, gUdp:
			n, ok := decode.Net(e.op, e.data)
			if !ok || n.Pid == 0xFFFFFFFF {
				return
			}
			// Some Windows versions swap the two ends on receive. Our own address settles it.
			if ni := r.net.Load(); ni != nil && ni.local[n.Remote] && !ni.local[n.Local] {
				n.Remote, n.Local, n.Rport, n.Lport = n.Local, n.Remote, n.Lport, n.Rport
			}
			if n.Remote.IsLoopback() || n.Local.IsLoopback() {
				return
			}
			in, out := float64(n.Size), 0.0
			if n.Out {
				in, out = 0, float64(n.Size)
			}
			r.agg.Net(int64(r.clock(e.ts)), connKey{n.Pid, n.Remote, n.Rport, *e.prov == gUdp}, in, out)
			r.online(n.Pid, n.Remote, n.Rport)
		case gProcess:
			if e.op != 1 {
				return
			}
			if p, ok := decode.Proc(e.ver, e.data); ok {
				go r.started(int64(r.clock(e.ts)), p)
			}
		}
	})
	select {
	case <-r.stop:
		return nil
	default:
	}
	if err == nil {
		err = fmt.Errorf("restarting")
	}
	return err
}

var onlineSeen sync.Map

func (r *Recorder) online(pid uint32, to netip.Addr, port uint16) {
	if !to.IsGlobalUnicast() || to.IsPrivate() {
		return
	}
	id := r.procs.appOf(pid)
	if id == "" {
		return
	}
	if _, ok := onlineSeen.LoadOrStore(id, true); ok {
		return
	}
	go safely(func() {
		time.Sleep(3 * time.Second) // let the publisher check and the name lookup land first
		a := r.hub.App(id)
		if a == nil {
			return
		}
		if a.Signed == 0 && a.Path != "" {
			a.Signed, a.Signer = r.sign(a.Path)
		}
		if a.Net == 0 {
			a.Net = time.Now().UnixMilli()
			r.hub.PutApp(*a)
			host := r.hosts.get(to)
			if host == "" {
				host = to.String()
			}
			r.hub.Flags().Online(a.Net, a, fmt.Sprintf("%s, port %d", host, port))
		}
	})
}

// started looks at each new program with its full command line.
func (r *Recorder) started(ms int64, e decode.ProcEvent) {
	if e.Ppid == uint32(os.Getpid()) {
		return // LookyLook asking Windows Update for drivers
	}
	safely(func() {
		s := flags.ProcStart{T: ms, PID: e.Pid, PPID: e.Ppid, Exe: e.Exe, Cmd: e.Cmd}
		s.Path = imagePath(e.Pid)
		if s.Path != "" {
			s.Exe = filepath.Base(s.Path)
		}
		if p, ok := r.procs.get(e.Ppid); ok {
			s.ParentExe = p.exe
		}
		if s.Path == "" { // already gone; the command line usually still says where it was
			if c := splitCommand(e.Cmd); strings.Contains(c, `\`) && win.FileExists(c) {
				s.Path = c
			}
		}
		if s.Path != "" {
			s.Signed, s.Signer = r.sign(s.Path)
			s.App = model.HashID(s.Path)
		}
		r.hub.Flags().Started(s)
	})
}

func (r *Recorder) userLoop() error {
	s, err := startSession("LookyLook frames", win.NewGuid(0xb1acb0c5, 0x4b1d, 0x4d0e, [8]byte{0x9a, 0x12, 1, 2, 3, 4, 5, 6}), modeRealTime, 0)
	if err != nil {
		return err
	}
	r.user = s
	defer s.Stop()
	var bad []string
	for _, p := range []struct {
		n  string
		g  win.Guid
		kw uint64
		id []uint16
	}{{"DirectX", gDxgi, 2, []uint16{42, 55}}, {"DirectX 9", gD3d9, 2, []uint16{1}}, {"other games", gDxgk, 0x8000000, []uint16{0xb8}}, {"website names", gDns, 0, []uint16{3008}}} {
		if e := s.enable(p.g, p.kw, p.id...); e != nil {
			bad = append(bad, p.n+" missing")
			log.Printf("enable %s: %v", p.n, e)
		}
	}
	note := "Every frame, timed as it is handed to the screen"
	if len(bad) > 0 {
		note += ". " + strings.Join(bad, ", ")
	}
	r.hub.Source("frames", "Game frames and website names", 1, note)
	done := make(chan struct{})
	defer close(done)
	go s.flushEvery(400*time.Millisecond, done)

	direct := map[uint32]int64{} // programs already seen through DirectX, so the fallback doesn't count twice
	err = s.read(func(e *event) {
		switch *e.prov {
		case gDxgi, gD3d9:
			if (*e.prov == gDxgi && e.id != 42 && e.id != 55) || (*e.prov == gD3d9 && e.id != 1) || len(e.data) < 12 {
				return
			}
			if *e.prov == gDxgi && decode.Le.Uint32(e.data[8:])&1 != 0 { // a test, nothing is shown
				return
			}
			direct[e.pid] = e.ts
			r.agg.Present(r.clock(e.ts), frameKey{e.pid, decode.Le.Uint64(e.data)})
		case gDxgk:
			if e.id != 0xb8 || e.pid <= 4 {
				return
			}
			if t, ok := direct[e.pid]; ok && e.ts-t < 10*win.Qpf {
				return
			}
			r.agg.Present(r.clock(e.ts), frameKey{e.pid, 0})
		case gDns:
			if e.id == 3008 {
				if n, ips := decode.DNS(e.data); n != "" && len(ips) > 0 {
					r.hosts.put(n, ips)
				}
			}
		}
	})
	select {
	case <-r.stop:
		return nil
	default:
	}
	if err == nil {
		err = fmt.Errorf("restarting")
	}
	return err
}

func (r *Recorder) pingLoop() error {
	h1, _, e := win.ProcIcmpOpen.Call()
	h2, _, _ := win.ProcIcmpOpen.Call()
	if h1 == ^uintptr(0) || h2 == ^uintptr(0) {
		return fmt.Errorf("ping unavailable: %v", e)
	}
	refresh := func() {
		if n, err := readNetInfo(); err == nil {
			r.net.Store(n)
			if len(n.dns) > 0 {
				r.hub.Flags().NetConfig(time.Now().UnixMilli(), "dns", strings.Join(n.dns, ", "))
			}
		}
	}
	refresh()
	h3, _, _ := win.ProcIcmpOpen.Call()
	h4, _, _ := win.ProcIcmpOpen.Call()
	h5, _, _ := win.ProcIcmpOpen.Call()
	n := 0
	state := ""
	var began int64
	var lostAt time.Time  // when a ping to the internet last got lost
	var boxAt time.Time   // when the first box past the router was last looked for
	var boxFor netip.Addr // and behind which router
	var box atomic.Pointer[netip.Addr]
	var pc pace
	var way string // who answered an ordinary connection last
	for {
		// Start just after the second turns. A lost ping takes 950 ms to show, and has
		// to be in before that second is closed, or the next one paints over it.
		at := time.Now().UnixMilli()/1000*1000 + 50
		if at <= time.Now().UnixMilli() || at == began {
			at += 1000
		}
		began = at
		select {
		case <-r.stop:
			return nil
		case <-time.After(time.Until(time.UnixMilli(at))):
		}
		if n%20 == 0 {
			refresh()
		}
		n++
		ni := r.net.Load()
		if !r.ping.Load() {
			if state != "off" {
				state = "off"
				r.hub.Source("ping", "Ping", 0, "Turned off in settings")
			}
			continue
		}
		if ni == nil || !ni.gateway.IsValid() {
			if state != "none" {
				state = "none"
				r.hub.Source("ping", "Ping", 2, "No network connection")
			}
			continue
		}
		to, err := netip.ParseAddr(r.pingTo.Load().(string))
		if err != nil {
			continue
		}
		other := secondAddress(to)
		link := "cable"
		if ni.wifi {
			link = "Wi-Fi"
		}
		s := fmt.Sprintf("Router %s over %s, internet %s", ni.gateway, link, to)
		slow := pc.slow(began)
		if slow {
			s = fmt.Sprintf("%s leaves most pings unanswered, but ordinary connections get through, so your internet is fine. Asking every %d seconds for now, that way", to, slowStep)
		}
		if s != state {
			state = s
			r.hub.Source("ping", "Ping", 1, s)
		}
		now := time.Now().UnixMilli()
		ways := []string{netip.AddrPortFrom(other, 443).String(), netip.AddrPortFrom(to, 443).String()}
		if slow && way != "" {
			ways = []string{way}
		}
		// ask finds out whether anything else gets through in the same second.
		ask := func(wait uint32, pings bool) bool {
			var wg sync.WaitGroup
			var p, c float32 = -1, -1
			var by string
			wg.Add(1)
			go func() { defer wg.Done(); c, by = reachAny(time.Duration(wait)*time.Millisecond, ways...) }()
			if pings {
				wg.Add(2)
				go func() { defer wg.Done(); p = win.PingFor(h3, other, wait) }()
				go func() {
					defer wg.Done()
					if b := box.Load(); b != nil && b.IsValid() {
						r.agg.PingMore(now, true, win.PingFor(h4, *b, wait))
					}
				}()
			}
			wg.Wait()
			if by != "" {
				way = by
			}
			if p < 0 {
				p = c
			}
			r.agg.PingMore(now, false, p)
			return p > 0
		}
		var wg sync.WaitGroup
		var v float32
		var ok bool
		wg.Add(1)
		go func() { defer wg.Done(); r.agg.Ping(now, true, win.Ping(h1, ni.gateway)) }()
		if slow && n%slowStep != 0 {
			wg.Wait()
			continue
		}
		wg.Add(1)
		go func() { defer wg.Done(); v = win.Ping(h2, to); r.agg.Ping(now, false, v) }()
		watching := !slow && !lostAt.IsZero() && time.Since(lostAt) < time.Minute
		if watching { // for a minute after a lost ping, ask both at the same moment
			wg.Add(1)
			go func() { defer wg.Done(); ok = ask(950, true) }()
		}
		wg.Wait()
		if v < 0 {
			lostAt = time.Now()
			if !watching {
				ok = ask(700, !slow)
			}
		}
		if watching || v < 0 {
			pc.saw(v >= 0, ok, began)
		}
		if !watching && v >= 0 && (boxFor != ni.gateway || time.Since(boxAt) > 6*time.Hour) {
			boxFor, boxAt = ni.gateway, time.Now()
			gw := ni.gateway
			go func() { b := firstBox(h5, to, gw); box.Store(&b) }()
		}
	}
}

// secondAddress is asked only while the first is silent. It belongs to someone
// else, so that both being gone means something.
func secondAddress(first netip.Addr) netip.Addr {
	if v := netip.AddrFrom4([4]byte{9, 9, 9, 9}); first != v {
		return v
	}
	return netip.AddrFrom4([4]byte{1, 1, 1, 1})
}

func (r *Recorder) connLoop() error {
	r.hub.Source("conn", "Open connections", 1, "")
	on := map[[20]byte]bool{}
	return r.every(2*time.Second, func() error {
		rows, err := tcpRows()
		if err != nil {
			return err
		}
		now := time.Now().UnixMilli()
		fg := r.fg.Load()
		rtt := map[connKey]float32{}
		still := map[[20]byte]bool{}
		for i := range rows {
			w := &rows[i]
			switch {
			case w.state == 2 && w.local.IsUnspecified():
				if a := r.hub.App(r.procs.appOf(w.pid)); a != nil {
					r.hub.Flags().Listening(now, a, w.lport, "TCP")
				}
			case w.state == 5 && w.pid == fg && fg != 0 && w.remote.Is4() && !w.remote.IsLoopback() && len(still) < 8:
				if v := roundTrip(w, !on[w.raw]); v > 0 {
					rtt[connKey{w.pid, w.remote, w.rport, false}] = v
				}
				still[w.raw] = true
			}
		}
		on = still
		r.rttMu.Lock()
		r.rtt = rtt
		r.rttMu.Unlock()
		return nil
	})
}

func (r *Recorder) signLoop() error {
	r.hub.Source("sign", "Publisher check", 1, "Checked on this PC, nothing is sent anywhere")
	for {
		select {
		case <-r.stop:
			return nil
		case id := <-r.procs.toSign:
			a := r.hub.App(id)
			if a == nil || a.Path == "" {
				continue
			}
			s, who := r.sign(a.Path)
			if a.Signed != s || a.Signer != who {
				a.Signed, a.Signer = s, who
				r.hub.PutApp(*a)
			}
			time.Sleep(15 * time.Millisecond)
		}
	}
}

func (r *Recorder) autoLoop() error {
	time.Sleep(6 * time.Second)
	inet := `Software\Microsoft\Windows\CurrentVersion\Internet Settings`
	return r.every(5*time.Minute, func() error {
		now := time.Now().UnixMilli()
		list := scanAutostart(r.sign)
		r.hub.Flags().Autos(now, list)
		where := map[string]string{}
		for _, a := range list {
			if a.Path != "" && a.Where != "Windows drivers" {
				where[strings.ToLower(a.Path)] = a.Where
			}
		}
		r.hub.Autos(where)
		r.hub.Source("auto", "Startup programs", 1, fmt.Sprintf("Watching %d entries", len(list)))

		px := ""
		if win.RegGet(syscall.HKEY_CURRENT_USER, inet, "ProxyEnable") == "1" {
			px = win.RegGet(syscall.HKEY_CURRENT_USER, inet, "ProxyServer")
		}
		if s := win.RegGet(syscall.HKEY_CURRENT_USER, inet, "AutoConfigURL"); s != "" {
			px += " script " + s
		}
		r.hub.Flags().NetConfig(now, "proxy", strings.TrimSpace(px))
		if b, err := os.ReadFile(filepath.Join(win.Sysdir, `drivers\etc\hosts`)); err == nil {
			var lines []string
			for _, l := range strings.Split(string(b), "\n") {
				if l, _, _ = strings.Cut(l, "#"); strings.TrimSpace(l) != "" {
					lines = append(lines, strings.Join(strings.Fields(l), " "))
				}
			}
			r.hub.Flags().NetConfig(now, "hosts", strings.Join(lines, "; "))
		}
		return nil
	})
}

func (r *Recorder) eventLoop(first chan struct{}) error {
	rd := newEvReader()
	n := 0
	var once sync.Once
	return r.every(3*time.Second, func() error {
		var bad []string
		var all []model.RawEvent
		for i, c := range evChannels {
			if n%10 != 0 && i > 1 {
				continue // the busy two every time, the rest now and then
			}
			v, err := rd.Read(c.name, c.filter, 7)
			if err != nil {
				bad = append(bad, strings.TrimSuffix(filepath.Base(c.name), "/Operational"))
				if n == 0 {
					log.Print(err)
				}
				continue
			}
			all = append(all, v...)
		}
		sort.Slice(all, func(i, j int) bool { return all[i].T < all[j].T })
		for i := range all {
			r.hub.AddEvent(&all[i])
		}
		if n == 0 {
			note := fmt.Sprintf("Read %d entries from the past week", len(all))
			ok := 1
			if len(bad) == len(evChannels) {
				ok, note = 2, "None of the logs could be opened"
			} else if len(bad) > 0 {
				note += ". Could not open: " + strings.Join(bad, ", ")
			}
			r.hub.Source("events", "Windows logs", ok, note)
			once.Do(func() { close(first) })
		}
		n++
		return nil
	})
}
