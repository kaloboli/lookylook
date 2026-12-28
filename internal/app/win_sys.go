//go:build windows

package app

import (
	"fmt"
	"math"
	"net/netip"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"lookylook/internal/decode"
	"lookylook/internal/model"
)

// ---- Windows performance counters ----

var (
	pPdhOpen    = pdh.NewProc("PdhOpenQueryW")
	pPdhAdd     = pdh.NewProc("PdhAddEnglishCounterW")
	pPdhCollect = pdh.NewProc("PdhCollectQueryData")
	pPdhArray   = pdh.NewProc("PdhGetFormattedCounterArrayW")
)

type counters struct {
	q   uintptr
	h   map[string]uintptr
	buf []byte
}

func newCounters() (*counters, error) {
	c := &counters{h: map[string]uintptr{}, buf: make([]byte, 256<<10)}
	if r, _, _ := pPdhOpen.Call(0, 0, uintptr(unsafe.Pointer(&c.q))); r != 0 {
		return nil, fmt.Errorf("PdhOpenQuery 0x%x", r)
	}
	return c, nil
}

func (c *counters) add(path string) error {
	var h uintptr
	if r, _, _ := pPdhAdd.Call(c.q, up(u16(path)), 0, uintptr(unsafe.Pointer(&h))); r != 0 {
		return fmt.Errorf("counter %s: 0x%x", path, r)
	}
	c.h[path] = h
	return nil
}

func (c *counters) collect() bool {
	r, _, _ := pPdhCollect.Call(c.q)
	return r == 0
}

func (c *counters) each(path string, fn func(inst string, v float64)) {
	h := c.h[path]
	if h == 0 {
		return
	}
	for try := 0; try < 3; try++ {
		size, n := uint32(len(c.buf)), uint32(0)
		r, _, _ := pPdhArray.Call(h, 0x8200, uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&n)), uintptr(unsafe.Pointer(&c.buf[0])))
		if uint32(r) == 0x800007D2 {
			c.buf = make([]byte, int(size)+64<<10)
			continue
		}
		if r != 0 {
			return
		}
		for i := 0; i < int(n) && (i+1)*24 <= len(c.buf); i++ {
			o := i * 24
			if st := decode.Le.Uint32(c.buf[o+8:]); st > 1 {
				continue
			}
			fn(wstr(uintptr(decode.Le.Uint64(c.buf[o:])), 400), math.Float64frombits(decode.Le.Uint64(c.buf[o+16:])))
		}
		return
	}
}

const (
	cGpuEng = `\GPU Engine(*)\Utilization Percentage`
	cGpuMem = `\GPU Process Memory(*)\Dedicated Usage`
	cGpuTot = `\GPU Adapter Memory(*)\Dedicated Usage`
	cDisk   = `\PhysicalDisk(*)\% Idle Time`
	cEnergy = `\Energy Meter(*)\Power`
	cPerf   = `\Processor Information(_Total)\% Processor Performance`
)

var rePid = regexp.MustCompile(`^pid_(\d+)_`)

func (c *counters) gpu() *gpuSnap {
	g := &gpuSnap{byPid: map[uint32][2]float32{}}
	type pe struct {
		pid uint32
		eng string
	}
	per, tot := map[pe]float64{}, map[string]float64{}
	c.each(cGpuEng, func(in string, v float64) {
		m := rePid.FindStringSubmatch(in)
		if m == nil || v <= 0 {
			return
		}
		pid, _ := strconv.Atoi(m[1])
		eng := in[len(m[0]):]
		per[pe{uint32(pid), eng}] += v
		tot[eng] += v
	})
	for k, v := range per {
		x := g.byPid[k.pid]
		x[0] = max(x[0], float32(math.Min(v, 100)))
		g.byPid[k.pid] = x
	}
	for _, v := range tot {
		g.util = max(g.util, float32(math.Min(v, 100)))
	}
	c.each(cGpuMem, func(in string, v float64) {
		if m := rePid.FindStringSubmatch(in); m != nil && v > 0 {
			pid, _ := strconv.Atoi(m[1])
			x := g.byPid[uint32(pid)]
			x[1] += float32(v / 1048576)
			g.byPid[uint32(pid)] = x
		}
	})
	c.each(cGpuTot, func(_ string, v float64) { g.mem = max(g.mem, float32(v/1048576)) })
	return g
}

