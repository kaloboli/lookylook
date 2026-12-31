package demo

import (
	"fmt"
	"math"
	"math/rand"
	"sync"
	"time"

	"lookylook/internal/flags"
	"lookylook/internal/model"
	"lookylook/internal/power"
)

// Demo mode replays scripted trouble through the same detector, store and page
// as the real thing. It exists to test the verdicts and is always labelled.

type simApp struct {
	exe, name, kind, signer, path, svc string
	signed                             int
	cpu, gpu, vram, mem                float32
	n                                  int
}

var simApps = []simApp{
	{"wow.exe", "World of Warcraft", "app", "Blizzard Entertainment, Inc.", `C:\Games\World of Warcraft\_retail_\Wow.exe`, "", 1, 11, 74, 6900, 5200, 1},
	{"chrome.exe", "Google Chrome", "app", "Google LLC", `C:\Program Files\Google\Chrome\Application\chrome.exe`, "", 1, 1.6, 2, 820, 3900, 31},
	{"discord.exe", "Discord", "app", "Discord Inc.", `C:\Users\me\AppData\Local\Discord\app-1.0.9\Discord.exe`, "", 1, .7, 1.2, 260, 610, 6},
	{"steam.exe", "Steam", "app", "Valve Corp.", `C:\Program Files (x86)\Steam\steam.exe`, "", 1, .3, 0, 90, 240, 3},
	{"steamwebhelper.exe", "Steam Client WebHelper", "app", "Valve Corp.", `C:\Program Files (x86)\Steam\bin\steamwebhelper.exe`, "", 1, .2, .2, 180, 520, 7},
	{"dwm.exe", "Desktop Window Manager", "windows", "Microsoft Windows", `C:\Windows\System32\dwm.exe`, "", 1, .8, 2.5, 410, 190, 1},
	{"explorer.exe", "Windows Explorer", "windows", "Microsoft Windows", `C:\Windows\explorer.exe`, "", 1, .2, .1, 60, 240, 1},
	{"MsMpEng.exe", "Microsoft Defender Antivirus", "windows", "Microsoft Windows Publisher", `C:\ProgramData\Microsoft\Windows Defender\Platform\4.18\MsMpEng.exe`, "", 1, .4, 0, 0, 310, 1},
	{"TiWorker.exe", "Windows Update installer", "windows", "Microsoft Windows", `C:\Windows\WinSxS\amd64\TiWorker.exe`, "", 1, 0, 0, 0, 60, 1},
	{"svchost.exe", "Windows Update", "service", "Microsoft Windows Publisher", `C:\Windows\System32\svchost.exe`, "wuauserv", 1, .1, 0, 0, 70, 1},
	{"svchost.exe", "DNS Client", "service", "Microsoft Windows Publisher", `C:\Windows\System32\svchost.exe`, "Dnscache", 1, .05, 0, 0, 18, 1},
	{"NVDisplay.Container.exe", "NVIDIA Container", "app", "NVIDIA Corporation", `C:\Windows\System32\DriverStore\NVDisplay.Container.exe`, "", 1, .1, 0, 0, 60, 2},
	{"aida64.exe", "AIDA64 Extreme", "app", "FINALWIRE Kft.", `C:\Program Files (x86)\FinalWire\AIDA64 Extreme\aida64.exe`, "", 1, .5, 0, 0, 90, 1},
	{"Spotify.exe", "Spotify", "app", "Spotify AB", `C:\Users\me\AppData\Roaming\Spotify\Spotify.exe`, "", 1, .5, .3, 150, 330, 5},
	{"System", "Windows kernel", "windows", "", "", "", 1, .6, .1, 0, 3, 1},
	{"MapSniffer.exe", "MapSniffer", "app", "", `C:\Users\me\Downloads\MapSniffer.exe`, "", 2, .1, 0, 0, 40, 1},
	{"logioptionsplus_agent.exe", "Logi Options+ Agent", "app", "Logitech Inc", `C:\Program Files\LogiOptionsPlus\logioptionsplus_agent.exe`, "", 1, .3, 0, 0, 210, 1},
	{"OneDrive.exe", "Microsoft OneDrive", "app", "Microsoft Corporation", `C:\Program Files\Microsoft OneDrive\OneDrive.exe`, "", 1, .1, 0, 0, 260, 2},
	{"RuntimeBroker.exe", "Windows app permissions", "windows", "Microsoft Windows", `C:\Windows\System32\RuntimeBroker.exe`, "", 1, .05, 0, 0, 90, 9},
	{"svchost.exe", "SysMain", "service", "Microsoft Windows Publisher", `C:\Windows\System32\svchost.exe`, "SysMain", 1, .1, 0, 0, 140, 1},
	{"QuietTray64.exe", "QuietTray64", "app", "Lakeside Tools Ltd", `C:\Program Files\QuietTray\QuietTray64.exe`, "", 1, .1, 0, 0, 36, 1},
}

