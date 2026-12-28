//go:build windows

package app

import (
	"bytes"
	"net/netip"
	"os"
	"syscall"
	"testing"
	"time"
	"unicode/utf16"
	"unsafe"

	"lookylook/internal/decode"
	"lookylook/internal/model"
	"lookylook/internal/win"
)

func TestSealOnWindows(t *testing.T) {
	k := []byte("sk-something-secret-0123456789")
	s, err := keySealer.Seal(append([]byte(nil), k...))
	if err != nil || bytes.Contains(s, k) {
		t.Fatalf("seal: %v", err)
	}
	b, err := keySealer.Unseal(s)
	if err != nil || !bytes.Equal(b, k) {
		t.Fatalf("unseal: %q %v", b, err)
	}
	if _, err := keySealer.Unseal([]byte("not a sealed key")); err == nil {
		t.Fatal("nonsense was accepted")
	}
}

func TestDevicesOnWindows(t *testing.T) {
	set, _, _ := pDevList.Call(0, 0, 0, 6)
	r := &devReader{set: set, info: win.Alloc(32), key: win.Alloc(24), buf: win.Alloc(8192)}
	n, named := 0, 0
	for i := 0; ; i++ {
		clear(r.info)
		decode.Le.PutUint32(r.info, 32)
		if ok, _, _ := pDevEnum.Call(set, uintptr(i), win.Addr(r.info)); ok == 0 {
			break
		}
		n++
		if r.text(9, 7) != "" {
			named++
		}
		t.Logf("%q class %q hw %q svc %q driver %q %q", model.FirstNonEmpty(r.text(14, 0xC), r.text(2, 0)), r.text(9, 7), r.list(gDevice, 3), r.text(6, 4), r.str(gDriver, 3), r.text(11, 9))
		if i == 0 {
			ok, _, e := pDevProp.Call(set, win.Addr(r.info), win.Addr(r.key), win.Addr(r.buf[8000:]), win.Addr(r.buf), 4000, win.Addr(r.buf[8100:]), 0)
			t.Logf("newer call: %d %v", ok, e)
		}
	}
	pDevFree.Call(set)
	if n == 0 || named == 0 {
		t.Fatalf("%d devices, %d with a class", n, named)
	}
	hw, err := readHardware()
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%d shown, %d plain, board %+v, memory %+v", len(hw.Devices), hw.Plain, hw.Board, hw.RAM)
}

func TestAidaText(t *testing.T) {
	x := `<pwr><id>PCPUPKG</id><label>CPU Package</label><value>43.21</value></pwr>`
	one := append([]byte(x), 0, 0, 7, 7)
	var two []byte
	for _, u := range utf16.Encode([]rune(x)) {
		two = append(two, byte(u), byte(u>>8))
	}
	two = append(two, 0, 0, 7, 7)
	for _, b := range [][]byte{one, two} {
		if s := aidaText(b); s != x || parseWatts(s) != 43.21 {
			t.Errorf("%q", s)
		}
	}
}

func TestShowRefuses(t *testing.T) {
	a := &app{}
	for _, c := range [][2]string{{"folder", `C:\nope\nothing.exe`}, {"folder", `C:\x" /c calc.exe`}, {"device", "x\"\r\n"}} {
		if a.Show(c[0], c[1]) == nil {
			t.Errorf("opened %q", c[1])
		}
	}
	_ = syscall.EINVAL
}

// Writes made-up driver facts into Wine's registry and reads them back through
// the same calls the app uses. Never does this on a real PC.
func TestDriverFacts(t *testing.T) {
	if win.Ntdll.NewProc("wine_get_version").Find() != nil {
		t.Skip("only under Wine")
	}
	put := setupapi.NewProc("SetupDiSetDevicePropertyW")
	set, _, _ := pDevList.Call(0, 0, 0, 6)
	defer pDevFree.Call(set)
	r := &devReader{set: set, info: win.Alloc(32), key: win.Alloc(24), buf: win.Alloc(8192)}
	wide := func(s string) []byte {
		var b []byte
		for _, u := range append(utf16.Encode([]rune(s)), 0) {
			b = append(b, byte(u), byte(u>>8))
		}
		return b
	}
	when := int64(1785888000000) // 5 August 2026
	ft := make([]byte, 8)
	decode.Le.PutUint64(ft, uint64((when+11644473600000)*10000))
	done := false
	for i := 0; !done; i++ {
		clear(r.info)
		decode.Le.PutUint32(r.info, 32)
		if ok, _, _ := pDevEnum.Call(set, uintptr(i), win.Addr(r.info)); ok == 0 {
			t.Fatal("no display adapter")
		}
		if r.text(9, 7) != "Display" {
			continue
		}
		done = true
		for _, x := range []struct {
			pid uint32
			typ uintptr
			b   []byte
		}{{3, 0x12, wide("32.0.16.2147")}, {9, 0x12, wide("NVIDIA")}, {2, 0x10, ft}} {
			*(*win.Guid)(unsafe.Pointer(&r.key[0])) = gDriver
			decode.Le.PutUint32(r.key[16:], x.pid)
			b := win.Alloc(len(x.b))
			copy(b, x.b)
			if ok, _, e := put.Call(set, win.Addr(r.info), win.Addr(r.key), x.typ, win.Addr(b), uintptr(len(b)), 0); ok == 0 {
				t.Fatal(e)
			}
		}
	}
	hw, err := readHardware()
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range hw.Devices {
		if d.Kind == "gpu" {
			if d.Ver != "32.0.16.2147" || d.From != "NVIDIA" || d.Date != when || nvVersion(d.Ver) != "621.47" {
				t.Fatalf("%+v", d)
			}
			t.Logf("%+v", d)
			return
		}
	}
	t.Fatal("the graphics card is not in the list")
}

