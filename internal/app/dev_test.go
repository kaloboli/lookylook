package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"lookylook/internal/know"
	"lookylook/internal/model"
)

func TestDescribe(t *testing.T) {
	for _, c := range []struct {
		a               model.AppInfo
		what, tag, need string
	}{
		{model.AppInfo{Exe: "nvcontainer.exe", Path: `C:\Program Files\NVIDIA Corporation\NvContainer\nvcontainer.exe`, Kind: "app"}, "NVIDIA app", "hardware", "h"},
		{model.AppInfo{Exe: "svchost.exe", Path: `C:\Windows\System32\svchost.exe`, Kind: "service", Svc: "wuauserv"}, "Windows updates", "update", "k"},
		{model.AppInfo{Exe: "svchost.exe", Kind: "service", Svc: "BFE, mpssvc"}, "Firewall", "security", "k"},
		{model.AppInfo{Exe: "svchost.exe", Kind: "service", Svc: "SomethingNew"}, "A Windows service", "windows", "k"},
		{model.AppInfo{Exe: "Agent.exe", Path: `C:\ProgramData\Battle.net\Agent\Agent.8000\Agent.exe`, Kind: "app"}, "Blizzard", "launcher", "h"},
		{model.AppInfo{Exe: "Agent.exe", Name: "Agent", Co: "Someone", Path: `C:\X\Agent.exe`, Kind: "app"}, "Looks like a background helper for Someone", "other", "h"},
		{model.AppInfo{Exe: "csrss.exe", Name: "csrss", Path: `C:\Users\me\AppData\csrss.exe`, Kind: "app"}, "Says nothing about itself", "other", "y"},
		{model.AppInfo{Exe: "Hades2.exe", Name: "Hades II", Path: `D:\SteamLibrary\steamapps\common\Hades II\Ship\Hades2.exe`, Kind: "app", Co: "Supergiant Games"}, "A game by Supergiant Games", "game", "y"},
		{model.AppInfo{Exe: "FooUpdater.exe", Name: "Foo Updater", Prod: "Foo", Path: `C:\Foo\FooUpdater.exe`, Kind: "app"}, "Looks like it checks for updates for Foo", "update", "h"},
	} {
		a := c.a
		know.Describe(&a)
		if !strings.Contains(a.What, c.what) || a.Tag != c.tag || a.Need != c.need {
			t.Errorf("%s %s: %q %s %s", a.Exe, a.Svc, a.What, a.Tag, a.Need)
		}
	}
	for k, v := range know.KnownApps {
		if v.What == "" || !strings.Contains("k h s y", v.Need) || len(v.What) > 130 {
			t.Errorf("%s: %+v (%d)", k, v, len(v.What))
		}
	}
}

func TestInsights(t *testing.T) {
	h := demoHubFor(t, 1.4)
	got := map[string]string{}
	for _, i := range h.Insights() {
		got[h.AppName(i.App)+"/"+i.Kind] = i.Text + " | " + i.Why
	}
	for _, k := range []string{"Microsoft OneDrive/leak", "Google Chrome/idle", "MapSniffer/unsigned", "Microsoft Defender Antivirus/blame"} {
		if got[k] == "" {
			t.Errorf("missing %s", k)
		}
	}
	for k, v := range got {
		if strings.HasPrefix(k, "World of Warcraft/leak") || strings.HasPrefix(k, "Spotify/leak") {
			t.Errorf("wrong: %s %s", k, v)
		}
		t.Logf("%s: %s", k, v)
	}
}

func TestDriverVersions(t *testing.T) {
	for in, want := range map[string]string{"32.0.16.2147": "621.47", "32.0.15.8229": "582.29", "31.0.15.3699": "536.99", "32.0.15.683": "506.83", "odd": "odd"} {
		if got := nvVersion(in); got != want {
			t.Errorf("%s: %s, want %s", in, got, want)
		}
	}
	if !verLess("7.02.13.148", "8.11.26.148") || verLess("621.47", "621.47") || verLess("8.11.26.148", "8.9.28.1124") {
		t.Error("version order")
	}
	for m, want := range map[string]string{"TUF GAMING B650-PLUS WIFI": "am5/b650.html", "PRO B650M-A WIFI (MS-7D77)": "am5/b650.html", "B650E Steel Legend": "am5/b650e.html", "X870E Taichi": "am5/x870e.html", "ROG STRIX B550-F": "am4/b550.html", "Z790 AORUS": ""} {
		if _, p := chipsetPage(m); (want == "") != (p == "") || !strings.HasSuffix(p, want) {
			t.Errorf("%s: %s", m, p)
		}
	}
}