// Host is what the demo hands its made-up seconds to.
type Host interface {
	App(id string) *model.AppInfo
	PutApp(a model.AppInfo)
	AddEvent(e *model.RawEvent)
	Source(key, name string, ok int, note string)
	Push(t *model.Tick)
	Flags() *flags.Flagger
	RecordedBy(pc model.PCInfo, frames func(app string, t0, t1 int64) []model.FramePt)
}

type Sim struct {
	tuned  int64
	h      Host
	r      *rand.Rand
	ID     map[string]string
	mu     sync.Mutex
	frames []model.FramePt
	walk   [8]float64
	idle   [2]float32
	t0     int64
}

func New(h Host) *Sim {
	s := &Sim{h: h, r: rand.New(rand.NewSource(7)), ID: map[string]string{}, idle: [2]float32{21, 14}}
	now := time.Now().UnixMilli()
	for _, a := range simApps {
		id := model.HashID(a.path + a.exe + a.svc)
		s.ID[a.exe+a.svc] = id
		inf := model.AppInfo{ID: id, Name: a.name, Exe: a.exe, Path: a.path, Signer: a.signer, Signed: a.signed, First: now - 40*86400_000, Kind: a.kind, Svc: a.svc}
		inf.Began = now - 5*3600_000
		switch a.exe {
		case "MapSniffer.exe":
			inf.First, inf.Net, inf.Began, inf.By = now-3600_000, now-3000_000, now-3000_000, model.HashID(`C:\Windows\explorer.exe`+"explorer.exe")
			inf.Auto = "your sign-in programs"
		case "chrome.exe":
			inf.Front, inf.Ver, inf.Co = now-82*60_000, "151.0.7730.61", "Google LLC"
		case "discord.exe", "aida64.exe", "Spotify.exe", "wow.exe":
			inf.By = model.HashID(`C:\Windows\explorer.exe` + "explorer.exe")
		case "steamwebhelper.exe":
			inf.By = model.HashID(`C:\Program Files (x86)\Steam\steam.exe` + "steam.exe")
		case "steam.exe", "OneDrive.exe", "logioptionsplus_agent.exe":
			inf.Auto = "your sign-in programs"
		case "QuietTray64.exe":
			inf.Co, inf.Prod = "Lakeside Tools Ltd", "QuietTray"
		}
		h.PutApp(inf)
	}
	h.RecordedBy(model.PCInfo{Name: "DEMO-PC", CPU: "Demo 6-core processor", Cores: 12, GPU: "Demo graphics card", RAM: 64, OS: "Windows 11", Boot: now - 5*3600_000, Admin: true}, s.window)
	return s
}

func (s *Sim) window(app string, t0, t1 int64) []model.FramePt {
	s.mu.Lock()
	defer s.mu.Unlock()
	var o []model.FramePt
	for _, f := range s.frames {
		if f.T >= t0 && f.T <= t1 {
			o = append(o, f)
		}
	}
	return o
}

func (s *Sim) w(i int, step, lo, hi float64) float64 {
	s.walk[i] = model.Clamp(s.walk[i]+s.r.NormFloat64()*step, lo, hi)
	return s.walk[i]
}

