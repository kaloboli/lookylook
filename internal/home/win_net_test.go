//go:build windows

package home

import (
	"net/netip"
	"os"
	"testing"
	"time"

	"lookylook/internal/win"
)

func TestNetOnWindows(t *testing.T) {
	w := &WinNet{}
	l, err := w.Link()
	t.Logf("link %+v err %v", l, err)
	t.Logf("known %v", w.Known())
	if l != nil && win.StandIn("arp:iphlpapi.dll") != "" && (l.Name != "Ethernet" || l.RMAC != "c0c9e3000001" || l.Speed != 1e9 || l.Net.Bits() != 24 || l.MAC != "047c16000105" || len(w.Known()) != 2 || l.Index != 14) {
		t.Fatal("the adapter was misread")
	}
	if l == nil {
		me := netip.MustParseAddr("192.168.77.5")
		l = &NetLink{Me: me, Net: netip.PrefixFrom(me, 24), Router: netip.MustParseAddr("192.168.77.1"), Index: 1}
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