// ---- NVIDIA's own readings ----

type nvml struct {
	dev                                 uintptr
	temp, mem, power, clock, thr, name_ *syscall.LazyProc
}

func openNvml() (*nvml, string, error) {
	d := dll("nvml.dll")
	if d.Load() != nil {
		return nil, "", fmt.Errorf("no NVIDIA driver found")
	}
	if r, _, _ := d.NewProc("nvmlInit_v2").Call(); r != 0 {
		return nil, "", fmt.Errorf("nvmlInit returned %d", r)
	}
	n := &nvml{temp: d.NewProc("nvmlDeviceGetTemperature"), mem: d.NewProc("nvmlDeviceGetMemoryInfo"), power: d.NewProc("nvmlDeviceGetPowerUsage"),
		clock: d.NewProc("nvmlDeviceGetClockInfo"), thr: d.NewProc("nvmlDeviceGetCurrentClocksThrottleReasons"), name_: d.NewProc("nvmlDeviceGetName")}
	if r, _, _ := d.NewProc("nvmlDeviceGetHandleByIndex_v2").Call(0, uintptr(unsafe.Pointer(&n.dev))); r != 0 {
		return nil, "", fmt.Errorf("no NVIDIA card answered (%d)", r)
	}
	b := make([]byte, 96)
	n.name_.Call(n.dev, uintptr(unsafe.Pointer(&b[0])), 96)
	i := 0
	for i < 96 && b[i] != 0 {
		i++
	}
	return n, string(b[:i]), nil
}

func (n *nvml) read(g *gpuSnap) {
	var v uint32
	if r, _, _ := n.temp.Call(n.dev, 0, uintptr(unsafe.Pointer(&v))); r == 0 {
		g.t = float32(v)
	}
	if r, _, _ := n.power.Call(n.dev, uintptr(unsafe.Pointer(&v))); r == 0 {
		g.w = float32(v) / 1000
	}
	if r, _, _ := n.clock.Call(n.dev, 0, uintptr(unsafe.Pointer(&v))); r == 0 {
		g.mhz = float32(v)
	}
	var m [3]uint64
	if r, _, _ := n.mem.Call(n.dev, uintptr(unsafe.Pointer(&m[0]))); r == 0 {
		g.memTot, g.mem = float32(m[0]/1048576), float32(m[2]/1048576)
	}
	if n.thr.Find() == nil {
		var t uint64
		if r, _, _ := n.thr.Call(n.dev, uintptr(unsafe.Pointer(&t))); r == 0 {
			switch {
			case t&(0x20|0x40) != 0: // software or hardware thermal slowdown
				g.th = "heat"
			case t&(0x4|0x80) != 0:
				g.th = "power"
			}
		}
	}
}

// ---- memory, adapters, foreground ----

func readMemory(s *sysSnap) {
	b := make([]byte, 104)
	if r, _, _ := pPerfInfo.Call(uintptr(unsafe.Pointer(&b[0])), 104); r == 0 {
		return
	}
	pg := float64(decode.Le.Uint64(b[80:])) / 1048576
	f := func(o int) float32 { return float32(float64(decode.Le.Uint64(b[o:])) * pg) }
	s.com, s.comTot, s.memTot = f(8), f(16), f(32)
	s.mem = s.memTot - f(40)
}

var pIfTable = iphlp.NewProc("GetIfTable2")
var pFreeMib = iphlp.NewProc("FreeMibTable")

type adapters struct {
	last map[uint32][2]uint64
	at   int64
}