var simPlan = []struct {
	at, n int
	what  string
}{{70, 7, "defender"}, {250, 1, "driver"}, {420, 22, "download"}, {640, 8, "vram"}, {830, 1, "unknown"}, {895, 46, "provider"}, {1010, 2, "freeze"}, {1230, 9, "update"}, {1420, 5, "router"}, {1500, 8, "render"}, {1610, 6, "defender"}, {1700, 1, "driver"}}

const Cycle = 1800

func (s *Sim) Tick(t int64) *model.Tick {
	sec := int((t / 1000) % Cycle)
	what, phase := "", 0
	for _, p := range simPlan {
		if sec >= p.at && sec < p.at+p.n {
			what, phase = p.what, sec-p.at
		}
	}
	n := func(sd float32) float32 { return float32(s.r.NormFloat64()) * sd }
	pos := func(v float32) float32 { return max(0, v) }
	k := &model.Tick{T: t, Clk: 118 + n(1.5), CpuT: 62 + n(1) + float32(s.w(0, .3, -5, 6)), GPU: model.Clampf(88+n(3)+float32(s.w(1, .8, -9, 8)), 0, 100), GpuT: 64 + float32(s.w(2, .15, -3, 5)), GpuW: 176 + n(5), GpuMz: 2610,
		VTot: 12282, MTot: 65200, CTot: 69300, DpcMs: pos(.18 + n(.05)), DpcDrv: "nvlddmkm.sys", Dpc: pos(.4 + n(.1)), DAct: pos(3 + n(2)), DLat: pos(.8 + n(.4)), DNam: "C:",
		DrvT: []model.DriveT{{N: "Demo NVMe SSD 2TB", C: model.R0(51 + float32(s.w(3, .1, -4, 9)))}, {N: "Demo SATA SSD 1TB", C: model.R0(36 + float32(s.w(4, .05, -2, 3)))}},
		PG:   pos(.6 + n(.12)), PN: 27 + n(1.3), HF: pos(6 + n(6)), Fg: s.ID["wow.exe"], Game: s.ID["wow.exe"]}
	apps := map[string]*model.AppS{}
	for _, a := range simApps {
		if a.exe == "TiWorker.exe" && what != "update" {
			continue
		}
		j := 1 + float32(s.r.NormFloat64())*.12
		x := &model.AppS{K: s.ID[a.exe+a.svc], N: a.n, C: pos(a.cpu * j), G: pos(a.gpu * j), V: a.vram, M: a.mem * (1 + n(.004))}
		x.P = x.C * 1.25
		apps[a.exe+a.svc] = x
	}
	apps["wow.exe"].G = k.GPU - 8
	apps["wow.exe"].R = pos(n(1.6e6))
	apps["wow.exe"].I, apps["wow.exe"].O = pos(21e3+n(7e3)), pos(4e3+n(1e3))
	apps["discord.exe"].I, apps["discord.exe"].O = pos(9e3+n(2e3)), pos(8e3+n(2e3))
	apps["Spotify.exe"].I = 0
	if sec%30 < 3 {
		apps["Spotify.exe"].I = 900e3 + n(200e3)
	}
	if sec%47 < 4 {
		apps["chrome.exe"].I = pos(1.6e6 + n(9e5))
		apps["chrome.exe"].C += 3
	}
	apps["chrome.exe"].W = pos(n(9e4))
	if s.t0 == 0 {
		s.t0 = t
	}
	apps["OneDrive.exe"].M += float32(t-s.t0) / 60_000 * 11 // never gives memory back
	apps["MapSniffer.exe"].O = pos(700 + n(300))

	apps["MsMpEng.exe"].R = pos(n(4e4))
	base := float32(6.4 + s.w(3, .06, -.5, 1.2))
	if t < s.tuned { // before the memory profile was switched on
		base *= 1.13
	}
	hits := []float32{}
	hit := func(c int, lo, hi float32) {
		for i := 0; i < c; i++ {
			hits = append(hits, float32(i)*900/float32(c)+40+float32(s.r.Float64())*60, lo+float32(s.r.Float64())*(hi-lo))
		}
	}
	switch what {
	case "defender":
		a := apps["MsMpEng.exe"]
		a.C, a.P = 24+n(4), 41+n(4)
		a.R = 380e6 + n(4e7)
		a.L = 120 + n(30)
		k.DAct, k.DLat = 97, 130+n(35)
		if phase > 0 && phase < 6 {
			hit(1+s.r.Intn(2), 60, 190)
		}
	case "driver":
		k.DpcMs, k.Dpc = 14.2, 4.1
		hit(2, 80, 210)
	case "download":
		a := apps["steam.exe"]
		a.I = 58e6 + n(4e6)
		a.O = 700e3
		a.W = 57e6
		a.C, a.P = 6+n(1), 8
		k.DAct = 22
		if phase > 2 {
			k.PN = 210 + n(40)
			k.PG = 1.1
		}
		if phase >= 2 { // the antivirus reads along with every download
			d := apps["MsMpEng.exe"]
			d.C, d.P = 9+n(1), 12+n(1)
		}
	case "vram":
		apps["wow.exe"].V = 9100
		apps["chrome.exe"].V = 2350
		hit(1, 55, 120)
	case "unknown":
		hit(1, 130, 160)
	case "freeze":
		if phase == 0 {
			k.Stall = 1340
			hit(1, 1330, 1360)
			k.DLat = 1300
			s.h.AddEvent(&model.RawEvent{Chan: "System", Prov: "stornvme", ID: 129, Level: 3, T: t + 300, Msg: `Reset to device, \Device\RaidPort1, was issued.`})
		}
	case "update":
		a := apps["TiWorker.exe"]
		a.C, a.P, a.S = 13+n(2), 26+n(3), phase == 0
		a.R, a.W = 60e6, 90e6
		k.DAct, k.DLat = 61, 48+n(8)
		apps["svchost.exewuauserv"].C = 2
		if phase%3 == 1 {
			hit(1, 50, 85)
		}
	case "render": // hard work that nobody feels
		apps["chrome.exe"].C, apps["chrome.exe"].P = 81+n(1), 84+n(1)
	case "router":
		k.PG = 160 + n(60)
		k.PN = k.PG + 26
		if phase == 2 || phase == 3 {
			k.PG, k.PN, k.P2 = -1, -1, -1
		}
	case "provider": // the line flaps beyond the first box, the router is fine
		k.P2, k.PH = 21+n(2), 7+n(1)
		if phase%9 < 4 {
			k.PN, k.P2 = -1, -1
		}
	}
	if sec >= 1040 && sec < 1400 && sec%20 == 5 { // a driver that keeps to a timer, and the program it works for
		k.DpcMs, k.DpcDrv = 5.6, "logi_joy_bus_enum.sys"
		apps["logioptionsplus_agent.exe"].C = 4.5
	}
	var frames []model.FramePt
	at := float32(0)
	hi := 0
	for at < 1000 {
		f := base * (1 + n(.05))
		if hi < len(hits) && at >= hits[hi] {
			f = hits[hi+1]
			hi += 2
		}
		frames = append(frames, model.FramePt{T: t + int64(at), Ms: f})
		at += f
		k.FMax = max(k.FMax, f)
	}
	k.Hit = hits
	k.FMed = base
	k.FPS = float32(len(frames)) * 1000 / at
	s.mu.Lock()
	s.frames = append(s.frames, frames...)
	if len(s.frames) > 14000 {
		s.frames = append([]model.FramePt(nil), s.frames[len(s.frames)-9000:]...)
	}
	s.mu.Unlock()

	var cpu float32
	for _, x := range apps {
		cpu += x.C
	}
	k.CpuW = 21 + cpu*1.35 + n(1.2)
	k.GpuW = 14 + k.GPU*1.9 + n(3)
	power.Share(&s.idle, k.CpuW, k.GpuW, apps)
	for _, a := range simApps {
		x := apps[a.exe+a.svc]
		if x == nil {
			continue
		}
		k.CPU += x.C
		k.CPUp += x.P
		k.DR += x.R
		k.DW += x.W
		k.NI += x.I
		k.NO += x.O
		k.VMem += x.V
		k.Mem += x.M * 1.25
		k.Apps = append(k.Apps, *x)
	}
	k.Mem += 3000
	k.VMem = min(k.VMem, k.VTot*.996)
	k.Com = k.Mem * 1.35
	k.CPU = min(k.CPU+3, 100)
	k.CPUp = min(k.CPUp+6, 100)
	for i := 0; i < 12; i++ {
		v := k.CPU*.6 + float32(math.Abs(s.r.NormFloat64()))*7
		if i == 2 {
			v = 78 + n(5)
		}
		k.Cores = append(k.Cores, uint8(model.Clampf(v, 0, 100)))
		k.Core = max(k.Core, float32(k.Cores[i]))
	}
	cn := func(app, host, addr string, port uint16, udp bool, in, out, rt float32) {
		if x := apps[app]; x != nil {
			k.Conns = append(k.Conns, model.ConnS{K: x.K, H: host, A: addr, P: port, U: udp, I: in, O: out, RT: rt})
		}
	}
	s.filler(k)
	cn("wow.exe", "eu.actual.battle.net", "192.0.2.17", 3724, false, apps["wow.exe"].I, apps["wow.exe"].O, k.PN+4)
	cn("discord.exe", "rotterdam.discord.media", "198.51.100.40", 50004, true, apps["discord.exe"].I, apps["discord.exe"].O, 0)
	cn("steam.exe", "cache1-ams1.steamcontent.com", "203.0.113.9", 443, false, apps["steam.exe"].I, apps["steam.exe"].O, 0)
	cn("Spotify.exe", "audio-ak.spotifycdn.com", "203.0.113.77", 443, false, apps["Spotify.exe"].I, 0, 0)
	cn("chrome.exe", "www.wowhead.com", "198.51.100.8", 443, false, apps["chrome.exe"].I*.4, 2100, 0)
	cn("chrome.exe", "dualstack.n.sni.global.fastly.net", "198.51.100.61", 443, false, apps["chrome.exe"].I*.2, 300, 0)
	cn("chrome.exe", "cdnjs.cloudflare.com", "198.51.100.62", 443, false, apps["chrome.exe"].I*.1, 200, 0)
	cn("chrome.exe", "forum.example.com", "198.51.100.63", 443, false, apps["chrome.exe"].I*.05, 100, 0)
	cn("chrome.exe", "i.ytimg.com", "198.51.100.91", 443, true, apps["chrome.exe"].I*.25, 900, 0)
	cn("MapSniffer.exe", "", "203.0.113.200", 8443, false, 120, apps["MapSniffer.exe"].O, 0)
	return k
}

