package devices

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"lookylook/internal/hub"
	"lookylook/internal/model"
)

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
		w.Write([]byte(`{"Success":"1","IDS":[{"downloadInfo":{"Version":"621.47","ReleaseDateTime":"Tue Dec 01, 2026","DetailsURL":"https://www.nvidia.com/en-us/drivers/details/288950/","ReleaseNotes":"%3Cb%3EGame%20Ready%20for%20Path%20of%20Exile%202%3C/b%3E%3Cbr%20/%3E%3Cb%3EFixed%20Gaming%20Bugs%3C/b%3E%3Cul%3E%3Cli%3ENioh%203%3A%20wrong%20colors%20%5B7100570%5D%3C/li%3E%3C/ul%3E"}}]}`))
	})
	mux.HandleFunc("/amd", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`<h4>AMD Chipset Drivers</h4><div><strong>Revision Number</strong><p>8.11.26.148</p></div><div><strong>Release Date</strong><p>2026-12-03</p></div><a href="https://www.amd.com/en/resources/support-articles/release-notes/RN-RYZEN-CHIPSET-8-11-26-148.html">Release Notes</a>`))
	})
	mux.HandleFunc("/notes", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(amdPage)) })
	srv := httptest.NewServer(mux)
	defer srv.Close()
	a, b := nvLookup, nvDriver
	nvLookup, nvDriver = srv.URL+"/list", srv.URL+"/drv?s=%s&p=%s&o=%d"
	site := amdSite
	amdSite = func(u string) string {
		if !strings.HasSuffix(u, "/RN-RYZEN-CHIPSET-8-11-26-148.html") {
			t.Errorf("notes at %s", u)
		}
		return srv.URL + "/notes"
	}
	defer func() { nvLookup, nvDriver, amdSite = a, b, site }()
	h, err := hub.New(t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	h.RecordedBy(model.PCInfo{OS: "Windows 11 25H2 (26200)"}, nil)
	d := New(h)
	d.Demo()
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
		// The answer is kept in a file right after; the test's folder can't go before that.
		if _, err := os.Stat(filepath.Join(h.Store().Dir, "devices.json")); !busy && err == nil {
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
	if g.State != "ok" || g.Todo != "Version 621.47 is out" || strings.Join(g.Upd.Log, "|") != "Made ready for Path of Exile 2|Fixed: Nioh 3: wrong colors" {
		t.Errorf("graphics card: %s, %s, %q", g.State, g.Todo, g.Upd.Log)
	}
	if c := got["chipset/AMD B650 chipset"]; c.Upd == nil || c.Upd.State != "newer" || c.Upd.Ver != "8.11.26.148" || c.Upd.Date != "2026-12-03" {
		t.Errorf("chipset: %+v", c.Upd)
	} else if c.State != "ok" || len(c.Upd.Log) != 1 || len(c.Links) != 2 {
		t.Errorf("chipset: %s %q %v", c.State, c.Upd.Log, c.Links)
	}
	if w := got["net/MediaTek Wi-Fi 6E Wireless LAN Card"]; w.State != "watch" || !strings.Contains(w.Say, "2022") || w.Todo == "" {
		t.Errorf("an old driver with a newer one on offer still counts: %+v", w)
	}
	if o := got["other/PCI Encryption/Decryption Controller by AMD"]; o.State != "bad" || !strings.Contains(o.Todo, "Windows Update has") {
		t.Errorf("missing driver: %+v", o)
	}
}

// amdPage is AMD's release notes for 8.11.26.148, cut down to a few rows.
const amdPage = `<h2>Release Highlights</h2>
<ul><li>Bug fixes included.</li></ul>
<h2>Known Issues</h2>
<ul><li>On a non-English OS, some driver names may appear in English.</li></ul>
<table><tbody><tr><td>&nbsp;</td><td><b>Windows 10</b></td><td><b>Windows 11</b></td><td width="184"><b>Change Details</b></td></tr>
<tr><td width="267">AMD PCI Device Driver&nbsp;</td><td>1.0.0.90&nbsp;</td><td>1.0.0.90&nbsp;</td><td>No change&nbsp;</td></tr>
<tr><td width="267">AMD I2C Driver&nbsp;</td><td>1.2.0.134</td><td>1.2.0.134</td><td width="184">Bug fixes</td></tr>
<tr><td>AMD SFH I2C Driver&nbsp;</td><td>1.0.0.86</td><td>1.0.0.86</td><td>Bug fixes</td></tr>
<tr><td>AMD PSP Driver&nbsp;</td><td>5.53.0.0</td><td>5.53.0.0</td><td>Bug fixes</td></tr>
<tr><td>AMD PPM Provisioning File Driver&nbsp;</td><td>8.0.0.66</td><td>8.0.0.66</td><td>Bug fixes&nbsp;</td></tr>
<tr><td>AMD PMF-8000Series Driver&nbsp;</td><td>25.5.25.0</td><td>26.10.24.0</td><td>Bug fixes</td></tr></tbody></table>`

func TestDriverNotes(t *testing.T) {
	is := func(what string, got []string, want ...string) {
		t.Helper()
		if strings.Join(got, "|") != strings.Join(want, "|") {
			t.Errorf("%s: %q, want %q", what, got, want)
		}
	}
	is("AMD", amdLog(amdPage), "Bug fixes: I2C devices, security processor, processor power settings")
	is("AMD with something to say", amdLog(strings.Replace(amdPage, "Bug fixes included.", "Support for <b>new</b> chips &amp; boards", 1))[:1], "Support for new chips & boards")
	is("AMD, laptops only", amdLog(`Change Details</td></tr><tr><td>AMD PMF Driver</td><td>1</td><td>1</td><td>Bug fixes</td></tr></table>`), "Changes only for laptops and servers")
	is("AMD, another page", amdLog("<html>moved</html>"))
	nv := `<b>Game Ready for A &amp; B</b><br />Best.<b>Fixed Gaming Bugs</b><ul><li>One [1]</li> <li>Two [2, 3]</li></ul><b>Fixed General Bugs</b><ul><li>On certain notebooks, black screen [4]</li><li>Three</li><li>Four</li></ul>`
	is("NVIDIA", nvidiaLog(nv, "NVIDIA GeForce RTX 4070"), "Made ready for A & B", "Fixed: One", "Fixed: Two", "Fixed: Three")
	is("NVIDIA laptop", nvidiaLog(`<b>Fixed Bugs</b><li>On certain notebooks, black screen [4]</li>`, "NVIDIA GeForce RTX 4070 Laptop GPU"), "Fixed: On certain notebooks, black screen")
	is("NVIDIA, nothing", nvidiaLog("", "x"))
	if l := nvidiaLog("<b>Fixed</b><li>"+strings.Repeat("word ", 80)+"[5]</li>", "x"); len(l) != 1 || len([]rune(l[0])) > logRunes+10 || !strings.HasSuffix(l[0], "word…") {
		t.Errorf("long: %q", l)
	}
}