// read adds up the real network ports. Virtual ones would count traffic twice.
func (a *adapters) read(s *sysSnap) error {
	var tab uintptr
	if r, _, _ := pIfTable.Call(uintptr(unsafe.Pointer(&tab))); r != 0 {
		return winErr("GetIfTable2", r)
	}
	defer pFreeMib.Call(tab)
	now := qpc()
	dt := float64(now-a.at) / float64(qpf)
	cur := map[uint32][2]uint64{}
	n := int(rd32(tab))
	for i := 0; i < n && i < 2000; i++ {
		r := tab + 8 + uintptr(i)*1352
		if *(*uint8)(ptr(r + 1152))&1 == 0 || rd32(r+1156) != 1 {
			continue
		}
		ix := rd32(r + 8)
		v := [2]uint64{rd64(r + 1208), rd64(r + 1280)}
		cur[ix] = v
		if o, ok := a.last[ix]; ok && a.at != 0 && dt > 0 && v[0] >= o[0] && v[1] >= o[1] {
			s.ni += float32(float64(v[0]-o[0]) / dt)
			s.no += float32(float64(v[1]-o[1]) / dt)
		}
	}
	a.last, a.at = cur, now
	return nil
}

func foreground() (pid uint32, hung bool) {
	h, _, _ := pForeground.Call()
	if h == 0 {
		return 0, false
	}
	pWindowPid.Call(h, uintptr(unsafe.Pointer(&pid)))
	r, _, _ := pIsHung.Call(h)
	return pid, r != 0
}

// ---- where the internet is ----

var pAdapterAddrs = arpDLL.NewProc("GetAdaptersAddresses")

type netInfo struct {
	gateway netip.Addr
	local   map[netip.Addr]bool
	dns     []string
	name    string
	wifi    bool
}

func sockAddr(p uintptr) netip.Addr {
	if p == 0 {
		return netip.Addr{}
	}
	sa := rd64(p)
	if sa == 0 {
		return netip.Addr{}
	}
	switch rd16(uintptr(sa)) {
	case 2:
		return netip.AddrFrom4(*(*[4]byte)(ptr(uintptr(sa) + 4)))
	case 23:
		return netip.AddrFrom16(*(*[16]byte)(ptr(uintptr(sa) + 8))).Unmap()
	}
	return netip.Addr{}
}

func readNetInfo() (*netInfo, error) {
	n := uint32(64 << 10)
	var b []byte
	for try := 0; ; try++ {
		b = alloc(int(n))
		r, _, _ := pAdapterAddrs.Call(0, 0x80, 0, addr(b), uintptr(unsafe.Pointer(&n)))
		if r == 0 {
			break
		}
		if r == 111 && try < 4 {
			n += 32 << 10
			continue
		}
		return nil, winErr("GetAdaptersAddresses", r)
	}
	out := &netInfo{local: map[netip.Addr]bool{}}
	best := uint32(math.MaxUint32)
	for a := addr(b); a != 0; a = uintptr(rd64(a + 8)) {
		for u := uintptr(rd64(a + 24)); u != 0; u = uintptr(rd64(u + 8)) {
			if ip := sockAddr(u + 16); ip.IsValid() {
				out.local[ip] = true
			}
		}
		if rd32(a+104) != 1 {
			continue
		}
		for g := uintptr(rd64(a + 208)); g != 0; g = uintptr(rd64(g + 8)) {
			ip := sockAddr(g + 16)
			if m := rd32(a + 216); ip.Is4() && ip != netip.AddrFrom4([4]byte{}) && m < best {
				best = m
				out.gateway, out.name, out.wifi = ip, wstr(uintptr(rd64(a+72)), 200), rd32(a+100) == 71
				out.dns = nil
				for d := uintptr(rd64(a + 48)); d != 0; d = uintptr(rd64(d + 8)) {
					if ip := sockAddr(d + 16); ip.IsValid() {
						out.dns = append(out.dns, ip.String())
					}
				}
			}
		}
	}
	runtime.KeepAlive(b)
	return out, nil
}

// ---- ping ----

var (
	icmpDLL   = dll("icmp:iphlpapi.dll")
	pIcmpOpen = icmpDLL.NewProc("IcmpCreateFile")
	pIcmpSend = icmpDLL.NewProc("IcmpSendEcho")
)

// ping returns the round trip in ms with finer steps than Windows' whole numbers, or -1 when lost.
func ping(h uintptr, to netip.Addr) float32 { return pingFor(h, to, 950) }