// Busy adds this many quiet programs, so that memory can be measured under
// the load of a real PC rather than the tidy one in the script.
var Busy int

func (s *Sim) filler(k *model.Tick) {
	for i := 0; i < Busy; i++ {
		id := model.HashID(fmt.Sprint("filler", i))
		if s.h.App(id) == nil {
			s.h.PutApp(model.AppInfo{ID: id, Name: fmt.Sprint("Background helper ", i), Exe: fmt.Sprint("helper", i, ".exe"), Path: fmt.Sprintf(`C:\\Program Files\\Helper %d\\helper%d.exe`, i, i), Kind: []string{"app", "service", "windows"}[i%3], Signed: 1, Signer: "Demo Publisher", First: k.T})
		}
		v := float32(s.r.Float64())
		a := model.AppS{K: id, N: 1 + i%4, M: 12 + float32(i%17)*9 + v, C: model.R1(v * v * .5)}
		if i%5 == 0 {
			a.R, a.W = v*2e4, v*6e4
		}
		if i%2 == 0 {
			a.I, a.O = v*900, v*700
			k.Conns = append(k.Conns, model.ConnS{K: id, H: fmt.Sprintf("host%d.example%d.com", i, i%7), A: fmt.Sprintf("198.51.100.%d", i), P: 443, I: a.I, O: a.O})
		}
		k.Apps = append(k.Apps, a)
	}
}

