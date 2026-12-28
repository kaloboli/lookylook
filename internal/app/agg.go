package app

import (
	"net/netip"
	"sort"
	"sync"

	"lookylook/internal/model"
)

// Agg collects everything the collectors report, sorted into seconds, and turns
// each finished second into a Tick.

type procDelta struct {
	pid     uint32
	app     string
	cpu     float32 // % of the whole processor
	hf      uint32
	rd, wr  float64 // bytes, only used when the disk trace is off
	mem     float32 // MB
	started bool
}

type quarter struct {
	ms    int64
	dt    float64 // seconds
	cpu   float32
	cores []float32
	dpc   float32
	procs []procDelta
}

type connKey struct {
	pid  uint32
	addr netip.Addr
	port uint16
	udp  bool
}

type diskAcc struct {
	r, w float64
	lat  float32
}

type secData struct {
	q       []quarter
	disk    map[uint32]*diskAcc
	diskLat float32
	diskNo  uint32
	net     map[uint32]*[2]float64
	conn    map[connKey]*[2]float64
	dpcMax  float32
	dpcDrv  string
	stall   float32
	gpu     *gpuSnap
	sys     *sysSnap
	pg, pn  float32
	p2, ph  float32
	hasP    bool
}

type gpuSnap struct {
	util   float32
	byPid  map[uint32][2]float32 // use %, video memory MB
	t, w   float32
	mhz    float32
	th     string
	mem    float32
	memTot float32
}

type sysSnap struct {
	mem, memTot, com, comTot float32
	clk, cpuT, cpuW          float32
	dact                     float32
	dnam                     string
	ni, no                   float32
	fg                       uint32
	hung                     bool
}

type frameKey struct {
	pid uint32
	sc  uint64
}

type frameTrack struct {
	last float64 // ms
	pts  []model.FramePt
	end  []int64
}

type Agg struct {
	mu     sync.Mutex
	secs   map[int64]*secData
	frames map[frameKey]*frameTrack

	appOf   func(pid uint32) string
	hostOf  func(a netip.Addr) string
	rttOf   func(k connKey) float32
	hasDisk func() bool
	cpuBand [2]float64 // idle and full-load watts for this processor, for the estimate
	guessed bool

	game    uint32
	gameSC  frameKey
	streak  int
	streakP uint32
	gameAt  int64
	lastFg  uint32
	floor   int64
	lastSys *sysSnap
	lastGpu *gpuSnap
	idleW   [2]float32 // lowest watts seen lately: processor, graphics card
}

func NewAgg() *Agg {
	return &Agg{secs: map[int64]*secData{}, frames: map[frameKey]*frameTrack{}}
}

func (a *Agg) sec(ms int64) *secData {
	s := ms / 1000
	if s < a.floor {
		s = a.floor // arrived late: count it in the oldest open second rather than lose it
	}
	d := a.secs[s]
	if d == nil {
		d = &secData{disk: map[uint32]*diskAcc{}, net: map[uint32]*[2]float64{}, conn: map[connKey]*[2]float64{}, pg: -2, pn: -2}
		a.secs[s] = d
	}
	return d
}

func (a *Agg) Quarter(q quarter) {
	a.mu.Lock()
	d := a.sec(q.ms)
	d.q = append(d.q, q)
	a.mu.Unlock()
}

func (a *Agg) Disk(ms int64, pid uint32, bytes float64, write bool, lat float32, disk uint32) {
	a.mu.Lock()
	d := a.sec(ms)
	x := d.disk[pid]
	if x == nil {
		x = &diskAcc{}
		d.disk[pid] = x
	}
	if write {
		x.w += bytes
	} else {
		x.r += bytes
	}
	x.lat = max(x.lat, lat)
	if lat > d.diskLat {
		d.diskLat, d.diskNo = lat, disk
	}
	a.mu.Unlock()
}

func (a *Agg) Net(ms int64, k connKey, in, out float64) {
	a.mu.Lock()
	d := a.sec(ms)
	x := d.net[k.pid]
	if x == nil {
		x = new([2]float64)
		d.net[k.pid] = x
	}
	x[0] += in
	x[1] += out
	c := d.conn[k]
	if c == nil {
		if len(d.conn) > 4000 {
			a.mu.Unlock()
			return
		}
		c = new([2]float64)
		d.conn[k] = c
	}
	c[0] += in
	c[1] += out
	a.mu.Unlock()
}