func pingFor(h uintptr, to netip.Addr, wait uint32) float32 {
	v, st, _ := echo(h, to, wait, 0)
	if st != 0 {
		return -1
	}
	return v
}

// echo sends one ping that may pass at most ttl routers, or as many as it
// needs when ttl is 0. It returns Windows' own status code and who answered.
func echo(h uintptr, to netip.Addr, wait uint32, ttl uint8) (ms float32, status uint32, from netip.Addr) {
	a := to.As4()
	data := [8]byte{'b', 'l', 'a', 'c', 'k', 'b', 'o', 'x'}
	reply := make([]byte, 256)
	var o uintptr
	opt := alloc(16)
	if ttl > 0 {
		opt[0] = ttl
		o = addr(opt)
	}
	t0 := qpc()
	r, _, _ := pIcmpSend.Call(h, uintptr(decode.Le.Uint32(a[:])), uintptr(unsafe.Pointer(&data[0])), 8, o, uintptr(unsafe.Pointer(&reply[0])), 256, uintptr(wait))
	el := float32(float64(qpc()-t0) / float64(qpf) * 1000)
	runtime.KeepAlive(opt)
	status = decode.Le.Uint32(reply[4:])
	from = netip.AddrFrom4([4]byte(reply[:4]))
	if r == 0 && status == 0 {
		status = 11010 // nothing came back in time
	}
	return max(model.R1(el), .1), status, from
}

const ttlExpired = 11013

// firstBox finds what comes right after the router on the way out, and keeps
// it only if it answers pings when all is well. Many don't.
func firstBox(h uintptr, to netip.Addr, router netip.Addr) netip.Addr {
	_, st, box := echo(h, to, 900, 2)
	if st != ttlExpired || !box.IsValid() || box.IsUnspecified() || box == router || box == to {
		return netip.Addr{}
	}
	for i := 0; i < 3; i++ {
		if pingFor(h, box, 900) < 0 {
			return netip.Addr{}
		}
		time.Sleep(200 * time.Millisecond)
	}
	return box
}

// ---- the freeze detector ----

// watchStalls asks to be woken every 10 ms at the highest priority Windows
// gives a normal program. If it wakes much later, nothing else could run either.
func watchStalls(report func(endMs int64, ms float32), stop <-chan struct{}, clock func(int64) float64) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	th, _, _ := pCurThread.Call()
	pThreadPrio.Call(th, 15)
	h, _, _ := pCreateTimerEx.Call(0, 0, 2, 0x1F0003)
	if h == 0 {
		h, _, _ = pCreateTimerEx.Call(0, 0, 0, 0x1F0003)
	}
	if h == 0 {
		return fmt.Errorf("no timer available")
	}
	defer closeHandle(h)
	last, lastU := qpc(), unbiased()
	due := int64(-100_000)
	for {
		select {
		case <-stop:
			return nil
		default:
		}
		pSetTimer.Call(h, uintptr(unsafe.Pointer(&due)), 0, 0, 0, 0)
		pWait.Call(h, 1000)
		q, u := qpc(), unbiased()
		el := float64(q-last) / float64(qpf) * 1000
		awake := float64(u-lastU) / 10_000
		if over := math.Min(el, awake) - 10; over > 60 && el-awake < 500 {
			report(int64(clock(q)), float32(over))
		}
		last, lastU = q, u
	}
}

// ---- open connections ----

var (
	pTcpTable = iphlp.NewProc("GetExtendedTcpTable")
	pSetStats = iphlp.NewProc("SetPerTcpConnectionEStats")
	pGetStats = iphlp.NewProc("GetPerTcpConnectionEStats")
)

type tcpRow struct {
	state        uint32
	local        netip.Addr
	remote       netip.Addr
	lport, rport uint16
	pid          uint32
	raw          [20]byte // MIB_TCPROW for IPv4
}

func swap16(v uint32) uint16 { return uint16(v>>8&0xff | v&0xff<<8) }