func TestSticks(t *testing.T) {
	s := make([]byte, 0x28)
	s[0], s[1] = 17, 0x28
	s[0x0C], s[0x0D] = 0xFF, 0x7F // size is in the wide field
	s[0x1C], s[0x1D] = 0x00, 0x80 // 32768 MB
	s[0x12], s[0x15], s[0x16], s[0x17], s[0x1A] = 0x22, 0x70, 0x17, 1, 2
	s[0x20], s[0x21] = 0xC0, 0x12
	empty := append([]byte{17, 0x28}, make([]byte, 0x26)...)
	b := append(make([]byte, 8), s...)
	b = append(b, "Kingston\x00KF560C30\x00\x00"...)
	b = append(b, append(empty, 0, 0)...)
	b = append(b, 127, 4, 0, 0, 0, 0)
	r := smbiosRAM(b)
	if len(r.Sticks) != 1 || r.Type != "DDR5" || r.Sticks[0] != (Stick{32, 6000, 4800, "Kingston", "KF560C30"}) {
		t.Fatalf("%+v", r)
	}
	for n := range b { // a cut-off table must never crash
		smbiosRAM(b[:n])
	}
}

func TestUpdateCheck(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/list", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`<?xml version="1.0" encoding="utf-8"?><LookupValueSearch><LookupValues><LookupValue ParentID="127"><Name>NVIDIA GeForce RTX 4070</Name><Value>1015</Value></LookupValue><LookupValue ParentID="127"><Name>NVIDIA GeForce RTX 4070 SUPER</Name><Value>1039</Value></LookupValue></LookupValues></LookupValueSearch>`))
	})
	mux.HandleFunc("/drv", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("p") != "1039" || r.URL.Query().Get("s") != "127" || r.URL.Query().Get("o") != "135" {
			t.Errorf("asked for %s", r.URL)
		}
		w.Write([]byte(`{"Success":"1","IDS":[{"downloadInfo":{"Version":"621.47","ReleaseDateTime":"Tue Dec 01, 2026","DetailsURL":"https://www.nvidia.com/en-us/drivers/details/288950/"}}]}`))
	})
	mux.HandleFunc("/amd", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`<h4>AMD Chipset Drivers</h4><div><strong>Revision Number</strong><p>8.11.26.148</p></div><div><strong>Release Date</strong><p>2026-12-03</p></div>`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	a, b := nvLookup, nvDriver
	nvLookup, nvDriver = srv.URL+"/list", srv.URL+"/drv?s=%s&p=%s&o=%d"
	defer func() { nvLookup, nvDriver = a, b }()
	h, err := NewHub(t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	h.pc.OS = "Windows 11 25H2 (26200)"
	d := NewDevices(h)
	d.demo()
	d.nvAsk = d.nvidia
	d.amdAsk = func(ctx context.Context, _ string) (*Update, error) { return d.amdChipset(ctx, srv.URL+"/amd") }
	hw, _ := d.read()
	hw.Devices[0].Name = "NVIDIA GeForce RTX 4070 SUPER"
	d.read = func() (*Hardware, error) { return hw, nil }
	if err := d.Check(); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 100; i++ {
		time.Sleep(50 * time.Millisecond)
		d.mu.Lock()
		busy := d.busy
		d.mu.Unlock()
		if !busy {
			break
		}
	}
	v, err := d.List()
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]Device{}
	for _, x := range v["list"].([]Device) {
		got[x.Kind+"/"+x.Name] = x
		t.Logf("%-8s %-6s %-46s %s | %s | %v", x.Kind, x.State, x.Name, x.Say, x.Todo, x.Links)
	}
	g := got["gpu/NVIDIA GeForce RTX 4070 SUPER"]
	if g.Upd == nil || g.Upd.State != "newer" || g.Upd.Ver != "621.47" || g.Upd.Date != "2026-12-01" || !strings.Contains(g.Links[0].URL, "288950") {
		t.Errorf("graphics card: %+v %+v", g.Upd, g.Links)
	}
	if c := got["chipset/AMD B650 chipset"]; c.Upd == nil || c.Upd.State != "newer" || c.Upd.Ver != "8.11.26.148" || c.Upd.Date != "2026-12-03" {
		t.Errorf("chipset: %+v", c.Upd)
	}
	if o := got["other/PCI Encryption/Decryption Controller by AMD"]; o.State != "bad" || !strings.Contains(o.Todo, "Windows Update has") {
		t.Errorf("missing driver: %+v", o)
	}
}

func TestWattsGuess(t *testing.T) {
	for n, want := range map[string]float64{"AMD Ryzen 5 7600 6-Core Processor": 88, "AMD Ryzen 7 7800X3D 8-Core Processor": 120, "AMD Ryzen 9 7950X 16-Core Processor": 200, "13th Gen Intel(R) Core(TM) i7-13700K": 230, "AMD Ryzen 7 7840HS w/ Radeon": 54, "Something else": 100} {
		if _, m := cpuRange(n); m != want {
			t.Errorf("%s: %v", n, m)
		}
	}
	i, m := cpuRange("AMD Ryzen 5 7600 6-Core Processor")
	if a, b, c := guessWatts(i, m, 0), guessWatts(i, m, 8), guessWatts(i, m, 100); a != 24 || c != 88 || b < 30 || b > 45 {
		t.Errorf("%v %v %v", a, b, c)
	}
}