func (a *Agg) Dpc(ms int64, dur float32, drv func() string) {
	a.mu.Lock()
	d := a.sec(ms)
	if dur > d.dpcMax {
		d.dpcMax, d.dpcDrv = dur, drv()
	}
	a.mu.Unlock()
}

func (a *Agg) Stall(ms int64, dur float32) {
	a.mu.Lock()
	d := a.sec(ms)
	d.stall = max(d.stall, dur)
	a.mu.Unlock()
}

func (a *Agg) Gpu(ms int64, g *gpuSnap) {
	a.mu.Lock()
	a.sec(ms).gpu = g
	a.mu.Unlock()
}

func (a *Agg) Sys(ms int64, s *sysSnap) {
	a.mu.Lock()
	a.sec(ms).sys = s
	a.mu.Unlock()
}

func (a *Agg) Ping(ms int64, router bool, v float32) {
	a.mu.Lock()
	d := a.sec(ms)
	if router {
		d.pg = v
	} else {
		d.pn = v
	}
	a.mu.Unlock()
}

// PingMore notes the pings that are only sent around a lost one: to a second
// address, and to the first box past the router.
func (a *Agg) PingMore(ms int64, box bool, v float32) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if ms/1000 < a.floor {
		return // too late for its second, and it says nothing about the next
	}
	if d := a.sec(ms); box {
		d.ph = v
	} else {
		d.p2 = v
	}
}

// Present notes that a program handed a finished frame to the screen.
func (a *Agg) Present(ms float64, k frameKey) {
	a.mu.Lock()
	defer a.mu.Unlock()
	f := a.frames[k]
	if f == nil {
		if len(a.frames) > 200 {
			a.frames = map[frameKey]*frameTrack{}
		}
		f = &frameTrack{last: ms}
		a.frames[k] = f
		return
	}
	dt := ms - f.last
	if dt <= 0 {
		return
	}
	if dt < 10_000 {
		f.pts = append(f.pts, model.FramePt{T: int64(f.last), Ms: float32(dt)})
		f.end = append(f.end, int64(ms))
		if len(f.pts) > 20000 {
			f.pts = append([]model.FramePt(nil), f.pts[len(f.pts)-14000:]...)
			f.end = append([]int64(nil), f.end[len(f.end)-14000:]...)
		}
	}
	f.last = ms
}

func (f *frameTrack) between(t0, t1 int64) []model.FramePt {
	i := sort.Search(len(f.end), func(i int) bool { return f.end[i] >= t0 })
	j := sort.Search(len(f.end), func(i int) bool { return f.end[i] >= t1 })
	return f.pts[i:j]
}

// Frames returns the game's frame times for an incident.
func (a *Agg) Frames(app string, t0, t1 int64) []model.FramePt {
	a.mu.Lock()
	defer a.mu.Unlock()
	f := a.frames[a.gameSC]
	if f == nil || a.game == 0 || a.appOf(a.game) != app {
		return nil
	}
	return append([]model.FramePt(nil), f.between(t0, t1)...)
}

// pickGame follows the program in front if it draws frames continuously.
func (a *Agg) pickGame(fg uint32, s int64) {
	best, n := frameKey{}, 0
	for k, f := range a.frames {
		if k.pid == fg {
			if c := len(f.between(s*1000, s*1000+1000)); c > n {
				best, n = k, c
			}
		}
	}
	if n >= 20 {
		if a.streakP != fg {
			a.streak, a.streakP = 0, fg
		}
		a.streak++
		if a.streak >= 5 || fg == a.game {
			a.game, a.gameSC, a.gameAt = fg, best, s
		}
	} else if fg != a.game {
		a.streak = 0
	}
	if a.game != 0 {
		if f := a.frames[a.gameSC]; f != nil && len(f.between(s*1000, s*1000+1000)) > 0 {
			a.gameAt = s
		}
		if s-a.gameAt > 20 {
			a.game, a.gameSC, a.streak = 0, frameKey{}, 0
		}
	}
	if s%30 == 0 {
		for k, f := range a.frames {
			if int64(f.last) < (s-60)*1000 {
				delete(a.frames, k)
			}
		}
	}
}