func tcpRows() ([]tcpRow, error) {
	var out []tcpRow
	for _, fam := range []uintptr{2, 23} {
		n := uint32(64 << 10)
		var b []byte
		var r uintptr
		for try := 0; try < 5; try++ {
			b = make([]byte, n)
			r, _, _ = pTcpTable.Call(uintptr(unsafe.Pointer(&b[0])), uintptr(unsafe.Pointer(&n)), 0, fam, 5, 0)
			if r != 122 {
				break
			}
			n += 16 << 10
		}
		if r != 0 {
			if fam == 23 {
				break
			}
			return out, winErr("GetExtendedTcpTable", r)
		}
		cnt := int(decode.Le.Uint32(b))
		for i := 0; i < cnt; i++ {
			var t tcpRow
			if fam == 2 {
				o := 4 + i*24
				if o+24 > len(b) {
					break
				}
				copy(t.raw[:], b[o:o+20])
				t.state = decode.Le.Uint32(b[o:])
				t.local = netip.AddrFrom4([4]byte(b[o+4 : o+8]))
				t.lport = swap16(decode.Le.Uint32(b[o+8:]))
				t.remote = netip.AddrFrom4([4]byte(b[o+12 : o+16]))
				t.rport = swap16(decode.Le.Uint32(b[o+16:]))
				t.pid = decode.Le.Uint32(b[o+20:])
			} else {
				o := 4 + i*56
				if o+56 > len(b) {
					break
				}
				t.local = netip.AddrFrom16([16]byte(b[o : o+16])).Unmap()
				t.lport = swap16(decode.Le.Uint32(b[o+20:]))
				t.remote = netip.AddrFrom16([16]byte(b[o+24 : o+40])).Unmap()
				t.rport = swap16(decode.Le.Uint32(b[o+44:]))
				t.state = decode.Le.Uint32(b[o+48:])
				t.pid = decode.Le.Uint32(b[o+52:])
			}
			out = append(out, t)
		}
	}
	return out, nil
}

// roundTrip reads how long the game's own connection takes to answer.
func roundTrip(row *tcpRow, fresh bool) float32 {
	raw := row.raw
	decode.Le.PutUint32(raw[0:], 5)
	if fresh {
		on := [8]byte{1}
		pSetStats.Call(uintptr(unsafe.Pointer(&raw[0])), 3, uintptr(unsafe.Pointer(&on[0])), 0, 1, 0)
		return 0
	}
	rod := make([]byte, 160)
	r, _, _ := pGetStats.Call(uintptr(unsafe.Pointer(&raw[0])), 3, 0, 0, 0, 0, 0, 0, uintptr(unsafe.Pointer(&rod[0])), 0, 160)
	if r != 0 {
		return 0
	}
	v := decode.Le.Uint32(rod[108:])
	if v == 0 || v > 60000 {
		return 0
	}
	return float32(v)
}

// ---- AIDA64, if it is running and sharing ----

var reTemp = regexp.MustCompile(`<temp><id>(TCPUDIO|TCPUPKG|TCPU)</id><label>[^<]*</label><value>([\d.]+)</value></temp>`)

var reWatts = regexp.MustCompile(`<pwr><id>(PCPUPKG|PCPU)</id><label>[^<]*</label><value>([\d.]+)</value></pwr>`)

// packageWatts reads the processor's own energy meter through Windows 11.
// The counter is in milliwatts; anything that can't be a processor is ignored.
func (c *counters) packageWatts() float32 {
	var w float64
	c.each(cEnergy, func(in string, v float64) {
		l := strings.ToLower(in)
		if strings.Contains(l, "pkg") || strings.Contains(l, "package") && !strings.Contains(l, "core") && !strings.Contains(l, "dram") && !strings.Contains(l, "pp") {
			w += v
		}
	})
	if w > 1000 {
		w /= 1000
	}
	if w < 1 || w > 600 {
		return 0
	}
	return float32(w)
}

func readAida() (temp, watts float32, ok bool) {
	h, _, _ := pOpenMap.Call(4, 0, up(u16("AIDA64_SensorValues")))
	if h == 0 {
		return 0, 0, false
	}
	defer closeHandle(h)
	v, _, _ := pMapView.Call(h, 4, 0, 0, 0)
	if v == 0 {
		return 0, 0, false
	}
	defer pUnmap.Call(v)
	var mbi [48]byte
	pVirtualQuery.Call(v, uintptr(unsafe.Pointer(&mbi[0])), 48)
	size := int(decode.Le.Uint64(mbi[24:]))
	if size <= 0 || size > 1<<20 {
		size = 4096
	}
	s := aidaText(unsafe.Slice((*byte)(ptr(v)), size))
	return parseAida(s), parseWatts(s), true
}

