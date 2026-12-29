//go:build windows

package record

import (
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"lookylook/internal/decode"
	"lookylook/internal/flags"
	"lookylook/internal/model"
	"lookylook/internal/win"
)

type proc struct {
	pid, ppid uint32
	created   uint64
	exe, path string
	cmd       string
	app       string
	cpu       uint64 // 100 ns
	hf        uint32
	rd, wr    uint64
	ws        uint64
	seen      int64
	gone      int64
	fresh     bool
}

type procTable struct {
	mu     sync.RWMutex
	m      map[uint32]*proc
	tids   []uint32 // thread id / 4 -> pid
	svc    map[uint32][]svcName
	buf    []byte
	last   int64
	cores  []coreTimes
	ncpu   int
	first  bool
	rec    *Recorder
	toSign chan string
	self   string // where this program is, and its id
	own    string
}

type svcName struct{ short, long string }

type coreTimes struct{ idle, kernel, user, dpc, intr int64 }

func newProcTable(r *Recorder) *procTable {
	self, _ := os.Executable()
	return &procTable{self: self, own: model.HashID(self), m: map[uint32]*proc{}, svc: map[uint32][]svcName{}, buf: make([]byte, 2<<20), tids: make([]uint32, 1<<16), ncpu: runtime.NumCPU(), first: true, rec: r,
		toSign: make(chan string, 4096)}
}

func (t *procTable) appOf(pid uint32) string {
	t.mu.RLock()
	defer t.mu.RUnlock()
	if p := t.m[pid]; p != nil {
		return p.app
	}
	return ""
}

func (t *procTable) pidOfThread(tid uint32) uint32 {
	t.mu.RLock()
	defer t.mu.RUnlock()
	if i := int(tid / 4); i < len(t.tids) {
		return t.tids[i]
	}
	return 0
}

func (t *procTable) query(class uintptr) ([]byte, error) {
	for {
		var n uint32
		r, _, _ := win.ProcNtQuery.Call(class, uintptr(unsafe.Pointer(&t.buf[0])), uintptr(len(t.buf)), uintptr(unsafe.Pointer(&n)))
		if uint32(r) == 0xC0000004 { // too small
			t.buf = make([]byte, max(len(t.buf)*2, int(n)+256<<10))
			continue
		}
		if r != 0 {
			return nil, fmt.Errorf("NtQuerySystemInformation %d: 0x%x", class, uint32(r))
		}
		if int(n) > len(t.buf) || n == 0 {
			n = uint32(len(t.buf))
		}
		return t.buf[:n], nil
	}
}

func (t *procTable) sampleCores() []coreTimes {
	b := make([]byte, 48*256)
	var n uint32
	r, _, _ := win.ProcNtQuery.Call(8, uintptr(unsafe.Pointer(&b[0])), uintptr(48*t.ncpu), uintptr(unsafe.Pointer(&n)))
	if r != 0 {
		return nil
	}
	var out []coreTimes
	for o := 0; o+40 <= int(n); o += 48 {
		q := func(i int) int64 { return int64(decode.Le.Uint64(b[o+i:])) }
		out = append(out, coreTimes{q(0), q(8), q(16), q(24), q(32)})
	}
	return out
}

