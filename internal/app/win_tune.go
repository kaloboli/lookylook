//go:build windows

package app

import (
	"encoding/hex"
	"errors"
	"fmt"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"lookylook/internal/decode"
	"lookylook/internal/home"
	"lookylook/internal/model"
	"lookylook/internal/win"
)

var (
	pEnumDisplays = win.User32.NewProc("EnumDisplayDevicesW")
	pEnumModes    = win.User32.NewProc("EnumDisplaySettingsExW")
	powrprof      = win.Dll("powrprof.dll")
	pPlanGet      = powrprof.NewProc("PowerGetActiveScheme")
	pPlanSet      = powrprof.NewProc("PowerSetActiveScheme")
	pPlanName     = powrprof.NewProc("PowerReadFriendlyName")
	pPowerStatus  = win.Kernel32.NewProc("GetSystemPowerStatus")
	pDriveType    = win.Kernel32.NewProc("GetDriveTypeW")
	pDrives       = win.Kernel32.NewProc("GetLogicalDrives")
	pDiskFree     = win.Kernel32.NewProc("GetDiskFreeSpaceExW")
	wlanapi       = win.Dll("wlanapi.dll")
	pWlanOpen     = wlanapi.NewProc("WlanOpenHandle")
	pWlanClose    = wlanapi.NewProc("WlanCloseHandle")
	pWlanList     = wlanapi.NewProc("WlanEnumInterfaces")
	pWlanAsk      = wlanapi.NewProc("WlanQueryInterface")
	pWlanBss      = wlanapi.NewProc("WlanGetNetworkBssList")
	pPlanRead     = powrprof.NewProc("PowerReadACValueIndex")
	pPlanWrite    = powrprof.NewProc("PowerWriteACValueIndex")
	linkDLL       = win.Dll("link:cfgmgr32.dll")
	pDevLocate    = linkDLL.NewProc("CM_Locate_DevNodeW")
	pDevParent    = linkDLL.NewProc("CM_Get_Parent")
	pDevNodeProp  = linkDLL.NewProc("CM_Get_DevNode_PropertyW")
	gPci          = win.NewGuid(0x3ab22e31, 0x8264, 0x4b4e, [8]byte{0x9a, 0xf5, 0xa8, 0xd2, 0xd8, 0xe3, 0x3e, 0x62})
	pWlanFree     = wlanapi.NewProc("WlanFreeMemory")
	pRegCreate    = win.Advapi32.NewProc("RegCreateKeyExW")
	pRegSet       = win.Advapi32.NewProc("RegSetValueExW")
	pRegDrop      = win.Advapi32.NewProc("RegDeleteValueW")
)

type winTune struct {
	hw   func() (*Hardware, error)
	link func() (*home.NetLink, error)
	air  atomic.Bool
}

func (w *winTune) Listen(on bool) { w.air.Store(on) }

func tuneIO(hw func() (*Hardware, error)) TuneIO {
	return &winTune{hw: hw, link: (&home.WinNet{}).Link}
}

// A regSpot is where Windows keeps one setting.
type regSpot struct {
	user bool // the signed-in person's own settings
	path string
	name string
	want string // the value that is suggested; numbers are stored as numbers
}

const (
	planBalanced = "381b4222-f694-41f0-9685-ff5bb260df2e"
	planSaver    = "a1841308-3541-4fab-bc81-f71556f20b4a"
	adapterClass = `SYSTEM\CurrentControlSet\Control\Class\{4d36e972-e325-11ce-bfc1-08002be10318}`
	gamePrefs    = "DirectXUserGlobalSettings"
	windowedKey  = "SwapEffectUpgradeEnable"
)

var tuneSpots = map[string]regSpot{
	"sched":    {false, `SYSTEM\CurrentControlSet\Control\GraphicsDrivers`, "HwSchMode", "2"},
	"replay":   {true, `Software\Microsoft\Windows\CurrentVersion\GameDVR`, "HistoricalCaptureEnabled", "0"},
	"mode":     {true, `Software\Microsoft\GameBar`, "AutoGameModeEnabled", "1"},
	"windowed": {true, `Software\Microsoft\DirectX\UserGpuPreferences`, gamePrefs, windowedKey + "=1;"},
	"trim":     {false, `SYSTEM\CurrentControlSet\Control\FileSystem`, "DisableDeleteNotification", "0"},
}