// aidaText reads the shared block. One AIDA64 release wrote it in two-byte characters.
func aidaText(b []byte) string {
	if len(b) > 3 && b[0] != 0 && b[1] == 0 && b[2] != 0 {
		n := 0
		for n+1 < len(b) && (b[n] != 0 || b[n+1] != 0) {
			n += 2
		}
		return utf16le(b[:n])
	}
	n := 0
	for n < len(b) && b[n] != 0 {
		n++
	}
	return string(b[:n])
}

func parseWatts(s string) float32 {
	var pkg, any float32
	for _, m := range reWatts.FindAllStringSubmatch(s, -1) {
		f, _ := strconv.ParseFloat(m[2], 32)
		if f <= 0 || f > 600 {
			continue
		}
		if m[1] == "PCPUPKG" {
			pkg = float32(f)
		} else {
			any = float32(f)
		}
	}
	if pkg > 0 {
		return pkg
	}
	return any
}

func parseAida(s string) float32 {
	best := map[string]float32{}
	for _, m := range reTemp.FindAllStringSubmatch(s, -1) {
		f, _ := strconv.ParseFloat(m[2], 32)
		best[m[1]] = float32(f)
	}
	for _, k := range []string{"TCPUDIO", "TCPUPKG", "TCPU"} {
		if v := best[k]; v > 0 {
			return v
		}
	}
	return 0
}

// ---- drivers ----

type driverMod struct {
	base, end uint64
	name      string
}

func (t *procTable) drivers() ([]driverMod, error) {
	b := make([]byte, 1<<20)
	var n uint32
	r, _, _ := pNtQuery.Call(11, uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)), uintptr(unsafe.Pointer(&n)))
	if r != 0 {
		return nil, fmt.Errorf("driver list: 0x%x", uint32(r))
	}
	cnt := int(decode.Le.Uint32(b))
	var out []driverMod
	for i := 0; i < cnt; i++ {
		o := 8 + i*296
		if o+296 > len(b) {
			break
		}
		base := decode.Le.Uint64(b[o+16:])
		off := int(decode.Le.Uint16(b[o+38:]))
		nm := b[o+40 : o+296]
		if off < len(nm) {
			nm = nm[off:]
		}
		e := 0
		for e < len(nm) && nm[e] != 0 {
			e++
		}
		if base != 0 {
			out = append(out, driverMod{base, base + uint64(decode.Le.Uint32(b[o+24:])), string(nm[:e])})
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("Windows hid the driver addresses")
	}
	return out, nil
}

func pcInfo() model.PCInfo {
	k := `HARDWARE\DESCRIPTION\System\CentralProcessor\0`
	cv := `SOFTWARE\Microsoft\Windows NT\CurrentVersion`
	p := model.PCInfo{Name: regGet(syscall.HKEY_LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Control\ComputerName\ActiveComputerName`, "ComputerName"),
		CPU: strings.TrimSpace(regGet(syscall.HKEY_LOCAL_MACHINE, k, "ProcessorNameString")), Cores: runtime.NumCPU(), Admin: isAdmin()}
	build, _ := strconv.Atoi(regGet(syscall.HKEY_LOCAL_MACHINE, cv, "CurrentBuild"))
	p.OS = "Windows 10"
	if build >= 22000 {
		p.OS = "Windows 11"
	}
	p.OS += " " + regGet(syscall.HKEY_LOCAL_MACHINE, cv, "DisplayVersion") + " (" + strconv.Itoa(build) + ")"
	var s sysSnap
	readMemory(&s)
	p.RAM = int(math.Round(float64(s.memTot) / 1024))
	up, _, _ := pTick64.Call()
	p.Boot = time.Now().UnixMilli() - int64(up)
	return p
}