// Sample reads every process once and reports the change since last time.
func (t *procTable) Sample(nowMs int64) error {
	b, err := t.query(5)
	if err != nil {
		return err
	}
	q := win.Qpc()
	cores := t.sampleCores()
	dt := float64(q-t.last) / float64(win.Qpf)
	firstEver := t.first
	t.first = false
	t.last = q

	quart := quarter{ms: nowMs, dt: dt}
	if t.cores != nil && len(cores) == len(t.cores) {
		var idle, total, drv float64
		for i, c := range cores {
			p := t.cores[i]
			tot := float64(c.kernel - p.kernel + c.user - p.user)
			id := float64(c.idle - p.idle)
			if tot <= 0 {
				quart.cores = append(quart.cores, 0)
				continue
			}
			quart.cores = append(quart.cores, model.Clampf(float32((tot-id)/tot*100), 0, 100))
			idle += id
			total += tot
			drv += float64(c.dpc - p.dpc + c.intr - p.intr)
		}
		if total > 0 {
			quart.cpu = model.Clampf(float32((total-idle)/total*100), 0, 100)
			quart.dpc = model.Clampf(float32(drv/total*100), 0, 100)
		}
	}
	t.cores = cores

	var born []*proc
	t.mu.Lock()
	base := uintptr(unsafe.Pointer(&b[0]))
	end := base + uintptr(len(b))
	for o := 0; o+0x100 <= len(b); {
		e := b[o:]
		next := decode.Le.Uint32(e)
		nth := int(decode.Le.Uint32(e[4:]))
		pid := uint32(decode.Le.Uint64(e[0x50:]))
		if pid != 0 {
			created := decode.Le.Uint64(e[0x20:])
			p := t.m[pid]
			if p == nil || p.created != created {
				p = &proc{pid: pid, ppid: uint32(decode.Le.Uint64(e[0x58:])), created: created, fresh: !firstEver}
				nl := int(decode.Le.Uint16(e[0x38:]))
				np := uintptr(decode.Le.Uint64(e[0x40:]))
				if np >= base && np+uintptr(nl) <= end && nl > 0 {
					p.exe = syscall.UTF16ToString(unsafe.Slice((*uint16)(win.Ptr(np)), nl/2))
				} else if pid == 4 {
					p.exe = "System"
				}
				t.m[pid] = p
				born = append(born, p)
			}
			cpu := decode.Le.Uint64(e[0x28:]) + decode.Le.Uint64(e[0x30:])
			hf := decode.Le.Uint32(e[0x10:])
			rd, wr := decode.Le.Uint64(e[0xE8:]), decode.Le.Uint64(e[0xF0:])
			ws := decode.Le.Uint64(e[0x08:])
			if ws == 0 {
				ws = decode.Le.Uint64(e[0x90:])
			}
			d := procDelta{pid: pid, app: p.app, mem: float32(float64(ws) / 1048576), started: p.fresh}
			if p.seen != 0 || p.fresh {
				if dt > 0 && cpu >= p.cpu {
					d.cpu = float32(float64(cpu-p.cpu) / 1e7 / dt / float64(t.ncpu) * 100)
				}
				d.hf = hf - p.hf
				d.rd, d.wr = float64(rd-min(rd, p.rd)), float64(wr-min(wr, p.wr))
			}
			p.cpu, p.hf, p.rd, p.wr, p.ws, p.seen, p.fresh = cpu, hf, rd, wr, ws, nowMs, false
			quart.procs = append(quart.procs, d)
			for i := 0; i < nth; i++ {
				to := 0x100 + i*0x50
				if o+to+0x50 > len(b) {
					break
				}
				tid := uint32(decode.Le.Uint64(e[to+0x30:]))
				ix := int(tid / 4)
				if ix >= len(t.tids) {
					if ix > 1<<22 {
						continue
					}
					t.tids = append(t.tids, make([]uint32, ix+1024-len(t.tids))...)
				}
				t.tids[ix] = pid
			}
		}
		if next == 0 {
			break
		}
		o += int(next)
	}
	for pid, p := range t.m {
		if p.seen != nowMs {
			if p.gone == 0 {
				p.gone = nowMs
			} else if nowMs-p.gone > 60_000 {
				delete(t.m, pid)
			}
		}
	}
	t.mu.Unlock()

	sort.Slice(born, func(i, j int) bool { return born[i].created < born[j].created }) // the one that started another comes first
	for _, p := range born {
		t.identify(p)
	}
	t.family(born)
	if len(born) > 0 {
		t.mu.RLock()
		for i := range quart.procs {
			if quart.procs[i].app == "" {
				if p := t.m[quart.procs[i].pid]; p != nil {
					quart.procs[i].app = p.app
				}
			}
		}
		t.mu.RUnlock()
	}
	if !firstEver && dt > 0 {
		t.rec.agg.Quarter(quart)
	}
	return nil
}

func imagePath(pid uint32) string {
	h, _, _ := win.ProcOpenProcess.Call(0x1000, 0, uintptr(pid))
	if h == 0 {
		return ""
	}
	defer win.CloseHandle(h)
	b := make([]uint16, 1024)
	n := uint32(len(b))
	if r, _, _ := win.ProcImageName.Call(h, 0, uintptr(unsafe.Pointer(&b[0])), uintptr(unsafe.Pointer(&n))); r == 0 {
		return ""
	}
	return syscall.UTF16ToString(b[:n])
}

