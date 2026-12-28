//go:build windows

package app

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"net/netip"
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"lookylook/internal/decode"
	"lookylook/internal/win"
)

// Asking the home network, with nothing but ordinary Windows calls.

var (
	pResolve  = win.ArpDLL.NewProc("ResolveIpNetEntry2")
	pSendArp  = win.Iphlp.NewProc("SendARP")
	pNetTable = win.ArpDLL.NewProc("GetIpNetTable2")
	pFreeNet  = win.ArpDLL.NewProc("FreeMibTable")

	ws2       = win.Dll("ws2_32.dll")
	pSocket   = ws2.NewProc("socket")
	pSendTo   = ws2.NewProc("sendto")
	pRecvFrom = ws2.NewProc("recvfrom")
	pSockOpt  = ws2.NewProc("setsockopt")
	pCloseSk  = ws2.NewProc("closesocket")
)

type winNet struct {
	mu    sync.Mutex
	index uint32
	gate  gateFinder
	codes map[uintptr]int // how the address checks ended, for the report
	said  string
}

func homeIO() NetIO { return &winNet{} }

// Link picks the cable or Wi-Fi connection that leads to a router. A VPN is
// skipped: what's behind it isn't the home network.
func (w *winNet) Link() (*NetLink, error) {
	n := uint32(64 << 10)
	var b []byte
	for try := 0; ; try++ {
		b = win.Alloc(int(n))
		r, _, _ := win.ProcAdapters.Call(0, 0x80, 0, win.Addr(b), uintptr(unsafe.Pointer(&n)))
		if r == 0 {
			break
		}
		if r == 111 && try < 4 {
			n += 32 << 10
			continue
		}
		return nil, win.WinErr("GetAdaptersAddresses", r)
	}
	var l *NetLink
	best := uint32(math.MaxUint32)
	for a := win.Addr(b); a != 0; a = uintptr(win.Rd64(a + 8)) {
		typ, m := win.Rd32(a+100), win.Rd32(a+216)
		if win.Rd32(a+104) != 1 || typ != 6 && typ != 71 || win.Rd32(a+88) != 6 || m >= best {
			continue
		}
		var gw, me netip.Addr
		bits := 0
		for g := uintptr(win.Rd64(a + 208)); g != 0; g = uintptr(win.Rd64(g + 8)) {
			if ip := win.SockAddr(g + 16); ip.Is4() && !ip.IsUnspecified() && !gw.IsValid() {
				gw = ip
			}
		}
		for u := uintptr(win.Rd64(a + 24)); u != 0; u = uintptr(win.Rd64(u + 8)) {
			ip, p := win.SockAddr(u+16), int(*(*uint8)(win.Ptr(u + 56)))
			if ip.Is4() && gw.IsValid() && p > 0 && p < 32 && netip.PrefixFrom(ip, p).Contains(gw) {
				me, bits = ip, p
			}
		}
		if !gw.IsValid() || !me.IsValid() {
			continue
		}
		best = m
		mac := (*[6]byte)(win.Ptr(a + 80))
		l = &NetLink{Name: win.Wstr(uintptr(win.Rd64(a+72)), 200), Wifi: typ == 71, Me: me, Net: netip.PrefixFrom(me, bits), MAC: hex.EncodeToString(mac[:]), Router: gw, index: win.Rd32(a + 4)}
		for _, v := range []uint64{win.Rd64(a + 184), win.Rd64(a + 192)} {
			if v > 0 && v < 1<<50 && (l.Speed == 0 || int64(v) < l.Speed) {
				l.Speed = int64(v)
			}
		}
	}
	runtime.KeepAlive(b)
	if l == nil {
		return nil, nil
	}
	w.mu.Lock()
	w.index = l.index
	w.mu.Unlock()
	if l.RMAC = w.Known()[l.Router]; l.RMAC == "" {
		l.RMAC = sendArp(l.Router) // from Windows' own memory if it can, so the entry in use stays put
	}
	return l, nil
}

// Known reads the table in which Windows keeps who answered lately.
func (w *winNet) Known() map[netip.Addr]string {
	w.mu.Lock()
	ix := w.index
	w.mu.Unlock()
	out := map[netip.Addr]string{}
	var t uintptr
	if r, _, _ := pNetTable.Call(2, uintptr(unsafe.Pointer(&t))); r != 0 || t == 0 {
		return out
	}
	defer pFreeNet.Call(t)
	for i := uintptr(0); i < uintptr(win.Rd32(t)) && i < 20000; i++ {
		r := t + 8 + i*88
		if win.Rd32(r+28) != ix || win.Rd32(r+72) != 6 || win.Rd32(r+76) < 2 {
			continue
		}
		if m := macText((*[6]byte)(win.Ptr(r + 40))); m != "" {
			out[netip.AddrFrom4(*(*[4]byte)(win.Ptr(r + 4)))] = m
		}
	}
	return out
}

func macText(m *[6]byte) string {
	if *m == ([6]byte{}) || m[0]&1 != 0 { // nobody, or everybody
		return ""
	}
	return hex.EncodeToString(m[:])
}