func (s *Sim) seedLogs(now int64) {
	add := func(ago time.Duration, ch, prov string, id, lvl int, msg string, data map[string]string) {
		s.h.AddEvent(&model.RawEvent{Chan: ch, Prov: prov, ID: id, Level: lvl, T: now - ago.Milliseconds(), Msg: msg, Data: data})
	}
	for i := 0; i < 160; i++ {
		add(time.Duration(i*61)*time.Minute, "System", "Microsoft-Windows-DistributedCOM", 10016, 3, "The application-specific permission settings do not grant Local Activation permission for the COM Server application.", nil)
	}
	for i := 0; i < 5; i++ {
		add(time.Duration(i*31+2)*time.Hour, "System", "nvlddmkm", 153, 2, `Error occurred on GPUID: 100`, nil)
		add(time.Duration(i*29+4)*time.Hour, "System", "Microsoft-Windows-WindowsUpdateClient", 19, 4, "Installation Successful: Windows successfully installed the following update.", nil)
		add(time.Duration(i*17+1)*time.Hour, "System", "Microsoft-Windows-DNS-Client", 1014, 3, "Name resolution for the name timed out after none of the configured DNS servers responded.", nil)
	}
	add(49*time.Hour, "Application", "Application Error", 1000, 2, "Faulting application name: MapSniffer.exe, version: 0.9", map[string]string{"AppName": "MapSniffer.exe"})
	add(26*time.Hour, "Application", "Application Hang", 1002, 2, "The program chrome.exe stopped interacting with Windows and was closed.", map[string]string{"param1": "chrome.exe"})
	add(73*time.Hour, "System", "Microsoft-Windows-Kernel-Power", 41, 1, "The system has rebooted without cleanly shutting down first.", nil)
	add(9*time.Hour, "System", "Service Control Manager", 7045, 4, "A service was installed in the system.", map[string]string{"ServiceName": "Easy Anti-Cheat", "ImagePath": `C:\Program Files (x86)\EasyAntiCheat\EasyAntiCheat.exe`})
	for i := 0; i < 40; i++ {
		add(time.Duration(i*170)*time.Minute, "System", "Service Control Manager", 7040, 4, "The start type of the Background Intelligent Transfer Service service was changed.", nil)
	}
	m := s.h.App(s.ID["MapSniffer.exe"])
	s.h.Flags().Online(now-3000_000, m, "203.0.113.200:8443")
	s.h.Flags().Base.Autos = map[string]string{"x": "x"}
	s.h.Flags().Autos(now-2800_000, []flags.Auto{{Key: "run|MapSniffer", Where: "your sign-in programs (registry)", Name: "MapSniffer", Cmd: m.Path + " /tray", Path: m.Path, Signed: 2}})
}