var perUser = regexp.MustCompile(`_[0-9a-f]{4,8}$`)

// friendly names for things that describe themselves badly
var plainNames = map[string]string{
	"system": "Windows kernel and drivers", "registry": "Windows registry", "memory compression": "Compressed memory", "memcompression": "Compressed memory",
	"secure system": "Windows security core", "msmpeng.exe": "Microsoft Defender Antivirus", "mpdefendercoreservice.exe": "Microsoft Defender core",
	"nissrv.exe": "Microsoft Defender network check", "dwm.exe": "Desktop Window Manager", "csrss.exe": "Windows session core",
	"lsass.exe": "Windows sign-in", "services.exe": "Windows service manager", "wininit.exe": "Windows startup", "winlogon.exe": "Windows sign-in screen",
	"tiworker.exe": "Windows Update installer", "trustedinstaller.exe": "Windows Update installer", "searchindexer.exe": "Windows Search indexing",
	"searchprotocolhost.exe": "Windows Search indexing", "searchfilterhost.exe": "Windows Search indexing", "audiodg.exe": "Windows audio",
	"wmiprvse.exe": "Windows system queries (WMI)", "compattelrunner.exe": "Windows compatibility check", "ntoskrnl.exe": "Windows kernel and drivers",
	"conhost.exe": "Console window", "backgroundtaskhost.exe": "A Windows app's background task", "runtimebroker.exe": "Windows app permissions", "lookylook.exe": "LookyLook", "blackbox.exe": "Blackbox",
}

// family notes who started each new program, and since when it has been running.
func (t *procTable) family(born []*proc) {
	type link struct {
		app, by string
		began   int64
	}
	var ls []link
	t.mu.RLock()
	for _, p := range born {
		l := link{app: p.app, began: int64(p.created/10000) - 11644473600000}
		if q := t.m[p.ppid]; q != nil && q.created <= p.created {
			l.by = q.app
		}
		for _, o := range t.m { // the oldest copy still running counts
			if o != p && o.app == p.app && o.gone == 0 && o.created < p.created {
				l.began = int64(o.created/10000) - 11644473600000
				if q := t.m[o.ppid]; q != nil && q.created <= o.created && q.app != o.app {
					l.by = q.app
				}
			}
		}
		if p.created != 0 && p.app != "" {
			ls = append(ls, l)
		}
	}
	t.mu.RUnlock()
	for _, l := range ls {
		t.rec.hub.Launch(l.app, l.by, l.began)
	}
}

// startedBy is the program that started p, while that one is still known.
func (t *procTable) startedBy(p *proc) string {
	t.mu.RLock()
	defer t.mu.RUnlock()
	if q := t.m[p.ppid]; q != nil && q.created <= p.created {
		return q.app
	}
	return ""
}