// userHive is where the settings of the person at the desktop live. LookyLook
// runs with administrator rights, which can belong to someone else.
func userHive() (syscall.Handle, string) {
	hw, _, _ := win.ProcShellWindow.Call()
	var pid uint32
	if hw != 0 {
		win.ProcWindowPid.Call(hw, uintptr(unsafe.Pointer(&pid)))
	}
	if pid == 0 {
		return syscall.HKEY_CURRENT_USER, ""
	}
	p, err := syscall.OpenProcess(0x1000, false, pid)
	if err != nil {
		return syscall.HKEY_CURRENT_USER, ""
	}
	defer syscall.CloseHandle(p)
	var t syscall.Token
	if syscall.OpenProcessToken(p, syscall.TOKEN_QUERY, &t) != nil {
		return syscall.HKEY_CURRENT_USER, ""
	}
	defer t.Close()
	u, err := t.GetTokenUser()
	if err != nil {
		return syscall.HKEY_CURRENT_USER, ""
	}
	sid, err := u.User.Sid.String()
	if err != nil {
		return syscall.HKEY_CURRENT_USER, ""
	}
	if k := win.OpenKey(syscall.HKEY_USERS, sid, false); k != 0 {
		syscall.RegCloseKey(k)
		return syscall.HKEY_USERS, sid + `\`
	}
	return syscall.HKEY_CURRENT_USER, ""
}

func (s regSpot) at() (syscall.Handle, string) {
	if !s.user {
		return syscall.HKEY_LOCAL_MACHINE, s.path
	}
	root, pre := userHive()
	return root, pre + s.path
}

func (s regSpot) read() string {
	root, path := s.at()
	return win.RegGet(root, path, s.name)
}

// has says whether the value exists at all, which an empty one also does.
func (s regSpot) has() bool {
	root, path := s.at()
	k := win.OpenKey(root, path, false)
	if k == 0 {
		return false
	}
	defer syscall.RegCloseKey(k)
	return syscall.RegQueryValueEx(k, win.UTF16(s.name), nil, nil, nil, nil) == nil
}

func (s regSpot) write(v string) error {
	root, path := s.at()
	var k syscall.Handle
	if r, _, _ := pRegCreate.Call(uintptr(root), win.At(win.UTF16(path)), 0, 0, 0, 0x20006|0x100, 0, uintptr(unsafe.Pointer(&k)), 0); r != 0 {
		return fmt.Errorf("Windows didn't allow the change (%d)", r)
	}
	defer syscall.RegCloseKey(k)
	var r uintptr
	if n, err := strconv.ParseUint(v, 10, 32); err == nil && s.name != gamePrefs {
		d := uint32(n)
		r, _, _ = pRegSet.Call(uintptr(k), win.At(win.UTF16(s.name)), 0, syscall.REG_DWORD, uintptr(unsafe.Pointer(&d)), 4)
	} else {
		b, _ := syscall.UTF16FromString(v)
		r, _, _ = pRegSet.Call(uintptr(k), win.At(win.UTF16(s.name)), 0, syscall.REG_SZ, uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)*2))
	}
	if r != 0 {
		return fmt.Errorf("Windows didn't allow the change (%d)", r)
	}
	return nil
}

func (s regSpot) drop() error {
	root, path := s.at()
	var k syscall.Handle
	if r, _, _ := pRegCreate.Call(uintptr(root), win.At(win.UTF16(path)), 0, 0, 0, 0x20006|0x100, 0, uintptr(unsafe.Pointer(&k)), 0); r != 0 {
		return fmt.Errorf("Windows didn't allow the change (%d)", r)
	}
	defer syscall.RegCloseKey(k)
	if r, _, _ := pRegDrop.Call(uintptr(k), win.At(win.UTF16(s.name))); r != 0 && r != 2 {
		return fmt.Errorf("Windows didn't allow the change (%d)", r)
	}
	return nil
}

// A planSpot is one number in a power plan, for when the PC is plugged in.
type planSpot struct{ group, name string }

var (
	spotAspm = planSpot{"501a4d13-42af-4429-9fd1-a8218c268e20", "ee12f906-d277-404b-b6da-e5fa1a576df5"}
	spotNvme = planSpot{"0012ee47-9041-4b5d-9b77-535fba8b1442", "fc95af4d-40e7-4b6d-835a-56d131dbc80e"}
	spotWifi = planSpot{"19cbb8fa-5279-450e-9fac-8a3d5fedd0c1", "12bbebe6-58d6-4636-95bb-3217ef867c1a"}

	// what each suggestion sets to nought
	planSpots = map[string][]planSpot{"ssdawake": {spotAspm, spotNvme}, "wsave": {spotWifi}}
)

func (s planSpot) guids(plan string) (p, g, n [16]byte, ok bool) {
	var a, b, c bool
	p, a = planGUID(plan)
	g, b = planGUID(s.group)
	n, c = planGUID(s.name)
	return p, g, n, a && b && c
}

// read gives -1 when this PC doesn't have the setting.
func (s planSpot) read(plan string) int {
	p, g, n, ok := s.guids(plan)
	if !ok || pPlanRead.Find() != nil {
		return -1
	}
	var v uint32
	if r, _, _ := pPlanRead.Call(0, uintptr(unsafe.Pointer(&p[0])), uintptr(unsafe.Pointer(&g[0])), uintptr(unsafe.Pointer(&n[0])), uintptr(unsafe.Pointer(&v))); r != 0 || v > 1<<20 {
		return -1
	}
	return int(v)
}

func (s planSpot) write(plan string, v int) error {
	p, g, n, ok := s.guids(plan)
	if !ok || pPlanWrite.Find() != nil {
		return errors.New("This plan isn't known")
	}
	if r, _, _ := pPlanWrite.Call(0, uintptr(unsafe.Pointer(&p[0])), uintptr(unsafe.Pointer(&g[0])), uintptr(unsafe.Pointer(&n[0])), uintptr(v)); r != 0 {
		return fmt.Errorf("Windows didn't allow the change (%d)", r)
	}
	return nil
}

// planTo sets the numbers of one suggestion to nought, and says which plan it
// was and what each number was: "plan 2 15".
func planTo(l []planSpot) (Prev, error) {
	plan := activePlan()
	if plan == "" {
		return Prev{}, errors.New("The power plan can't be read")
	}
	was := plan
	for _, s := range l {
		was += " " + strconv.Itoa(s.read(plan))
	}
	p := Prev{true, was}
	for _, s := range l {
		if s.read(plan) <= 0 {
			continue
		}
		err := s.write(plan, 0)
		if err == nil && s.read(plan) != 0 {
			err = errors.New("Windows took the change but didn't keep it")
		}
		if err != nil {
			planBack(l, was)
			return p, err
		}
	}
	return p, setPlan(plan) // a plan in use takes changes only when it's chosen again
}

// planBack changes the plan it was, also when another one is in use by now.
func planBack(l []planSpot, was string) error {
	v := strings.Fields(was)
	if len(v) != len(l)+1 {
		return errors.New("The old values aren't known")
	}
	for i, s := range l {
		if n, err := strconv.Atoi(v[i+1]); err != nil {
			return errors.New("The old values aren't known")
		} else if n > 0 {
			if err := s.write(v[0], n); err != nil {
				return err
			}
		}
	}
	if activePlan() == v[0] {
		return setPlan(v[0])
	}
	return nil
}

func (w *winTune) Switch(id string) (Prev, error) {
	if l := planSpots[id]; l != nil {
		return planTo(l)
	}
	if id == "saver" {
		was := activePlan()
		return Prev{true, was}, setPlan(planBalanced)
	}
	s, ok := tuneSpots[id]
	if !ok {
		return Prev{}, errors.New("LookyLook can't change this one for you")
	}
	p := Prev{s.has(), s.read()}
	v := s.want
	if id == "windowed" {
		v = setPref(p.V, windowedKey, "1")
	}
	if err := s.write(v); err != nil {
		return p, err
	}
	if got := s.read(); got != v {
		return p, errors.New("Windows took the change but didn't keep it")
	}
	return p, nil
}

func (w *winTune) Restore(id string, p Prev) error {
	if l := planSpots[id]; l != nil {
		return planBack(l, p.V)
	}
	if id == "saver" {
		return setPlan(p.V)
	}
	s, ok := tuneSpots[id]
	if !ok {
		return errors.New("LookyLook didn't change this one")
	}
	if id == "windowed" { // someone may have changed another of these since
		old := getPref(p.V, windowedKey)
		v := setPref(s.read(), windowedKey, old)
		if v == "" && !p.Had {
			return s.drop()
		}
		return s.write(v)
	}
	if !p.Had {
		return s.drop()
	}
	return s.write(p.V)
}

func activePlan() string {
	var g uintptr
	if pPlanGet.Find() != nil {
		return ""
	}
	if r, _, _ := pPlanGet.Call(0, uintptr(unsafe.Pointer(&g))); r != 0 || g == 0 {
		return ""
	}
	defer win.ProcLocalFree.Call(g)
	b := (*[16]byte)(win.Ptr(g))
	return fmt.Sprintf("%08x-%04x-%04x-%x-%x", decode.Le.Uint32(b[0:]), decode.Le.Uint16(b[4:]), decode.Le.Uint16(b[6:]), b[8:10], b[10:16])
}

func planGUID(s string) (g [16]byte, ok bool) {
	h, err := hex.DecodeString(strings.ReplaceAll(s, "-", ""))
	if err != nil || len(h) != 16 {
		return g, false
	}
	copy(g[:], h)
	g[0], g[1], g[2], g[3] = h[3], h[2], h[1], h[0]
	g[4], g[5], g[6], g[7] = h[5], h[4], h[7], h[6]
	return g, true
}

func setPlan(s string) error {
	g, ok := planGUID(s)
	if !ok {
		return errors.New("The old plan isn't known")
	}
	if r, _, _ := pPlanSet.Call(0, uintptr(unsafe.Pointer(&g[0]))); r != 0 {
		return fmt.Errorf("Windows didn't allow the change (%d)", r)
	}
	return nil
}

func planName(s string) string {
	g, ok := planGUID(s)
	if !ok || pPlanName.Find() != nil {
		return ""
	}
	b := make([]uint16, 256)
	n := uint32(len(b) * 2)
	if r, _, _ := pPlanName.Call(0, uintptr(unsafe.Pointer(&g[0])), 0, 0, uintptr(unsafe.Pointer(&b[0])), uintptr(unsafe.Pointer(&n))); r != 0 {
		return ""
	}
	return syscall.UTF16ToString(b)
}

func (w *winTune) Facts() (*TuneFacts, error) {
	f := &TuneFacts{Boot: bootedAt(), Sched: -1, Guard: -1, GameMode: -1, Replay: -1, Windowed: -1, Saver: -1, Trim: -1, Doze: -1, Aspm: -1, NvTol: -1, WifiSave: -1}
	f.CPU = strings.TrimSpace(win.RegGet(syscall.HKEY_LOCAL_MACHINE, `HARDWARE\DESCRIPTION\System\CentralProcessor\0`, "ProcessorNameString"))
	if hw, err := w.hw(); err == nil && hw != nil {
		f.Board, f.RAMType = hw.Board.Maker, hw.RAM.Type
		for _, s := range hw.RAM.Sticks { // the slowest one sets the pace
			if s.Speed > 0 && (f.RAMNow == 0 || s.Speed < f.RAMNow) {
				f.RAMNow = s.Speed
			}
			if s.Rated > 0 && (f.RAMRated == 0 || s.Rated < f.RAMRated) {
				f.RAMRated = s.Rated
			}
		}
		for _, d := range hw.Devices {
			if d.Kind == "gpu" && f.GPU == "" {
				f.GPU = d.Name
			}
			if d.Kind == "disk" {
				if s, ok := ssdLink(d.inst, d.Name); ok {
					f.SSDs = append(f.SSDs, s)
				}
			}
		}
	}
	f.Screens = readScreens()
	w.card(f)
	b := make([]byte, 12)
	if pPowerStatus.Call(uintptr(unsafe.Pointer(&b[0]))); b[1] != 128 && b[1] != 255 {
		f.Laptop = true
	}

	switch tuneSpots["sched"].read() {
	case "2":
		f.Sched = 1
	case "1":
		f.Sched = 0
	}
	ci := [8]byte{8}
	var n uint32
	if r, _, _ := win.ProcNtQuery.Call(103, uintptr(unsafe.Pointer(&ci[0])), 8, uintptr(unsafe.Pointer(&n))); r == 0 {
		f.Guard = model.B2i(decode.Le.Uint32(ci[4:])&0x400 != 0)
	}
	if win.RegGet(syscall.HKEY_LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Control\BitlockerStatus`, "BootStatus") == "1" {
		f.Locked = 1
	}
	f.GameMode = model.B2i(tuneSpots["mode"].read() != "0")
	cap := tuneSpots["replay"]
	cap.name = "AppCaptureEnabled"
	f.Replay = model.B2i(tuneSpots["replay"].read() == "1" && cap.read() != "0")
	if f.Eleven = windowsBuild() >= 22000; f.Eleven {
		switch getPref(tuneSpots["windowed"].read(), windowedKey) {
		case "1":
			f.Windowed = 1
		case "0":
			f.Windowed = 0
		}
	}
	f.Trim = model.B2i(tuneSpots["trim"].read() != "1")
	if p := activePlan(); p != "" {
		f.Saver, f.Plan = model.B2i(strings.EqualFold(p, planSaver)), planName(p)
		f.Aspm, f.NvTol, f.WifiSave = spotAspm.read(p), spotNvme.read(p), spotWifi.read(p)
	}
	f.Disks = readDrives()
	if l, err := w.link(); err == nil && l != nil {
		f.Wifi, f.Link, f.MyIP = l.Wifi, l.Speed, l.Me.String()
		f.Adapter, f.Doze, f.LinkMax, f.Nic = adapterOf(l.Index)
		if l.Wifi {
			f.Band = wifiBand(l.Speed)
			if w.air.Load() {
				f.Air = listen()
			}
		}
	}
	return f, nil
}

