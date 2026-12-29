package tune

import (
	"errors"
	"math"
	"math/rand"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"lookylook/internal/demo"
	"lookylook/internal/home"
	"lookylook/internal/hub"
	"lookylook/internal/model"
	"lookylook/internal/store"
)

type fakeTune struct {
	f    Facts
	err  error
	did  []string
	fail bool
	on   bool
}

func (x *fakeTune) Facts() (*Facts, error) { f := x.f; return &f, x.err }
func (x *fakeTune) Listen(on bool)         { x.on = on }
func (x *fakeTune) Switch(id string) (Prev, error) {
	if x.fail {
		return Prev{}, errors.New("no")
	}
	x.did = append(x.did, "on "+id)
	switch id {
	case "sched":
		x.f.Sched = 1
	case "replay":
		x.f.Replay = 0
	}
	return Prev{true, "1"}, nil
}
func (x *fakeTune) Restore(id string, p Prev) error {
	x.did = append(x.did, "back "+id+" "+p.V)
	if id == "replay" {
		x.f.Replay = 1
	}
	return nil
}

func perfect() Facts {
	return Facts{Boot: 1000, Eleven: true, Screens: []ScreenFact{{"LG", 3840, 2160, 240, 240}}, GPU: "NVIDIA GeForce RTX 4070", WattNow: 160, WattStd: 200, WattMax: 220, Offset: 90, OffsetOK: true, SSDs: []SSDFact{{"KINGSTON SKC3000S1024G", 4, 4, 4, 4}}, VRAM: 12282, Bar: 16384, Lanes: 16, LanesMax: 16, RAMType: "DDR5", RAMNow: 6000, RAMRated: 6000,
		Sched: 1, Guard: 0, GameMode: 1, Replay: 0, Windowed: 1, Saver: 0, Plan: "Balanced", Trim: 1, Doze: 0, Link: 1e9, LinkMax: 25e8, Disks: []DiskFact{{"C:", 5e11, 1e12, true}}}
}

const t0 = int64(1_800_000_000_000)