func (t *procTable) identify(p *proc) {
	path := imagePath(p.pid)
	t.mu.RLock()
	svcs := t.svc[p.pid]
	t.mu.RUnlock()
	if p.pid == 4 {
		p.exe = "System"
	}
	exe := p.exe
	if exe == "" && path != "" {
		exe = filepath.Base(path)
	}
	if exe == "" {
		exe = "Unknown"
	}
	low := strings.ToLower(exe)
	if movedAside(path, t.self) || flags.LeftByUpdate(path) { // our window, still open from before an update, or the copy that watches over one
		path = t.self
	}
	if low == "msedgewebview2.exe" && t.startedBy(p) == t.own { // these draw our window and nothing else
		t.mu.Lock()
		p.path, p.exe, p.app = path, exe, t.own
		t.mu.Unlock()
		return
	}
	inf := model.AppInfo{Exe: exe, Path: path, First: time.Now().UnixMilli(), Kind: "app"}
	key := path
	if key == "" {
		key = low
	}
	switch {
	case low == "svchost.exe" && len(svcs) > 0:
		var sh []string
		for _, s := range svcs {
			sh = append(sh, perUser.ReplaceAllString(s.short, ""))
		}
		sort.Strings(sh)
		inf.Svc = strings.Join(sh, ", ")
		key += "|" + inf.Svc
		inf.Kind = "service"
		inf.Name = perUser.ReplaceAllString(svcs[0].long, "")
		if len(svcs) > 1 {
			inf.Name = fmt.Sprintf("%s and %d more", inf.Name, len(svcs)-1)
		}
	case low == "svchost.exe":
		inf.Name, inf.Kind = "Windows service", "service"
	default:
		inf.Name = plainNames[low]
		if job := hosts[low]; job != "" {
			if full := packageOf(p.pid); full != "" {
				inf.Name = packageTitle(full) + ", " + job
				key += "|" + packageFamily(full)
			}
		}
		if inf.Name == "" {
			inf.Name = t.rec.describe(path)
		}
		if inf.Name == "" {
			inf.Name = strings.TrimSuffix(strings.TrimSuffix(exe, ".exe"), ".EXE")
		}
		if path == "" || strings.HasPrefix(strings.ToLower(path), strings.ToLower(win.WindowsDir())+`\`) {
			inf.Kind = "windows"
		}
	}
	inf.ID = model.HashID(key)
	inf.Icon = path != ""
	if low != "svchost.exe" {
		inf.Co, inf.Prod, inf.Ver = t.rec.about(path)
	}
	t.mu.Lock()
	p.path, p.exe, p.app = path, exe, inf.ID
	t.mu.Unlock()
	t.rec.hub.PutApp(inf)
	if path != "" {
		select {
		case t.toSign <- inf.ID:
		default:
		}
	}
}

var pEnumServices = win.Advapi32.NewProc("EnumServicesStatusExW")
var pOpenSCM = win.Advapi32.NewProc("OpenSCManagerW")
var pCloseSvc = win.Advapi32.NewProc("CloseServiceHandle")

// Services learns which Windows services live inside which process.
func (t *procTable) Services() error {
	h, _, e := pOpenSCM.Call(0, 0, 4)
	if h == 0 {
		return fmt.Errorf("services: %v", e)
	}
	defer pCloseSvc.Call(h)
	buf := make([]byte, 256<<10)
	m := map[uint32][]svcName{}
	var resume uint32
	for {
		var need, count uint32
		r, _, e := pEnumServices.Call(h, 0, 0x30, 1, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), uintptr(unsafe.Pointer(&need)), uintptr(unsafe.Pointer(&count)), uintptr(unsafe.Pointer(&resume)), 0)
		for i := 0; i < int(count); i++ {
			o := i * 56
			pid := decode.Le.Uint32(buf[o+44:])
			if pid != 0 {
				m[pid] = append(m[pid], svcName{win.Wstr(uintptr(decode.Le.Uint64(buf[o:])), 300), win.Wstr(uintptr(decode.Le.Uint64(buf[o+8:])), 300)})
			}
		}
		if r != 0 {
			break
		}
		if e != syscall.Errno(234) || count == 0 {
			return fmt.Errorf("services: %v", e)
		}
	}
	t.mu.Lock()
	old := t.svc
	t.svc = m
	var redo []*proc
	for pid, s := range m {
		if p := t.m[pid]; p != nil && strings.EqualFold(p.exe, "svchost.exe") && fmt.Sprint(old[pid]) != fmt.Sprint(s) {
			redo = append(redo, p)
		}
	}
	t.mu.Unlock()
	for _, p := range redo {
		t.identify(p)
	}
	return nil
}

func (t *procTable) get(pid uint32) (proc, bool) {
	t.mu.RLock()
	defer t.mu.RUnlock()
	if p := t.m[pid]; p != nil {
		return *p, true
	}
	return proc{}, false
}

// ---- names for addresses, learned from the lookups this PC already makes ----

type hostBook struct {
	mu sync.RWMutex
	m  map[netip.Addr]string
}

func (h *hostBook) put(name string, ips []netip.Addr) {
	h.mu.Lock()
	if len(h.m) > 20000 {
		h.m = map[netip.Addr]string{}
	}
	for _, a := range ips {
		h.m[a] = name
	}
	h.mu.Unlock()
}

func (h *hostBook) get(a netip.Addr) string {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.m[a]
}