func bootedAt() int64 {
	up, _, _ := win.ProcTick64.Call()
	return time.Now().UnixMilli() - int64(up)
}

func windowsBuild() int {
	n, _ := strconv.Atoi(win.RegGet(syscall.HKEY_LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows NT\CurrentVersion`, "CurrentBuildNumber"))
	return n
}

// card asks NVIDIA's driver how the card is connected.
func (w *winTune) card(f *TuneFacts) {
	n, name, err := win.OpenNvml()
	if err != nil {
		return
	}
	f.GPU = name
	var m [3]uint64
	if r, _, _ := n.Mem.Call(n.Dev, uintptr(unsafe.Pointer(&m[0]))); r == 0 {
		f.VRAM = int(m[0] >> 20)
	}
	d := win.Dll("nvml.dll")
	num := func(proc string) (v uint32, ok bool) {
		p := d.NewProc(proc)
		if p.Find() != nil {
			return
		}
		r, _, _ := p.Call(n.Dev, uintptr(unsafe.Pointer(&v)))
		return v, r == 0
	}
	watts := func(proc string) int {
		if v, ok := num(proc); ok && v < 2_000_000 {
			return int(v+500) / 1000
		}
		return 0
	}
	f.WattNow, f.WattStd = watts("nvmlDeviceGetPowerManagementLimit"), watts("nvmlDeviceGetPowerManagementDefaultLimit")
	if p := d.NewProc("nvmlDeviceGetPowerManagementLimitConstraints"); p.Find() == nil {
		var lo, hi uint32
		if r, _, _ := p.Call(n.Dev, uintptr(unsafe.Pointer(&lo)), uintptr(unsafe.Pointer(&hi))); r == 0 && hi < 2_000_000 {
			f.WattMax = int(hi+500) / 1000
		}
	}
	if v, ok := num("nvmlDeviceGetGpcClkVfOffset"); ok {
		f.Offset, f.OffsetOK = int(int32(v)), true
	}
	var bar [3]uint64
	if p := d.NewProc("nvmlDeviceGetBAR1MemoryInfo"); p.Find() == nil {
		if r, _, _ := p.Call(n.Dev, uintptr(unsafe.Pointer(&bar[0]))); r == 0 {
			f.Bar = int(max(bar[0], bar[1], bar[2]) >> 20)
		}
	}
	for _, x := range []struct {
		proc string
		to   *int
	}{{"nvmlDeviceGetCurrPcieLinkWidth", &f.Lanes}, {"nvmlDeviceGetMaxPcieLinkWidth", &f.LanesMax}} {
		var v uint32
		if p := d.NewProc(x.proc); p.Find() == nil {
			if r, _, _ := p.Call(n.Dev, uintptr(unsafe.Pointer(&v))); r == 0 && v <= 32 {
				*x.to = int(v)
			}
		}
	}
}

// readScreens lists the screens in use, how fast they run and how fast they could at the same size.
func readScreens() (out []ScreenFact) {
	for i := 0; i < 16; i++ {
		dd := make([]byte, 840) // DISPLAY_DEVICEW
		decode.Le.PutUint32(dd, 840)
		if r, _, _ := pEnumDisplays.Call(0, uintptr(i), uintptr(unsafe.Pointer(&dd[0])), 0); r == 0 {
			break
		}
		if decode.Le.Uint32(dd[324:])&1 == 0 || decode.Le.Uint32(dd[324:])&8 != 0 { // not part of the desktop, or a mirror
			continue
		}
		name := uintptr(unsafe.Pointer(&dd[4]))
		mode := func(n uint32) (w, h, hz, bits int, ok bool) {
			dm := make([]byte, 220) // DEVMODEW
			decode.Le.PutUint16(dm[68:], 220)
			r, _, _ := pEnumModes.Call(name, uintptr(n), uintptr(unsafe.Pointer(&dm[0])), 0)
			return int(decode.Le.Uint32(dm[172:])), int(decode.Le.Uint32(dm[176:])), int(decode.Le.Uint32(dm[184:])), int(decode.Le.Uint32(dm[168:])), r != 0 && decode.Le.Uint32(dm[180:])&2 == 0
		}
		w, h, hz, bits, ok := mode(0xFFFFFFFF)
		if !ok || hz <= 1 {
			continue
		}
		s := ScreenFact{W: w, H: h, Hz: hz, Max: hz, Name: screenName(name, len(out))}
		for k := uint32(0); k < 4000; k++ {
			mw, mh, mz, mb, ok := mode(k)
			if mw == 0 && !ok {
				break
			}
			if ok && mw == w && mh == h && mb == bits {
				s.Max = max(s.Max, mz)
			}
		}
		out = append(out, s)
	}
	runtime.KeepAlive(out)
	return
}

// screenName reads the name the maker put in the screen itself.
func screenName(display uintptr, n int) string {
	dd := make([]byte, 840)
	decode.Le.PutUint32(dd, 840)
	if r, _, _ := pEnumDisplays.Call(display, 0, uintptr(unsafe.Pointer(&dd[0])), 1); r != 0 {
		// \\?\DISPLAY#GSM5BBF#5&2e4d6a1&0&UID4352#{...}
		p := strings.Split(win.Wstr(uintptr(unsafe.Pointer(&dd[328])), 128), "#")
		if len(p) >= 3 {
			k := win.OpenKey(syscall.HKEY_LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Enum\DISPLAY\`+p[1]+`\`+p[2]+`\Device Parameters`, false)
			if k != 0 {
				defer syscall.RegCloseKey(k)
				b := make([]byte, 1024)
				sz := uint32(len(b))
				if syscall.RegQueryValueEx(k, win.UTF16("EDID"), nil, nil, &b[0], &sz) == nil {
					if s := edidName(b[:sz]); s != "" {
						return s
					}
				}
			}
		}
	}
	runtime.KeepAlive(dd)
	if n > 0 {
		return fmt.Sprintf("Screen %d", n+1)
	}
	return "Your screen"
}

func readDrives() (out []DiskFact) {
	windows := strings.ToUpper(win.WindowsDir()[:2])
	r, _, _ := pDrives.Call()
	for i := 0; i < 26; i++ {
		if r&(1<<i) == 0 {
			continue
		}
		n := string(rune('A'+i)) + ":"
		if t, _, _ := pDriveType.Call(win.At(win.UTF16(n + `\`))); t != 3 {
			continue
		}
		var mine, all, free uint64
		if ok, _, _ := pDiskFree.Call(win.At(win.UTF16(n+`\`)), uintptr(unsafe.Pointer(&mine)), uintptr(unsafe.Pointer(&all)), uintptr(unsafe.Pointer(&free))); ok != 0 {
			out = append(out, DiskFact{n, float64(free), float64(all), n == windows})
		}
	}
	return
}

// adapterOf finds the network card behind a connection, whether it may doze
// off between packets, and how fast it can go.
func adapterOf(index uint32) (name string, doze int, top int64, set []NicSet) {
	doze = -1
	n := uint32(64 << 10)
	b := win.Alloc(int(n))
	if r, _, _ := win.ProcAdapters.Call(0, 0x80, 0, win.Addr(b), uintptr(unsafe.Pointer(&n))); r != 0 {
		return
	}
	id := ""
	for a := win.Addr(b); a != 0; a = uintptr(win.Rd64(a + 8)) {
		if win.Rd32(a+4) == index {
			name = win.Wstr(uintptr(win.Rd64(a+64)), 200)
			if p := uintptr(win.Rd64(a + 16)); p != 0 {
				s := make([]byte, 0, 40)
				for i := uintptr(0); i < 60; i++ {
					c := *(*byte)(win.Ptr(p + i))
					if c == 0 {
						break
					}
					s = append(s, c)
				}
				id = string(s)
			}
		}
	}
	runtime.KeepAlive(b)
	top = adapterTop(name)
	k := win.OpenKey(syscall.HKEY_LOCAL_MACHINE, adapterClass, false)
	if k == 0 || id == "" {
		return
	}
	defer syscall.RegCloseKey(k)
	for _, s := range win.RegKeys(k) {
		p := adapterClass + `\` + s
		if len(s) == 4 && strings.EqualFold(win.RegGet(syscall.HKEY_LOCAL_MACHINE, p, "NetCfgInstanceId"), id) {
			switch win.RegGet(syscall.HKEY_LOCAL_MACHINE, p, "*EEE") {
			case "0":
				doze = 0
			case "1":
				doze = 1
			}
			set = nicSettings(p)
		}
	}
	return
}

// wifiBand asks which channel the Wi-Fi is on. Channels up to 14 are 2.4 GHz,
// unless the link is faster than that band can go.
func wifiBand(speed int64) string {
	if wlanapi.Load() != nil {
		return ""
	}
	var h, got uintptr
	if r, _, _ := pWlanOpen.Call(2, 0, uintptr(unsafe.Pointer(&got)), uintptr(unsafe.Pointer(&h))); r != 0 {
		return ""
	}
	defer pWlanClose.Call(h, 0)
	var l uintptr
	if r, _, _ := pWlanList.Call(h, 0, uintptr(unsafe.Pointer(&l))); r != 0 || l == 0 {
		return ""
	}
	defer pWlanFree.Call(l)
	for i := uintptr(0); i < uintptr(win.Rd32(l)) && i < 8; i++ {
		it := l + 8 + i*532 // GUID, 256 characters, state
		if win.Rd32(it+528) != 1 {
			continue
		}
		var n uint32
		var d uintptr
		if r, _, _ := pWlanAsk.Call(h, it, 8, 0, uintptr(unsafe.Pointer(&n)), uintptr(unsafe.Pointer(&d)), 0); r != 0 || d == 0 {
			continue
		}
		ch := win.Rd32(d)
		pWlanFree.Call(d)
		switch {
		case ch == 0:
			return ""
		case ch <= 14 && speed < 600e6:
			return "2.4"
		case ch <= 14:
			return "6"
		}
		return "5"
	}
	return ""
}

// nicSettings lists what the Advanced tab of a network card shows, in the words of its driver.
func nicSettings(path string) (out []NicSet) {
	k := win.OpenKey(syscall.HKEY_LOCAL_MACHINE, path+`\Ndi\Params`, false)
	if k == 0 {
		return
	}
	defer syscall.RegCloseKey(k)
	for _, n := range win.RegKeys(k) {
		p := path + `\Ndi\Params\` + n
		s := NicSet{Key: n, Name: win.RegGet(syscall.HKEY_LOCAL_MACHINE, p, "ParamDesc"), Raw: win.RegGet(syscall.HKEY_LOCAL_MACHINE, path, n)}
		if s.Raw == "" {
			s.Raw = win.RegGet(syscall.HKEY_LOCAL_MACHINE, p, "default")
		}
		if s.Name == "" || strings.HasPrefix(s.Name, "@") {
			s.Name = strings.TrimPrefix(n, "*")
		}
		s.Now = win.RegGet(syscall.HKEY_LOCAL_MACHINE, p+`\enum`, s.Raw)
		if s.Now == "" || strings.HasPrefix(s.Now, "@") {
			s.Now = s.Raw
		}
		if out = append(out, s); len(out) == 200 {
			return
		}
	}
	return
}

// ssdLink follows an SSD up to its controller and the slot that is in, and
// asks both how fast they go. Anything that isn't on PCI Express has no answer.
func ssdLink(inst, name string) (s SSDFact, ok bool) {
	if !strings.Contains(strings.ToUpper(inst), "NVME") || pDevLocate.Find() != nil || pDevParent.Find() != nil || pDevNodeProp.Find() != nil {
		return
	}
	var disk, ctl, slot uint32
	if r, _, _ := pDevLocate.Call(uintptr(unsafe.Pointer(&disk)), win.At(win.UTF16(inst)), 0); r != 0 {
		return
	}
	if r, _, _ := pDevParent.Call(uintptr(unsafe.Pointer(&ctl)), uintptr(disk), 0); r != 0 {
		return
	}
	pDevParent.Call(uintptr(unsafe.Pointer(&slot)), uintptr(ctl), 0)
	num := func(node, pid uint32) int {
		key := make([]byte, 20)
		*(*win.Guid)(unsafe.Pointer(&key[0])) = gPci
		decode.Le.PutUint32(key[16:], pid)
		var typ, v uint32
		n := uint32(4)
		if r, _, _ := pDevNodeProp.Call(uintptr(node), win.Addr(key), uintptr(unsafe.Pointer(&typ)), uintptr(unsafe.Pointer(&v)), uintptr(unsafe.Pointer(&n)), 0); r != 0 || typ != 7 || v > 64 {
			return 0
		}
		return int(v)
	}
	least := func(pid uint32) int {
		a, b := num(ctl, pid), num(slot, pid)
		if a == 0 || b == 0 { // without the slot's own limit nothing can be promised
			return 0
		}
		return min(a, b)
	}
	return SSDFact{Name: name, Gen: num(ctl, 9), Lanes: num(ctl, 10), GenMax: least(11), LanMax: least(12)}, true
}

// listen asks the Wi-Fi card which networks it heard lately. It doesn't start
// a search, because that would cost this PC its connection for a moment.
func listen() *Air {
	if wlanapi.Load() != nil || pWlanBss.Find() != nil {
		return nil
	}
	var h, got, l uintptr
	if r, _, _ := pWlanOpen.Call(2, 0, uintptr(unsafe.Pointer(&got)), uintptr(unsafe.Pointer(&h))); r != 0 {
		return nil
	}
	defer pWlanClose.Call(h, 0)
	if r, _, _ := pWlanList.Call(h, 0, uintptr(unsafe.Pointer(&l))); r != 0 || l == 0 {
		return nil
	}
	defer pWlanFree.Call(l)
	for i := uintptr(0); i < uintptr(win.Rd32(l)) && i < 8; i++ {
		it := l + 8 + i*532
		if win.Rd32(it+528) != 1 {
			continue
		}
		var n uint32
		var c, b uintptr
		r, _, _ := pWlanAsk.Call(h, it, 7, 0, uintptr(unsafe.Pointer(&n)), uintptr(unsafe.Pointer(&c)), 0)
		if r == 5 {
			return &Air{Denied: true}
		}
		if r != 0 || c == 0 {
			continue
		}
		mine := *(*[6]byte)(win.Ptr(c + 560))
		pWlanFree.Call(c)
		r, _, _ = pWlanBss.Call(h, it, 0, 3, 0, 0, uintptr(unsafe.Pointer(&b)))
		if r == 5 {
			return &Air{Denied: true}
		}
		if r != 0 || b == 0 {
			continue
		}
		a := &Air{}
		size := uintptr(win.Rd32(b))
		for k := uintptr(0); k < uintptr(win.Rd32(b+4)) && k < 500; k++ {
			e := b + 8 + k*360
			if e+360 > b+size {
				break
			}
			freq := int(win.Rd32(e+92)) / 1000
			off, m := uintptr(win.Rd32(e+352)), uintptr(win.Rd32(e+356))
			var ie []byte
			if m > 0 && m < 1<<16 && e+off+m <= b+size {
				ie = append(ie, unsafe.Slice((*byte)(win.Ptr(e+off)), int(m))...)
			}
			x := Net5{Freq: freq, Signal: int(int32(win.Rd32(e + 56)))}
			x.Mid, x.Width = widthOf(freq, ie)
			if *(*[6]byte)(win.Ptr(e + 40)) == mine {
				a.Mine = &x
			} else if !sameBox(mine, *(*[6]byte)(win.Ptr(e + 40))) {
				a.Others = append(a.Others, x)
			}
		}
		pWlanFree.Call(b)
		return a
	}
	return nil
}