// Play hands over this many seconds, always the same ones, for tests.
func (s *Sim) Play(secs int) {
	start := int64(1_760_000_400_000)
	start -= (start / 1000 % Cycle) * 1000
	for i := 0; i < secs; i++ {
		s.h.Push(s.Tick(start + int64(i)*1000))
	}
}

// Run fills in the past few hours, then carries on live.
func (s *Sim) Run(hours float64, stop <-chan struct{}) {
	now := time.Now().UnixMilli() / 1000 * 1000
	s.seedLogs(now)
	for _, k := range []struct{ a, b string }{{"proc", "Programs"}, {"gpu", "Graphics card"}, {"net", "Network per program"}, {"disk", "Disk per program"}, {"frames", "Game frames"}, {"drv", "Driver delays"}, {"ping", "Ping"}, {"events", "Windows logs"}} {
		s.h.Source(k.a, k.b, 1, "Demo data")
	}
	t := now - int64(hours*3600_000)
	s.tuned = now - Tuned.Milliseconds()
	for ; t < now; t += 1000 {
		s.h.Push(s.Tick(t))
	}
	tk := time.NewTicker(time.Second)
	defer tk.Stop()
	for {
		select {
		case <-stop:
			return
		case <-tk.C:
			for t < time.Now().UnixMilli()-1000 {
				s.h.Push(s.Tick(t))
				t += 1000
			}
		}
	}
}

// The memory profile went on this long ago in the demo, and made the game faster.
const Tuned = 50 * time.Minute