// Arp makes Windows forget what it knew about an address and ask again, so
// an answer means the device is there now.
func (w *winNet) Arp(l *NetLink, ip netip.Addr) string {
	if pResolve.Find() != nil {
		return sendArp(ip)
	}
	row := win.Alloc(88)
	decode.Le.PutUint16(row, 2)
	a := ip.As4()
	copy(row[4:], a[:])
	decode.Le.PutUint32(row[28:], l.index)
	r, _, _ := pResolve.Call(win.Addr(row), 0)
	w.mu.Lock()
	if w.codes == nil {
		w.codes = map[uintptr]int{}
	}
	w.codes[r]++
	w.mu.Unlock()
	switch r {
	case 0:
		if decode.Le.Uint32(row[72:]) == 6 {
			return macText((*[6]byte)(row[40:46]))
		}
	case 1, 50, 120:
		return sendArp(ip)
	}
	return ""
}

func sendArp(ip netip.Addr) string {
	a := ip.As4()
	var m [8]byte
	n := uint32(6)
	r, _, _ := pSendArp.Call(uintptr(decode.Le.Uint32(a[:])), 0, uintptr(unsafe.Pointer(&m)), uintptr(unsafe.Pointer(&n)))
	if r != 0 || n != 6 {
		return ""
	}
	return macText((*[6]byte)(m[:6]))
}

func (w *winNet) Ping(ip netip.Addr) float32 {
	h, _, _ := win.ProcIcmpOpen.Call()
	if h == 0 || h == ^uintptr(0) {
		return -1
	}
	defer pIcmpClose.Call(h)
	return win.Ping(h, ip)
}

var pIcmpClose = win.Iphlp.NewProc("IcmpCloseHandle")

var startSockets = sync.OnceValue(func() error {
	var d syscall.WSAData
	return syscall.WSAStartup(0x202, &d)
})

// sayWin talks from a port that is never opened for listening, so Windows
// Firewall lets the answers in and has no reason to ask anything.
func sayWin(l *NetLink, msgs []msg, wait time.Duration, got func(netip.AddrPort, []byte)) error {
	if err := startSockets(); err != nil {
		return err
	}
	s, _, e := pSocket.Call(2, 2, 17)
	if s == ^uintptr(0) {
		return e
	}
	defer pCloseSk.Call(s)
	opt := func(level, name uintptr, v uint32) {
		pSockOpt.Call(s, level, name, uintptr(unsafe.Pointer(&v)), 4)
	}
	me := l.Me.As4()
	opt(0, 9, decode.Le.Uint32(me[:])) // questions to everybody leave through this connection
	opt(0, 10, 4)
	opt(0xffff, 0x1006, 250) // look up from waiting four times a second
	opt(0xffff, 0x1002, 1<<20)
	sent := 0
	for i, m := range msgs {
		var to [16]byte
		decode.Le.PutUint16(to[:], 2)
		be.PutUint16(to[2:], m.to.Port())
		a := m.to.Addr().As4()
		copy(to[4:], a[:])
		if r, _, _ := pSendTo.Call(s, win.Addr(m.b), uintptr(len(m.b)), 0, uintptr(unsafe.Pointer(&to)), 16); int32(r) == int32(len(m.b)) {
			sent++
		}
		if i%8 == 7 {
			time.Sleep(10 * time.Millisecond)
		}
	}
	if sent == 0 {
		return errors.New("nothing could be sent")
	}
	buf := make([]byte, 9000)
	for end := time.Now().Add(wait); time.Now().Before(end); {
		var from [16]byte
		n := uint32(16)
		r, _, e := pRecvFrom.Call(s, win.Addr(buf), uintptr(len(buf)), 0, uintptr(unsafe.Pointer(&from)), uintptr(unsafe.Pointer(&n)))
		if k := int32(r); k > 0 {
			got(netip.AddrPortFrom(netip.AddrFrom4([4]byte(from[4:8])), be.Uint16(from[2:])), buf[:k])
		} else if en, ok := e.(syscall.Errno); ok && en != 10060 && en != 10054 && en != 10040 {
			return e // not a timeout, and not a device saying "no such port"
		}
	}
	return nil
}

func (w *winNet) Clues(c context.Context, l *NetLink, ips []netip.Addr) map[netip.Addr]*Clue {
	return askAround(c, w.say, l, ips)
}

func (w *winNet) Gate(c context.Context, l *NetLink) (*Gate, error) { return w.gate.read(c, w.say, l) }

func (w *winNet) say(l *NetLink, msgs []msg, wait time.Duration, got func(netip.AddrPort, []byte)) error {
	n := 0
	err := sayWin(l, msgs, wait, func(a netip.AddrPort, b []byte) { n++; got(a, b) })
	w.mu.Lock()
	w.said = fmt.Sprintf("last questions %d, answers %d, error %v", len(msgs), n, err)
	w.mu.Unlock()
	return err
}

func (w *winNet) Diag() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return fmt.Sprintf("address checks by result %v, %s", w.codes, w.said)
}
