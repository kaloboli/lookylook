//go:build windows

package win

import (
	"net/netip"
	"runtime"
	"unsafe"

	"lookylook/internal/decode"
	"lookylook/internal/model"
)

func SockAddr(p uintptr) netip.Addr {
	if p == 0 {
		return netip.Addr{}
	}
	sa := Rd64(p)
	if sa == 0 {
		return netip.Addr{}
	}
	switch Rd16(uintptr(sa)) {
	case 2:
		return netip.AddrFrom4(*(*[4]byte)(Ptr(uintptr(sa) + 4)))
	case 23:
		return netip.AddrFrom16(*(*[16]byte)(Ptr(uintptr(sa) + 8))).Unmap()
	}
	return netip.Addr{}
}

var icmpDLL = Dll("icmp:iphlpapi.dll")

var ProcIcmpOpen = icmpDLL.NewProc("IcmpCreateFile")

var (
	ProcIcmpSend = icmpDLL.NewProc("IcmpSendEcho")
)

// Ping returns the round trip in ms with finer steps than Windows' whole numbers, or -1 when lost.
func Ping(h uintptr, to netip.Addr) float32 { return PingFor(h, to, 950) }

func PingFor(h uintptr, to netip.Addr, wait uint32) float32 {
	v, st, _ := Echo(h, to, wait, 0)
	if st != 0 {
		return -1
	}
	return v
}

// Echo sends one ping that may pass at most ttl routers, or as many as it
// needs when ttl is 0. It returns Windows' own status code and who answered.
func Echo(h uintptr, to netip.Addr, wait uint32, ttl uint8) (ms float32, status uint32, from netip.Addr) {
	a := to.As4()
	data := [8]byte{'b', 'l', 'a', 'c', 'k', 'b', 'o', 'x'}
	reply := make([]byte, 256)
	var o uintptr
	opt := Alloc(16)
	if ttl > 0 {
		opt[0] = ttl
		o = Addr(opt)
	}
	t0 := Qpc()
	r, _, _ := ProcIcmpSend.Call(h, uintptr(decode.Le.Uint32(a[:])), uintptr(unsafe.Pointer(&data[0])), 8, o, uintptr(unsafe.Pointer(&reply[0])), 256, uintptr(wait))
	el := float32(float64(Qpc()-t0) / float64(Qpf) * 1000)
	runtime.KeepAlive(opt)
	status = decode.Le.Uint32(reply[4:])
	from = netip.AddrFrom4([4]byte(reply[:4]))
	if r == 0 && status == 0 {
		status = 11010 // nothing came back in time
	}
	return max(model.R1(el), .1), status, from
}

var ArpDLL = Dll("arp:iphlpapi.dll")

var ProcAdapters = ArpDLL.NewProc("GetAdaptersAddresses")

const TtlExpired = 11013