func TestNetOnWindows(t *testing.T) {
	w := &winNet{}
	l, err := w.Link()
	t.Logf("link %+v err %v", l, err)
	t.Logf("known %v", w.Known())
	if l != nil && win.StandIn("arp:iphlpapi.dll") != "" && (l.Name != "Ethernet" || l.RMAC != "c0c9e3000001" || l.Speed != 1e9 || l.Net.Bits() != 24 || l.MAC != "047c16000105" || len(w.Known()) != 2 || l.index != 14) {
		t.Fatal("the adapter was misread")
	}
	if l == nil {
		me := netip.MustParseAddr("192.168.77.5")
		l = &NetLink{Me: me, Net: netip.PrefixFrom(me, 24), Router: netip.MustParseAddr("192.168.77.1"), index: 1}
	}
	if win.StandIn("arp:iphlpapi.dll") != "" {
		at := func(n byte) netip.Addr { a := l.Me.As4(); a[3] = n; return netip.AddrFrom4(a) }
		if m := w.Arp(l, at(20)); m != "f0f6c1000020" {
			t.Fatalf("%q", m)
		}
		if m := w.Arp(l, at(21)); m != "" {
			t.Fatalf("%q", m)
		}
	}
	t.Log(w.Diag())
	t.Logf("ping itself %v ms, ping nobody %v", w.Ping(netip.MustParseAddr("127.0.0.1")), w.Ping(netip.MustParseAddr("192.0.2.250")))
}

// The raw sockets, against a real device-like responder on this machine.
func TestSayOnWindows(t *testing.T) {
	if os.Getenv("BB_ECHO") == "" {
		t.Skip("needs a UDP echo on port 47999")
	}
	p := uint16(47999)
	me := netip.MustParseAddr("127.0.0.1")
	n := 0
	t0 := time.Now()
	// The closed port answers "no such port", which must not end the listening.
	err := sayWin(&NetLink{Me: me}, []msg{{netip.AddrPortFrom(me, 9), []byte("x")}, {netip.AddrPortFrom(me, p), []byte("one")}, {netip.AddrPortFrom(me, p), []byte("two")}}, 900*time.Millisecond, func(f netip.AddrPort, b []byte) {
		if f.Addr() != me || f.Port() != p || string(b) != "re:one" && string(b) != "re:two" {
			t.Errorf("%v %q", f, b)
		}
		n++
	})
	if err != nil || n != 2 || time.Since(t0) < 800*time.Millisecond || time.Since(t0) > 3*time.Second {
		t.Fatalf("%d answers, %v, %v", n, err, time.Since(t0))
	}
}

// Every switch must do what it says, and undo must leave no trace.
func TestSwitches(t *testing.T) {
	w := tuneIO(func() (*Hardware, error) { return nil, nil })
	for id, s := range tuneSpots {
		s.drop()
		for _, before := range []string{"", s.want, "1"} {
			if id == "windowed" && before != "" {
				before = "VRROptimizeEnable=1;" + windowedKey + "=0;"
			}
			if before != "" {
				if err := s.write(before); err != nil {
					t.Fatal(id, err)
				}
			}
			p, err := w.Switch(id)
			if err != nil || p.Had != (before != "") {
				t.Fatalf("%s: %+v %v", id, p, err)
			}
			if id == "windowed" {
				if getPref(s.read(), windowedKey) != "1" || before != "" && getPref(s.read(), "VRROptimizeEnable") != "1" {
					t.Errorf("windowed: %q", s.read())
				}
			} else if s.read() != s.want {
				t.Errorf("%s: %q, want %q", id, s.read(), s.want)
			}
			if err := w.Restore(id, p); err != nil {
				t.Fatal(id, err)
			}
			if s.read() != before || s.has() != (before != "") {
				t.Errorf("%s: undo left %q, it was %q", id, s.read(), before)
			}
			s.drop()
		}
	}
	if _, err := w.Switch("guard"); err == nil {
		t.Error("switched off a protection")
	}
	g, ok := planGUID(planBalanced)
	if !ok || g[0] != 0x22 || g[3] != 0x38 || g[8] != 0x96 || g[15] != 0x2e {
		t.Errorf("%x", g)
	}
}

func TestFacts(t *testing.T) {
	f, err := tuneIO(func() (*Hardware, error) {
		return &Hardware{Board: Board{Maker: "X"}, RAM: RAM{Type: "DDR5", Sticks: []Stick{{32, 6000, 4800, "", ""}, {32, 5600, 4800, "", ""}}}}, nil
	}).Facts()
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%+v", *f)
	if f.RAMNow != 4800 || f.RAMRated != 5600 || len(f.Disks) == 0 || f.Boot == 0 {
		t.Errorf("%+v", *f)
	}
	if len(f.Screens) == 0 || f.Screens[0].W == 0 || f.Screens[0].Max < f.Screens[0].Hz {
		t.Errorf("screens: %+v", f.Screens)
	}
	if win.StandIn("nvml.dll") != "" && (f.Bar != 256 || f.Lanes != 8 || f.LanesMax != 16 || f.VRAM == 0) {
		t.Errorf("card: %+v", *f)
	}
}
