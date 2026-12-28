//go:build windows

package record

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
	"lookylook/internal/win"
)

// ---- Windows performance counters ----

var (
	pPdhOpen    = win.Pdh.NewProc("PdhOpenQueryW")
	pPdhAdd     = win.Pdh.NewProc("PdhAddEnglishCounterW")
	pPdhCollect = win.Pdh.NewProc("PdhCollectQueryData")
	pPdhArray   = win.Pdh.NewProc("PdhGetFormattedCounterArrayW")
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
	if r, _, _ := pPdhAdd.Call(c.q, win.At(win.UTF16(path)), 0, uintptr(unsafe.Pointer(&h))); r != 0 {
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
			fn(win.Wstr(uintptr(decode.Le.Uint64(c.buf[o:])), 400), math.Float64frombits(decode.Le.Uint64(c.buf[o+16:])))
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

func readNvml(n *win.Nvml, g *gpuSnap) {
	var v uint32
	if r, _, _ := n.Temp.Call(n.Dev, 0, uintptr(unsafe.Pointer(&v))); r == 0 {
		g.t = float32(v)
	}
	if r, _, _ := n.Power.Call(n.Dev, uintptr(unsafe.Pointer(&v))); r == 0 {
		g.w = float32(v) / 1000
	}
	if r, _, _ := n.Clock.Call(n.Dev, 0, uintptr(unsafe.Pointer(&v))); r == 0 {
		g.mhz = float32(v)
	}
	var m [3]uint64
	if r, _, _ := n.Mem.Call(n.Dev, uintptr(unsafe.Pointer(&m[0]))); r == 0 {
		g.memTot, g.mem = float32(m[0]/1048576), float32(m[2]/1048576)
	}
	if n.Thr.Find() == nil {
		var t uint64
		if r, _, _ := n.Thr.Call(n.Dev, uintptr(unsafe.Pointer(&t))); r == 0 {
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
	if r, _, _ := win.ProcPerfInfo.Call(uintptr(unsafe.Pointer(&b[0])), 104); r == 0 {
		return
	}
	pg := float64(decode.Le.Uint64(b[80:])) / 1048576
	f := func(o int) float32 { return float32(float64(decode.Le.Uint64(b[o:])) * pg) }
	s.com, s.comTot, s.memTot = f(8), f(16), f(32)
	s.mem = s.memTot - f(40)
}

var pIfTable = win.Iphlp.NewProc("GetIfTable2")
var pFreeMib = win.Iphlp.NewProc("FreeMibTable")

type adapters struct {
	last map[uint32][2]uint64
	at   int64
}

// read adds up the real network ports. Virtual ones would count traffic twice.
func (a *adapters) read(s *sysSnap) error {
	var tab uintptr
	if r, _, _ := pIfTable.Call(uintptr(unsafe.Pointer(&tab))); r != 0 {
		return win.WinErr("GetIfTable2", r)
	}
	defer pFreeMib.Call(tab)
	now := win.Qpc()
	dt := float64(now-a.at) / float64(win.Qpf)
	cur := map[uint32][2]uint64{}
	n := int(win.Rd32(tab))
	for i := 0; i < n && i < 2000; i++ {
		r := tab + 8 + uintptr(i)*1352
		if *(*uint8)(win.Ptr(r + 1152))&1 == 0 || win.Rd32(r+1156) != 1 {
			continue
		}
		ix := win.Rd32(r + 8)
		v := [2]uint64{win.Rd64(r + 1208), win.Rd64(r + 1280)}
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
	h, _, _ := win.ProcForeground.Call()
	if h == 0 {
		return 0, false
	}
	win.ProcWindowPid.Call(h, uintptr(unsafe.Pointer(&pid)))
	r, _, _ := win.ProcIsHung.Call(h)
	return pid, r != 0
}

// ---- where the internet is ----

var pAdapterAddrs = win.ArpDLL.NewProc("GetAdaptersAddresses")

type netInfo struct {
	gateway netip.Addr
	local   map[netip.Addr]bool
	dns     []string
	name    string
	wifi    bool
}

func readNetInfo() (*netInfo, error) {
	n := uint32(64 << 10)
	var b []byte
	for try := 0; ; try++ {
		b = win.Alloc(int(n))
		r, _, _ := pAdapterAddrs.Call(0, 0x80, 0, win.Addr(b), uintptr(unsafe.Pointer(&n)))
		if r == 0 {
			break
		}
		if r == 111 && try < 4 {
			n += 32 << 10
			continue
		}
		return nil, win.WinErr("GetAdaptersAddresses", r)
	}
	out := &netInfo{local: map[netip.Addr]bool{}}
	best := uint32(math.MaxUint32)
	for a := win.Addr(b); a != 0; a = uintptr(win.Rd64(a + 8)) {
		for u := uintptr(win.Rd64(a + 24)); u != 0; u = uintptr(win.Rd64(u + 8)) {
			if ip := win.SockAddr(u + 16); ip.IsValid() {
				out.local[ip] = true
			}
		}
		if win.Rd32(a+104) != 1 {
			continue
		}
		for g := uintptr(win.Rd64(a + 208)); g != 0; g = uintptr(win.Rd64(g + 8)) {
			ip := win.SockAddr(g + 16)
			if m := win.Rd32(a + 216); ip.Is4() && ip != netip.AddrFrom4([4]byte{}) && m < best {
				best = m
				out.gateway, out.name, out.wifi = ip, win.Wstr(uintptr(win.Rd64(a+72)), 200), win.Rd32(a+100) == 71
				out.dns = nil
				for d := uintptr(win.Rd64(a + 48)); d != 0; d = uintptr(win.Rd64(d + 8)) {
					if ip := win.SockAddr(d + 16); ip.IsValid() {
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

// firstBox finds what comes right after the router on the way out, and keeps
// it only if it answers pings when all is well. Many don't.
func firstBox(h uintptr, to netip.Addr, router netip.Addr) netip.Addr {
	_, st, box := win.Echo(h, to, 900, 2)
	if st != win.TtlExpired || !box.IsValid() || box.IsUnspecified() || box == router || box == to {
		return netip.Addr{}
	}
	for i := 0; i < 3; i++ {
		if win.PingFor(h, box, 900) < 0 {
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
	th, _, _ := win.ProcCurThread.Call()
	win.ProcThreadPrio.Call(th, 15)
	h, _, _ := win.ProcCreateTimerEx.Call(0, 0, 2, 0x1F0003)
	if h == 0 {
		h, _, _ = win.ProcCreateTimerEx.Call(0, 0, 0, 0x1F0003)
	}
	if h == 0 {
		return fmt.Errorf("no timer available")
	}
	defer win.CloseHandle(h)
	last, lastU := win.Qpc(), win.Unbiased()
	due := int64(-100_000)
	for {
		select {
		case <-stop:
			return nil
		default:
		}
		win.ProcSetTimer.Call(h, uintptr(unsafe.Pointer(&due)), 0, 0, 0, 0)
		win.ProcWait.Call(h, 1000)
		q, u := win.Qpc(), win.Unbiased()
		el := float64(q-last) / float64(win.Qpf) * 1000
		awake := float64(u-lastU) / 10_000
		if over := math.Min(el, awake) - 10; over > 60 && el-awake < 500 {
			report(int64(clock(q)), float32(over))
		}
		last, lastU = q, u
	}
}

// ---- open connections ----

var (
	pTcpTable = win.Iphlp.NewProc("GetExtendedTcpTable")
	pSetStats = win.Iphlp.NewProc("SetPerTcpConnectionEStats")
	pGetStats = win.Iphlp.NewProc("GetPerTcpConnectionEStats")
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
			return out, win.WinErr("GetExtendedTcpTable", r)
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
	h, _, _ := win.ProcOpenMap.Call(4, 0, win.At(win.UTF16("AIDA64_SensorValues")))
	if h == 0 {
		return 0, 0, false
	}
	defer win.CloseHandle(h)
	v, _, _ := win.ProcMapView.Call(h, 4, 0, 0, 0)
	if v == 0 {
		return 0, 0, false
	}
	defer win.ProcUnmap.Call(v)
	var mbi [48]byte
	win.ProcVirtualQuery.Call(v, uintptr(unsafe.Pointer(&mbi[0])), 48)
	size := int(decode.Le.Uint64(mbi[24:]))
	if size <= 0 || size > 1<<20 {
		size = 4096
	}
	s := aidaText(unsafe.Slice((*byte)(win.Ptr(v)), size))
	return parseAida(s), parseWatts(s), true
}

// readCoreTemp asks Core Temp, a small free program that shares what it reads.
func readCoreTemp() (temp, watts float32) {
	h, _, _ := win.ProcOpenMap.Call(4, 0, win.At(win.UTF16("CoreTempMappingObjectEx")))
	if h == 0 {
		return 0, 0
	}
	defer win.CloseHandle(h)
	v, _, _ := win.ProcMapView.Call(h, 4, 0, 0, decode.CoreTempSize)
	if v == 0 {
		return 0, 0
	}
	defer win.ProcUnmap.Call(v)
	return decode.CoreTemp(unsafe.Slice((*byte)(win.Ptr(v)), decode.CoreTempSize))
}

// aidaText reads the shared block. One AIDA64 release wrote it in two-byte characters.
func aidaText(b []byte) string {
	if len(b) > 3 && b[0] != 0 && b[1] == 0 && b[2] != 0 {
		n := 0
		for n+1 < len(b) && (b[n] != 0 || b[n+1] != 0) {
			n += 2
		}
		return win.FromUTF16(b[:n])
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
	r, _, _ := win.ProcNtQuery.Call(11, uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)), uintptr(unsafe.Pointer(&n)))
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
	p := model.PCInfo{Name: win.RegGet(syscall.HKEY_LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Control\ComputerName\ActiveComputerName`, "ComputerName"),
		CPU: strings.TrimSpace(win.RegGet(syscall.HKEY_LOCAL_MACHINE, k, "ProcessorNameString")), Cores: runtime.NumCPU(), Admin: win.IsAdmin()}
	build, _ := strconv.Atoi(win.RegGet(syscall.HKEY_LOCAL_MACHINE, cv, "CurrentBuild"))
	p.OS = "Windows 10"
	if build >= 22000 {
		p.OS = "Windows 11"
	}
	p.OS += " " + win.RegGet(syscall.HKEY_LOCAL_MACHINE, cv, "DisplayVersion") + " (" + strconv.Itoa(build) + ")"
	var s sysSnap
	readMemory(&s)
	p.RAM = int(math.Round(float64(s.memTot) / 1024))
	up, _, _ := win.ProcTick64.Call()
	p.Boot = time.Now().UnixMilli() - int64(up)
	return p
}