// Finish closes one second and builds its Tick. It returns nil when nothing was sampled.
func (a *Agg) Finish(s int64) *model.Tick {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.floor = s + 1
	d := a.secs[s]
	for k := range a.secs {
		if k <= s {
			delete(a.secs, k)
		}
	}
	if d == nil || (len(d.q) == 0 && d.stall == 0) {
		return nil
	}
	t := &model.Tick{T: s * 1000, PG: d.pg, PN: d.pn, P2: d.p2, PH: d.ph, Stall: model.R0(d.stall), DpcMs: float32(int(d.dpcMax*100+.5)) / 100, DpcDrv: d.dpcDrv, DLat: model.R1(d.diskLat)}
	if d.sys == nil {
		d.sys = a.lastSys
	}
	a.lastSys = d.sys
	if d.gpu == nil {
		d.gpu = a.lastGpu
	}
	a.lastGpu = d.gpu
	if y := d.sys; y != nil {
		t.Mem, t.MTot, t.Com, t.CTot = model.R0(y.mem), model.R0(y.memTot), model.R0(y.com), model.R0(y.comTot)
		t.Clk, t.CpuT, t.DAct, t.DNam = model.R1(y.clk), model.R1(y.cpuT), model.R1(y.dact), y.dnam
		t.NI, t.NO, t.Hung, t.CpuW = model.R0(y.ni), model.R0(y.no), y.hung, model.R1(y.cpuW)
		a.lastFg = y.fg
	}
	t.Fg = a.appOf(a.lastFg)

	apps := map[string]*model.AppS{}
	get := func(id string) *model.AppS {
		x := apps[id]
		if x == nil {
			x = &model.AppS{K: id}
			apps[id] = x
		}
		return x
	}
	disk := a.hasDisk != nil && a.hasDisk()
	var span float64
	for _, q := range d.q {
		span += q.dt
	}
	var cores []float32
	lastQ := len(d.q) - 1
	for i, q := range d.q {
		f := float32(q.dt / span)
		t.CPU += q.cpu * f
		t.CPUp = max(t.CPUp, q.cpu)
		t.Dpc += q.dpc * f
		if cores == nil {
			cores = make([]float32, len(q.cores))
		}
		for c := range q.cores {
			if c < len(cores) {
				cores[c] += q.cores[c] * f
			}
			t.Core = max(t.Core, q.cores[c])
		}
		quick := map[string]float32{}
		for _, p := range q.procs {
			if p.app == "" {
				continue
			}
			x := get(p.app)
			x.C += p.cpu * f
			quick[p.app] += p.cpu
			x.HF += float32(p.hf)
			t.HF += float32(p.hf)
			x.S = x.S || p.started
			if i == lastQ {
				x.N++
				x.M += p.mem
			}
			if !disk {
				x.R += float32(p.rd)
				x.W += float32(p.wr)
				t.DR += float32(p.rd)
				t.DW += float32(p.wr)
			}
		}
		for id, v := range quick {
			apps[id].P = max(apps[id].P, v)
		}
	}
	for _, c := range cores {
		t.Cores = append(t.Cores, uint8(model.Clampf(c+.5, 0, 100)))
	}
	if disk {
		for pid, x := range d.disk {
			id := a.appOf(pid)
			if id == "" {
				id = a.appOf(4)
			}
			t.DR += float32(x.r)
			t.DW += float32(x.w)
			if id == "" {
				continue
			}
			y := get(id)
			y.R += float32(x.r)
			y.W += float32(x.w)
			y.L = max(y.L, model.R1(x.lat))
		}
	}
	if t.NI == 0 && t.NO == 0 { // no real network port reported, for example behind some VPNs
		for _, x := range d.net {
			t.NI += float32(x[0])
			t.NO += float32(x[1])
		}
	}
	for pid, x := range d.net {
		if id := a.appOf(pid); id != "" {
			y := get(id)
			y.I += float32(x[0])
			y.O += float32(x[1])
		}
	}
	if g := d.gpu; g != nil {
		t.GPU, t.GpuT, t.GpuW, t.GpuMz, t.GpuTh, t.VMem, t.VTot = model.R1(g.util), g.t, model.R0(g.w), g.mhz, g.th, model.R0(g.mem), model.R0(g.memTot)
		for pid, v := range g.byPid {
			if id := a.appOf(pid); id != "" {
				y := get(id)
				y.G += v[0]
				y.V += v[1]
			}
		}
	}
	type cn struct {
		app, host, addr string
		port            uint16
		udp             bool
	}
	cs := map[cn]*model.ConnS{}
	for k, x := range d.conn {
		id := a.appOf(k.pid)
		if id == "" {
			continue
		}
		c := cn{id, "", k.addr.String(), k.port, k.udp}
		if a.hostOf != nil {
			c.host = a.hostOf(k.addr)
		}
		y := cs[c]
		if y == nil {
			y = &model.ConnS{K: id, H: c.host, A: c.addr, P: k.port, U: k.udp}
			cs[c] = y
		}
		y.I += float32(x[0])
		y.O += float32(x[1])
		if a.rttOf != nil && !k.udp {
			y.RT = max(y.RT, a.rttOf(k))
		}
	}
	for _, c := range cs {
		c.I, c.O = model.R0(c.I), model.R0(c.O)
		t.Conns = append(t.Conns, *c)
	}
	sort.Slice(t.Conns, func(i, j int) bool { return t.Conns[i].I+t.Conns[i].O > t.Conns[j].I+t.Conns[j].O })
	if len(t.Conns) > 80 {
		t.Conns = t.Conns[:80]
	}

	a.pickGame(a.lastFg, s)
	if f := a.frames[a.gameSC]; a.game != 0 && f != nil {
		t.Game = a.appOf(a.game)
		v := f.between(s*1000, s*1000+1000)
		rec := f.pts[max(0, len(f.pts)-600):]
		ms := make([]float32, len(rec))
		for i := range rec {
			ms[i] = rec[i].Ms
		}
		t.FMed = float32(int(model.Median(ms)*100+.5)) / 100
		t.FPS = float32(len(v))
		lim := max(40, t.FMed*4)
		for _, p := range v {
			t.FMax = max(t.FMax, model.R1(p.Ms))
			if p.Ms >= lim {
				t.Hit = append(t.Hit, float32(p.T-t.T), model.R1(p.Ms))
			}
		}
	}

	t.CPU, t.CPUp, t.Core, t.Dpc = model.R1(t.CPU), model.R1(t.CPUp), model.R1(t.Core), model.R1(t.Dpc)
	t.DR, t.DW, t.HF = model.R0(t.DR), model.R0(t.DW), model.R0(t.HF)
	if t.CpuW <= 0 && a.cpuBand[1] > 0 && d.sys != nil {
		t.CpuW, t.CpuE = model.R1(guessWatts(a.cpuBand[0], a.cpuBand[1], float64(t.CPU))), true
	}
	if t.CpuE != a.guessed { // measured and estimated watts rest at different levels
		a.guessed, a.idleW[0] = t.CpuE, 0
	}
	shareWatts(&a.idleW, t.CpuW, t.GpuW, apps)
	for _, x := range apps {
		x.C, x.P, x.G, x.V, x.M = model.R1(x.C), model.R1(x.P), model.R1(x.G), model.R0(x.V), model.R0(x.M)
		x.R, x.W, x.I, x.O, x.HF = model.R0(x.R), model.R0(x.W), model.R0(x.I), model.R0(x.O), model.R0(x.HF)
		t.Apps = append(t.Apps, *x)
	}
	sort.Slice(t.Apps, func(i, j int) bool { return t.Apps[i].K < t.Apps[j].K })
	return t
}

// shareWatts splits the power above idle between programs by how hard each one
// worked the processor and the graphics card. Nothing measures this directly, so
// it is an estimate; the totals it splits are measured.
func shareWatts(idle *[2]float32, cpuW, gpuW float32, apps map[string]*model.AppS) {
	var c, g float32
	for _, x := range apps {
		c += x.C
		g += x.G
	}
	load := [2]float32{c, g}
	guess := [2]float32{22, 18} // typical desktop parts, until this PC has been seen resting
	for i, w := range []float32{cpuW, gpuW} {
		switch {
		case w <= 0:
		case idle[i] == 0:
			idle[i] = min(w, guess[i])
		case w < idle[i]:
			idle[i] = w
		case load[i] < 5: // resting: this is what just being on costs
			idle[i] += .02 * (w - idle[i])
		}
	}
	for _, x := range apps {
		if cpuW > 0 && c > .5 {
			x.E += (cpuW - idle[0]) * x.C / c
		}
		if gpuW > 0 && g > .5 {
			x.E += (gpuW - idle[1]) * x.G / g
		}
		x.E = model.R1(x.E)
	}
}