func tuner(t *testing.T, x *fakeTune, minutes []store.Minute) *Tuner {
	h, err := hub.New(t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(h.Close)
	for _, m := range minutes {
		h.Minutes().Write(m)
	}
	return New(h, x)
}

func ids(l []Item) string {
	var s []string
	for _, i := range l {
		s = append(s, i.ID)
	}
	return strings.Join(s, " ")
}

func TestOnlyWhatFits(t *testing.T) {
	x := &fakeTune{f: perfect()}
	n := tuner(t, x, nil)
	if v := n.View(t0); len(v.Items) != 0 || len(v.Fine) < 9 {
		t.Errorf("a PC with nothing wrong gets %q, and %d things are fine", ids(v.Items), len(v.Fine))
	}
	for _, c := range []struct {
		id  string
		set func(f *Facts)
	}{
		{"hz-" + model.HashID("LG")[:6], func(f *Facts) { f.Screens[0].Hz = 60 }},
		{"expo", func(f *Facts) { f.RAMNow = 4800 }},
		{"rebar", func(f *Facts) { f.Bar = 256 }},
		{"lanes", func(f *Facts) { f.Lanes = 8 }},
		{"sched", func(f *Facts) { f.Sched = 0 }},
		{"replay", func(f *Facts) { f.Replay = 1 }},
		{"windowed", func(f *Facts) { f.Windowed = 0 }},
		{"mode", func(f *Facts) { f.GameMode = 0 }},
		{"saver", func(f *Facts) { f.Saver = 1 }},
		{"trim", func(f *Facts) { f.Trim = 0 }},
		{"gpuauto", func(f *Facts) { f.Offset = 0 }},
		{"gpupower", func(f *Facts) { f.WattNow = 200 }},
		{"gpuvolt", func(f *Facts) { f.GPU += " SUPER" }},
		{"gpuauto", func(f *Facts) { f.GPU = "AMD Radeon RX 7800 XT" }},
		{"pbo", func(f *Facts) { f.CPU = "AMD Ryzen 5 7600 6-Core Processor" }},
		{"", func(f *Facts) { f.CPU = "AMD Ryzen 7 5800X3D 8-Core Processor" }},
		{"", func(f *Facts) { f.CPU = "AMD Ryzen 7 7840HS w/ Radeon 780M Graphics" }},
		{"ssdlink", func(f *Facts) { f.SSDs[0].Gen = 3 }},
		{"ssdawake", func(f *Facts) { f.Aspm = 1 }},
		{"ssdawake", func(f *Facts) { f.NvTol = 15 }},
		{"ssdmode", func(f *Facts) { f.SSDs[0].Name = "Samsung SSD 990 PRO 2TB" }},
		{"duplex", func(f *Facts) { f.Nic = []NicSet{{"*SpeedDuplex", "Speed & Duplex", "100 Mbps Full Duplex", "4"}} }},
		{"wsave", func(f *Facts) { f.Wifi, f.Band, f.WifiSave = true, "5", 2 }},
		{"", func(f *Facts) { f.Link = 1e8 }},           // nothing to set
		{"", func(f *Facts) { f.Disks[0].Free = 3e10 }}, // tidying up isn't a setting
		{"guard", func(f *Facts) { f.Guard = 1 }},
		{"band", func(f *Facts) { f.Wifi, f.Band = true, "2.4" }},
	} {
		x.f = perfect()
		c.set(&x.f)
		n.read, n.week = 0, nil
		v := n.View(t0)
		if ids(v.Items) != c.id {
			t.Errorf("want %q, got %q", c.id, ids(v.Items))
		}
		for _, i := range v.Items {
			if i.Now == "" || i.To == "" || i.Gain.Text == "" || i.Danger == "" || i.Undo == "" || len(i.Steps) == 0 || len(i.Why) == 0 || i.Risk < 1 || i.Risk > 2 || i.Gain.Kind == "tests" && len(i.Src) == 0 || metricOf(i.Metric) == nil || i.Part == "" || i.Where == "" {
				t.Errorf("%s isn't complete: %+v", i.ID, i)
			}
		}
	}
	// a setting that can't be read is neither wrong nor fine
	x.f = Facts{Sched: -1, Guard: -1, GameMode: -1, Replay: -1, Windowed: -1, Saver: -1, Trim: -1, Doze: -1, Aspm: -1, NvTol: -1, WifiSave: -1}
	n.read, n.week = 0, nil
	if v := n.View(t0); len(v.Items)+len(v.Fine) != 0 {
		t.Errorf("made things up: %q %v", ids(v.Items), v.Fine)
	}
}

func TestSwitchWaitsForRestart(t *testing.T) {
	x := &fakeTune{f: perfect()}
	x.f.Sched, x.f.Replay, x.f.Guard = 0, 1, 1
	n := tuner(t, x, nil)
	n.View(t0)
	if err := n.Do("switch", "guard", "", 0, t0); err == nil || len(x.did) != 0 {
		t.Error("a protection was switched off")
	}
	if err := n.Do("switch", "sched", "", 0, t0); err != nil {
		t.Fatal(err)
	}
	v := n.View(t0 + 1000)
	if len(v.Trials) != 1 || v.Trials[0].Wait != "restart" || v.Trials[0].At != 0 {
		t.Fatalf("%+v", v.Trials[0])
	}
	if n.Do("switch", "sched", "", 0, t0) == nil {
		t.Error("switched twice")
	}
	x.f.Boot = t0 + 600_000
	if v = n.View(t0 + 900_000); v.Trials[0].At != t0+600_000 || v.Trials[0].Wait != "" {
		t.Errorf("didn't start at the restart: %+v", v.Trials[0])
	}
	// one that works at once starts at once, and undo puts back what was there
	if err := n.Do("switch", "replay", "", 0, t0+1000_000); err != nil {
		t.Fatal(err)
	}
	id := n.View(t0 + 1000_000).Trials[0].ID
	if err := n.Do("undo", id, "", 0, t0+2000_000); err != nil {
		t.Fatal(err)
	}
	if strings.Join(x.did, ",") != "on sched,on replay,back replay 1" {
		t.Error(x.did)
	}
	if v = n.View(t0 + 2100_000); !strings.Contains(ids(v.Items), "replay") {
		t.Error("undone, but not offered again")
	}
	for _, tr := range v.Trials {
		if tr.By == "seen" {
			t.Errorf("its own change was taken for someone else's: %+v", tr)
		}
	}
	// it's all there after a restart of LookyLook
	if m := New(n.h, x); len(m.st.Trials) != 2 || !m.st.Trials[1].Undone {
		t.Error("forgotten")
	}
}

func TestChangesNobodyAnnounced(t *testing.T) {
	x := &fakeTune{f: perfect()}
	x.f.RAMNow, x.f.Screens[0].Hz = 4800, 120
	n := tuner(t, x, nil)
	n.View(t0)
	// the screen is off: nothing to see is not the same as being right
	x.f.Screens = nil
	if v := n.View(t0 + 120_000); len(v.Trials) != 0 {
		t.Errorf("measuring a screen that's off: %+v", v.Trials[0])
	}
	x.f.RAMNow, x.f.Boot = 6000, t0+300_000
	v := n.View(t0 + 400_000)
	if len(v.Trials) != 1 || v.Trials[0].By != "seen" || v.Trials[0].At != t0+300_000 || v.Trials[0].Item != "expo" {
		t.Fatalf("%+v", v.Trials)
	}
	if v = n.View(t0 + 500_000); len(v.Trials) != 1 {
		t.Error("seen twice")
	}
	// told beforehand, it waits until it can be seen
	x.f.Screens = []ScreenFact{{"LG", 3840, 2160, 120, 240}}
	hz := "hz-" + model.HashID("LG")[:6]
	n.View(t0 + 600_000)
	if err := n.Do("begin", hz, "", 0, t0+600_000); err != nil {
		t.Fatal(err)
	}
	if v = n.View(t0 + 700_000); v.Trials[0].Wait != "do" {
		t.Errorf("%+v", v.Trials[0])
	}
	x.f.Screens[0].Hz = 240
	if v = n.View(t0 + 800_000); v.Trials[0].Wait != "" || v.Trials[0].At == 0 || len(v.Trials) != 2 {
		t.Errorf("%+v", v.Trials[0])
	}
	if len(v.Trials[1].Mixed) != 1 {
		t.Error("two changes at once, and nobody is told that they can't be told apart")
	}
}

func TestMeasuresTheRightThing(t *testing.T) {
	r := rand.New(rand.NewSource(5))
	at := t0 + 600*60_000 + 30*3600_000
	var l []store.Minute
	l = append(l, play(r, t0, 600, 100)...)
	for i := range l { // another game in between, far faster, only before the change
		if i%7 == 0 {
			l[i].G, l[i].F = "chess", 900
		}
	}
	l = append(l, play(r, at+60_000, 300, 125)...)
	x := &fakeTune{f: perfect()}
	n := tuner(t, x, l)
	now := l[len(l)-1].T + 60_000
	n.st.Trials = []*Trial{{ID: "a", Title: "x", Area: "play", Metric: "fps", At: at, Made: at, From: t0}}
	v := n.View(now)
	if m := v.Trials[0]; m.Game != "wow" || m.Results[0].Key != "fps" || m.Results[0].Say != "better" || math.Abs(m.Results[0].Pct-25) > 12 {
		t.Errorf("%s %+v", m.Game, m.Results[0])
	}
	if err := n.Do("keep", "a", "", 0, now); err != nil || n.st.Trials[0].Results[0].Say != "better" || !n.st.Trials[0].Kept {
		t.Error("the result wasn't kept", err)
	}
	// the next change to the same part starts from here, not from before this one
	if err := n.Do("own", "fps", "New graphics card", now-10*60_000, now); err != nil {
		t.Fatal(err)
	}
	if tr := n.st.Trials[1]; tr.From != at || tr.Area != "play" {
		t.Errorf("%+v", tr)
	}
	if n.Do("own", "fps", "  ", 0, now) == nil || n.Do("own", "nonsense", "x", 0, now) == nil {
		t.Error("took nonsense")
	}
}

func TestRouterSteps(t *testing.T) {
	r := rand.New(rand.NewSource(3))
	var l []store.Minute
	for i := 0; i < 400; i++ {
		m := store.Minute{T: t0 + int64(i)*60_000, N: 60, Q: 26, QN: 55, XN: 60, RN: 60, R: .6, B: 1e5}
		if i%30 < 2 {
			m.L, m.LN, m.QN, m.B = float32(180+r.Intn(90)), 50, 5, 11.9e6
		}
		if i%40 == 3 {
			m.RX = 2
		}
		l = append(l, m)
	}
	x := &fakeTune{f: perfect()}
	x.f.Doze = 1
	n := tuner(t, x, l)
	n.PCName = func() string { return "GEORGE" }
	n.RouterOf = func() home.RouterInfo {
		return home.RouterInfo{Maker: "TP-Link", Model: "Archer AX12", IP: "192.168.0.1"}
	}
	v := n.View(l[len(l)-1].T + 60_000)
	if got := ids(v.Items); got != "queue eee" {
		t.Fatal(got)
	}
	q := v.Items[0]
	for _, w := range []string{"tplinkwifi.net or 192.168.0.1", "Advanced, QoS", "86 Mbps for download", "(GEORGE)"} {
		if !strings.Contains(strings.Join(q.Steps, "\n"), w) {
			t.Errorf("no %q in %q", w, q.Steps)
		}
	}
	if q.Title != "Give this PC the right of way in TP-Link Archer AX12" || q.Gain.Kind != "yours" || q.Gain.Hi < 80 || q.Gain.Hi > 92 {
		t.Errorf("%+v", q)
	}
	// an unknown one still gets help, and the person can say which it is
	n.RouterOf = func() home.RouterInfo { return home.RouterInfo{Maker: "Nobody", IP: "10.0.0.1"} }
	if s := strings.Join(n.View(t0).Items[0].Steps, "\n"); !strings.Contains(s, "Open 10.0.0.1") || !strings.Contains(s, "SQM") || strings.Contains(s, "{") {
		t.Error(s)
	}
	n.Do("router", "", "ASUS|RT-AX88U", 0, t0)
	if s := strings.Join(n.View(t0).Items[0].Steps, "\n"); !strings.Contains(s, "Adaptive QoE") {
		t.Error(s)
	}
	for _, g := range append(routers, anyRouter) {
		for _, s := range g.steps(home.RouterInfo{IP: "1.2.3.4"}, g.queue, "90 Mbps", "9 Mbps", "") {
			if strings.ContainsAny(s, "{}") || strings.Contains(s, "()") {
				t.Errorf("%s: %q", g.brand, s)
			}
		}
	}
}

// On Wi-Fi with a busy street around it: the advice names channels from what was heard.
func TestWifiAdvice(t *testing.T) {
	r := rand.New(rand.NewSource(3))
	var l []store.Minute
	for i := 0; i < 400; i++ {
		m := store.Minute{T: t0 + int64(i)*60_000, N: 60, Q: 26, QN: 55, XN: 60, RN: 60, R: 4.4, RW: 9, B: 1e5}
		if i%20 == 0 {
			m.RW = 30
		}
		if i%30 < 2 {
			m.L, m.LN, m.QN, m.B = float32(180+r.Intn(90)), 50, 5, 11.9e6
		}
		l = append(l, m)
	}
	x := &fakeTune{f: perfect()}
	x.f.Wifi, x.f.Band = true, "5"
	x.f.Nic = []NicSet{{"BgScanGlobalBlocking", "Global BG Scan blocking", "Never", "0"}, {"RoamAggressiveness", "Roaming Aggressiveness", "3. Medium", "2"}}
	n := tuner(t, x, l)
	n.RouterOf = func() home.RouterInfo {
		return home.RouterInfo{Maker: "TP-Link", Model: "Archer AX12", IP: "192.168.0.1"}
	}
	now := l[len(l)-1].T + 60_000
	if x.on {
		t.Error("listened without being asked")
	}
	v := n.View(now)
	if got := ids(v.Items); got != "queue wscan wroam ofdma fair" || v.Parts[3].Air != "ask" {
		t.Fatal(got, v.Parts[3])
	}
	if !strings.Contains(strings.Join(v.Items[0].Why, " "), "logged it as a bug") {
		t.Error("nothing about the bug in the AX12")
	}
	busy := Net5{5180, 5210, 80, -55}
	for _, c := range []struct {
		air  Air
		want string
		to   string
	}{
		{Air{Mine: &Net5{5180, 5210, 80, -50}, Others: []Net5{busy, busy, {5745, 5775, 80, -85}}}, "wchan", "Channels 149 to 161"},
		{Air{Mine: &Net5{5180, 5210, 80, -50}, Others: []Net5{busy, busy}}, "wchan", "Channels 52 to 64"}, // nobody uses 149 here, so it may not be allowed
		{Air{Mine: &Net5{5180, 5210, 80, -50}, Others: []Net5{busy, busy, {5260, 5290, 160, -55}, {5280, 5290, 80, -55}, {5500, 5530, 80, -55}, {5580, 5610, 80, -55}, {5660, 5690, 80, -55}, {5500, 5530, 80, -55}, {5580, 5610, 80, -55}, {5660, 5690, 80, -55}}}, "wwidth", "40 MHz"},
		{Air{Mine: &Net5{5180, 5190, 40, -50}}, "wwidth", "80 MHz"},
		{Air{Mine: &Net5{5180, 5210, 80, -50}, Others: []Net5{{5180, 5210, 80, -88}}}, "", ""},
		{Air{Denied: true}, "", ""},
	} {
		x.f.Air = &c.air
		n.read = 0
		n.Do("air", "", "", 0, now)
		v := n.View(now)
		got := ""
		for _, i := range v.Items {
			if i.ID == "wchan" || i.ID == "wwidth" {
				got = i.ID + " " + i.To
				if slices.Contains(i.Steps, "") {
					t.Error("an empty step")
				}
				if !strings.Contains(strings.Join(i.Steps, " "), "Smart Connect") || !strings.Contains(strings.Join(i.Steps, " "), "Advanced, Wireless, Wireless Settings") {
					t.Error(i.Steps)
				}
			}
		}
		if got != strings.TrimSpace(c.want+" "+c.to) {
			t.Errorf("want %s %s, got %s", c.want, c.to, got)
		}
	}
	if n.View(now).Parts[3].Air != "denied" || !x.on {
		t.Error("doesn't say that Windows hides it")
	}
	if x.f.Air = nil; !New(n.h, x).st.Air {
		t.Error("asks again after a restart")
	}
}

func TestChannelWidth(t *testing.T) {
	for _, c := range []struct {
		freq       int
		ie         []byte
		mid, width int
	}{
		{2437, nil, 2437, 20},
		{2412, []byte{61, 3, 1, 1, 0}, 2422, 40},
		{5180, []byte{0, 2, 65, 65, 61, 3, 36, 1, 0, 192, 3, 1, 42, 0}, 5210, 80},
		{5180, []byte{61, 3, 36, 1, 0, 192, 3, 1, 42, 50}, 5250, 160},
		{5220, []byte{192, 3, 0, 0, 0, 61, 3, 44, 1, 0}, 5230, 40},
		{5180, []byte{192, 3, 1}, 5180, 20}, // cut short
	} {
		if m, w := widthOf(c.freq, c.ie); m != c.mid || w != c.width {
			t.Errorf("%v gives %d, %d", c, m, w)
		}
	}
	if chanOf(5180) != 36 || chanOf(2462) != 11 || chanOf(5955) != 1 {
		t.Error("wrong channel numbers")
	}
}

func TestRouterTimesLookBack(t *testing.T) {
	h := recorded(t, 600)
	h.Minutes().Close()
	last := h.Store().Last().T
	var live []store.Minute
	h.Minutes().Each(0, last+60_000, func(m *store.Minute) { live = append(live, *m) })
	n := store.NewMinutes(t.TempDir())
	for _, m := range live {
		m.RW = 0
		n.Write(m)
	}
	n.Router(h.Store(), last+60_000)
	i := 0
	n.Each(0, last+60_000, func(m *store.Minute) {
		if *m != live[i] {
			t.Errorf("minute %d: %+v, want %+v", i, *m, live[i])
		}
		i++
	})
	if i != len(live) || i < 9 {
		t.Errorf("%d minutes, want %d", i, len(live))
	}
}

func TestSmallReaders(t *testing.T) {
	const k = "SwapEffectUpgradeEnable"
	for _, c := range [][4]string{{"", "1", k + "=1;", ""}, {"VRROptimizeEnable=0;" + k + "=0;", "1", "VRROptimizeEnable=0;" + k + "=1;", "0"}, {"A=1;B=2", "1", "A=1;B=2;" + k + "=1;", ""}} {
		got := setPref(c[0], k, c[1])
		if got != c[2] || getPref(c[0], k) != c[3] || getPref(got, k) != "1" {
			t.Errorf("%q gives %q", c[0], got)
		}
	}
	if setPref(k+"=1;", k, "") != "" || setPref("A=1;"+k+"=1;", k, "") != "A=1;" {
		t.Error("not taken out")
	}
	e := make([]byte, 128)
	copy(e, []byte{0, 0xFF})
	copy(e[72:], append([]byte{0, 0, 0, 0xFC, 0}, "LG ULTRAGEAR\n"...))
	if edidName(e) != "LG ULTRAGEAR" || edidName(nil) != "" {
		t.Error(edidName(e))
	}
	for n, v := range map[string]int64{"Realtek Gaming 2.5GbE Family Controller": 25e8, "Intel(R) Ethernet Controller I226-V": 25e8, "Realtek PCIe GbE Family Controller": 1e9, "Marvell 10G": 1e10, "Killer": 0} {
		if adapterTop(n) != v {
			t.Errorf("%s: %d", n, adapterTop(n))
		}
	}
}

// The look back must give the same minutes as recording them live.
func TestMinutesLookBack(t *testing.T) {
	h := recorded(t, 1500)
	h.Minutes().Close()
	last := h.Store().Last().T
	var live, back []store.Minute
	h.Minutes().Each(0, last+60_000, func(m *store.Minute) { live = append(live, *m) })
	n := store.NewMinutes(t.TempDir())
	n.LookBack(h.Store(), last/60_000*60_000)
	n.Each(0, last+60_000, func(m *store.Minute) { back = append(back, *m) })
	if len(live) < 24 || len(back) < len(live)-1 {
		t.Fatalf("%d live, %d looked back", len(live), len(back))
	}
	busy := 0
	for i := range back {
		a, b := live[i], back[i]
		if a.T != b.T || a.N != b.N || a.G != b.G || a.F != b.F || a.S != b.S || a.H != b.H || a.X != b.X || a.R != b.R || a.D != b.D {
			t.Fatalf("minute %d:\n%+v\n%+v", i, a, b)
		}
		busy += model.B2i(b.LN > 0)
	}
	if busy == 0 {
		t.Error("the download never counted as a busy line")
	}
}

// Nobody may be sent into the BIOS without being told about the recovery key first.
// The time before a change stays for as long as the comparison runs, and no longer.
func TestBeforeStaysWhileMeasuring(t *testing.T) {
	const day = int64(86400_000)
	start := t0 / day * day
	at := start + 20*day + 7*3600_000 // the change, in the middle of a day
	r := rand.New(rand.NewSource(3))
	var l []store.Minute
	for d := int64(0); d < 80; d++ {
		base := 100.0
		if d > 20 {
			base = 115
		}
		l = append(l, play(r, start+d*day+6*3600_000, 90, base)...)
	}
	n := tuner(t, &fakeTune{f: perfect()}, l)
	n.st.Trials = []*Trial{{ID: "x", Title: "x", Area: "play", Metric: "fps", Made: at, At: at, From: at - 14*day, By: "you"}}
	n.save()
	look := func(now int64) Result { return n.View(now).Trials[0].Results[0] }
	files := func() (s []string) {
		fs, _ := filepath.Glob(filepath.Join(n.h.Store().Dir, "tune", "2*"))
		for _, f := range fs {
			s = append(s, filepath.Base(f)[:8])
		}
		return
	}
	name := func(d int64) string { return time.UnixMilli(start + d*day).UTC().Format("20060102") }

	first := look(at + day)
	if first.MinsA < 14*60 {
		t.Fatalf("only %d minutes before the change", first.MinsA)
	}
	for d := int64(1); d <= 59; d++ {
		now := at + d*day
		if d == 30 { // a restart in between reads the comparison from disk
			n = New(n.h, &fakeTune{f: perfect()})
		}
		n.h.Minutes().Tidy(now)
		if v := look(now); v.MinsA != first.MinsA || v.A != first.A || v.Band != first.Band || !slices.Equal(v.Before, first.Before) {
			t.Fatalf("day %d: before is %d minutes at %.2f, and was %d at %.2f", d, v.MinsA, v.A, first.MinsA, first.A)
		}
	}
	end := at + 59*day
	if v := look(end); v.Say != "better" {
		t.Errorf("15%% more frames is called %q", v.Say)
	}
	// Nothing but the days before the change and the usual 45 is kept.
	var want []string
	for d := int64(6); d < 80; d++ {
		if d <= 20 || d >= 79-45 {
			want = append(want, name(d))
		}
	}
	if got := files(); !slices.Equal(got, want) {
		t.Errorf("kept %v\nwant %v", got, want)
	}
	// Once it's finished, the result stays and the minutes go.
	was := look(end)
	if err := n.Do("keep", "x", "", 0, end); err != nil {
		t.Fatal(err)
	}
	n.h.Minutes().Tidy(end)
	if got := files(); got[0] != name(79-45) {
		t.Errorf("minutes from %s are still there", got[0])
	}
	if v := look(end); v.MinsA != was.MinsA || v.A != was.A || v.Say != was.Say {
		t.Error("the finished result changed")
	}
}

func TestBiosStepsStartWithTheKey(t *testing.T) {
	n := 0
	for _, locked := range []int{-1, 0, 1} {
		x := &fakeTune{f: perfect()}
		x.f.RAMNow, x.f.Bar, x.f.Locked, x.f.Lanes, x.f.SSDs[0].Gen, x.f.CPU = 4800, 256, locked, 8, 3, "AMD Ryzen 5 7600 6-Core Processor"
		for _, i := range tuner(t, x, nil).View(t0).Items {
			if !strings.Contains(strings.Join(i.Steps, " "), "into the BIOS") {
				continue
			}
			n++
			if !strings.Contains(i.Steps[0], "aka.ms/myrecoverykey") || !strings.Contains(i.Danger, "recovery key") || !strings.Contains(i.Undo, "recovery key") {
				t.Errorf("%s doesn't warn about the recovery key", i.ID)
			}
			if (locked == 1) != strings.Contains(i.Steps[0], "Windows encrypts this drive") {
				t.Errorf("%s: wrong certainty for %d: %s", i.ID, locked, i.Steps[0])
			}
		}
	}
	if n != 15 {
		t.Errorf("want 15 BIOS suggestions, got %d", n)
	}
}

// recorded is a closed hub with this many seconds of the demo in it.
func recorded(t *testing.T, secs int) *hub.Hub {
	h, err := hub.New(t.TempDir(), true)
	if err != nil {
		t.Fatal(err)
	}
	demo.New(h).Play(secs)
	h.Close()
	return h
}
