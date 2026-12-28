package main

import (
	"encoding/binary"
	"net/netip"
	"strings"
	"unicode/utf16"
)

// Decoders for the raw kernel events. Layouts checked against Microsoft's
// TraceEvent library and the Windows SDK. Kept free of Windows calls so they
// can be tested anywhere.

var le = binary.LittleEndian

type netEvent struct {
	pid    uint32
	size   uint32
	remote netip.Addr
	local  netip.Addr
	rport  uint16
	lport  uint16
	out    bool
}

func decodeNet(op uint8, b []byte) (netEvent, bool) {
	var e netEvent
	switch op {
	case 10, 11:
		if len(b) < 20 {
			return e, false
		}
		e.remote = netip.AddrFrom4([4]byte(b[8:12]))
		e.local = netip.AddrFrom4([4]byte(b[12:16]))
		e.rport, e.lport = binary.BigEndian.Uint16(b[16:]), binary.BigEndian.Uint16(b[18:])
	case 26, 27:
		if len(b) < 44 {
			return e, false
		}
		e.remote = netip.AddrFrom16([16]byte(b[8:24])).Unmap()
		e.local = netip.AddrFrom16([16]byte(b[24:40])).Unmap()
		e.rport, e.lport = binary.BigEndian.Uint16(b[40:]), binary.BigEndian.Uint16(b[42:])
	default:
		return e, false
	}
	e.pid, e.size = le.Uint32(b), le.Uint32(b[4:])
	e.out = op == 10 || op == 26
	return e, true
}

type diskEvent struct {
	disk, size, tid uint32
	resp            int64 // QPC ticks
}

func decodeDisk(b []byte) (diskEvent, bool) {
	if len(b) < 48 {
		return diskEvent{}, false
	}
	e := diskEvent{disk: le.Uint32(b), size: le.Uint32(b[8:]), resp: int64(le.Uint64(b[40:]))}
	if len(b) >= 52 {
		e.tid = le.Uint32(b[48:])
	}
	return e, true
}

func decodeDpc(b []byte) (start int64, routine uint64, ok bool) {
	if len(b) < 16 {
		return 0, 0, false
	}
	return int64(le.Uint64(b)), le.Uint64(b[8:]), true
}

type procEvent struct {
	pid, ppid uint32
	exe, cmd  string
}

func decodeProc(ver uint8, b []byte) (procEvent, bool) {
	var e procEvent
	if ver < 3 || len(b) < 40 {
		return e, false
	}
	e.pid, e.ppid = le.Uint32(b[8:]), le.Uint32(b[12:])
	o := 32
	if ver >= 4 {
		o = 36
	}
	if len(b) < o+4 {
		return e, false
	}
	if le.Uint32(b[o:]) == 0 {
		o += 4
	} else {
		if len(b) < o+18 {
			return e, false
		}
		o += 16 + 8 + 4*int(b[o+17])
	}
	if o >= len(b) {
		return e, false
	}
	i := o
	for i < len(b) && b[i] != 0 {
		i++
	}
	e.exe = string(b[o:i])
	if i+1 < len(b) {
		e.cmd, _ = utf16z(b[i+1:])
	}
	return e, true
}

// utf16z reads a zero-terminated UTF-16 string and says how many bytes it used.
func utf16z(b []byte) (string, int) {
	var u []uint16
	i := 0
	for ; i+1 < len(b); i += 2 {
		c := le.Uint16(b[i:])
		if c == 0 {
			i += 2
			break
		}
		u = append(u, c)
	}
	return string(utf16.Decode(u)), i
}

// decodeDNS reads "name was looked up, these addresses came back" (event 3008).
func decodeDNS(b []byte) (name string, ips []netip.Addr) {
	name, n := utf16z(b)
	if n+16 > len(b) {
		return name, nil
	}
	res, _ := utf16z(b[n+16:])
	for _, p := range strings.Split(res, ";") {
		if a, err := netip.ParseAddr(strings.TrimSpace(p)); err == nil {
			ips = append(ips, a.Unmap())
		}
	}
	return name, ips
}
