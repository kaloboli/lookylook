package app

import (
	"net/netip"
	"testing"
	"unicode/utf16"

	"lookylook/internal/model"
)

func u16b(s string) []byte {
	var b []byte
	for _, c := range append(utf16.Encode([]rune(s)), 0) {
		b = append(b, byte(c), byte(c>>8))
	}
	return b
}

func TestDecoders(t *testing.T) {
	b := make([]byte, 40)
	le.PutUint32(b, 4242)
	le.PutUint32(b[4:], 1500)
	copy(b[8:], []byte{203, 0, 113, 9})
	copy(b[12:], []byte{192, 168, 1, 5})
	b[16], b[17] = 0x01, 0xBB
	b[18], b[19] = 0xC0, 0x01
	e, ok := decodeNet(10, b)
	if !ok || e.pid != 4242 || e.size != 1500 || e.remote.String() != "203.0.113.9" || e.rport != 443 || e.lport != 49153 || !e.out {
		t.Errorf("v4 %+v", e)
	}
	b6 := make([]byte, 60)
	le.PutUint32(b6, 7)
	le.PutUint32(b6[4:], 99)
	r6 := netip.MustParseAddr("2001:db8::9").As16()
	copy(b6[8:], r6[:])
	b6[40], b6[41] = 0x01, 0xBB
	if e, ok := decodeNet(27, b6); !ok || e.remote.String() != "2001:db8::9" || e.rport != 443 || e.out {
		t.Errorf("v6 %+v", e)
	}
	d := make([]byte, 56)
	le.PutUint32(d[8:], 65536)
	le.PutUint64(d[40:], 12345)
	le.PutUint32(d[48:], 888)
	if e, _ := decodeDisk(d); e.size != 65536 || e.resp != 12345 || e.tid != 888 {
		t.Errorf("disk %+v", e)
	}
	p := make([]byte, 36)
	le.PutUint32(p[8:], 1000)
	le.PutUint32(p[12:], 900)
	sid := make([]byte, 16+8+4*5)
	le.PutUint64(sid, 0xffff1234)
	sid[16], sid[17] = 1, 5
	p = append(append(append(p, sid...), []byte("powershell.exe\x00")...), u16b(`powershell -NoProfile "x"`)...)
	if e, ok := decodeProc(4, p); !ok || e.pid != 1000 || e.ppid != 900 || e.exe != "powershell.exe" || e.cmd != `powershell -NoProfile "x"` {
		t.Errorf("proc %+v", e)
	}
	n := append(u16b("eu.example.net"), make([]byte, 16)...)
	n = append(n, u16b("type:  5 cdn.example.net;203.0.113.9;::ffff:203.0.113.10;")...)
	if name, ips := decodeDNS(n); name != "eu.example.net" || len(ips) != 2 || ips[1].String() != "203.0.113.10" {
		t.Errorf("dns %v %v", name, ips)
	}
}

func TestAggBuildsAGameTick(t *testing.T) {
	a := NewAgg()
	a.appOf = func(p uint32) string { return map[uint32]string{10: "game", 20: "av", 4: "sys"}[p] }
	a.hostOf = func(netip.Addr) string { return "host" }
	a.hasDisk = func() bool { return true }
	ms := float64(1_000_000)
	var last *model.Tick
	for s := int64(1000); s < 1012; s++ {
		for ms < float64(s*1000+1000) {
			ms += 7
			if s == 1010 && ms >= 1010500 && ms < 1010507 {
				ms += 180 // one long frame
			}
			a.Present(ms, frameKey{10, 1})
			a.Present(ms, frameKey{20, 9}) // a background program drawing too
		}
		for q := int64(0); q < 4; q++ {
			c := float32(10)
			if s == 1010 && q == 2 {
				c = 60
			}
			a.Quarter(quarter{ms: s*1000 + q*250, dt: .25, cpu: 20, cores: []float32{100, 5}, procs: []procDelta{{pid: 10, app: "game", cpu: 8, mem: 100}, {pid: 20, app: "av", cpu: c, mem: 50}}})
		}
		a.Sys(s*1000, &sysSnap{fg: 10, mem: 1, memTot: 2})
		a.Disk(s*1000+10, 20, 4096, false, 3.3, 0)
		a.Net(s*1000+10, connKey{10, netip.MustParseAddr("203.0.113.9"), 443, false}, 1000, 50)
		if k := a.Finish(s); k == nil {
			t.Fatal("nil tick")
		} else if s == 1010 {
			last = k
		}
	}
	if last.Game != "game" || last.FPS < 100 || len(last.Hit) != 2 || last.Hit[1] < 180 {
		t.Errorf("frames: game=%q fps=%v hits=%v", last.Game, last.FPS, last.Hit)
	}
	for _, x := range last.Apps {
		if x.K == "av" && (x.P != 60 || x.C != 22.5 || x.R != 4096 || x.L != 3.3) {
			t.Errorf("av %+v", x)
		}
		if x.K == "game" && (x.I != 1000 || x.O != 50 || x.N != 1) {
			t.Errorf("game %+v", x)
		}
	}
	if len(last.Conns) != 1 || last.Conns[0].H != "host" {
		t.Errorf("conns %+v", last.Conns)
	}
	if last.Core != 100 || last.CPU != 20 {
		t.Errorf("cpu %v %v", last.CPU, last.Core)
	}
}
