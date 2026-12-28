package decode

import (
	"encoding/binary"
	"net/netip"
	"strings"
	"unicode/utf16"
)

// Decoders for the raw kernel events. Layouts checked against Microsoft's
// TraceEvent library and the Windows SDK. Kept free of Windows calls so they
// can be tested anywhere.

var Le = binary.LittleEndian

type netEvent struct {
	Pid    uint32
	Size   uint32
	Remote netip.Addr
	Local  netip.Addr
	Rport  uint16
	Lport  uint16
	Out    bool
}

func Net(op uint8, b []byte) (netEvent, bool) {
	var e netEvent
	switch op {
	case 10, 11:
		if len(b) < 20 {
			return e, false
		}
		e.Remote = netip.AddrFrom4([4]byte(b[8:12]))
		e.Local = netip.AddrFrom4([4]byte(b[12:16]))
		e.Rport, e.Lport = binary.BigEndian.Uint16(b[16:]), binary.BigEndian.Uint16(b[18:])
	case 26, 27:
		if len(b) < 44 {
			return e, false
		}
		e.Remote = netip.AddrFrom16([16]byte(b[8:24])).Unmap()
		e.Local = netip.AddrFrom16([16]byte(b[24:40])).Unmap()
		e.Rport, e.Lport = binary.BigEndian.Uint16(b[40:]), binary.BigEndian.Uint16(b[42:])
	default:
		return e, false
	}
	e.Pid, e.Size = Le.Uint32(b), Le.Uint32(b[4:])
	e.Out = op == 10 || op == 26
	return e, true
}

type diskEvent struct {
	Disk, Size, Tid uint32
	Resp            int64 // QPC ticks
}

func Disk(b []byte) (diskEvent, bool) {
	if len(b) < 48 {
		return diskEvent{}, false
	}
	e := diskEvent{Disk: Le.Uint32(b), Size: Le.Uint32(b[8:]), Resp: int64(Le.Uint64(b[40:]))}
	if len(b) >= 52 {
		e.Tid = Le.Uint32(b[48:])
	}
	return e, true
}

func Dpc(b []byte) (start int64, routine uint64, ok bool) {
	if len(b) < 16 {
		return 0, 0, false
	}
	return int64(Le.Uint64(b)), Le.Uint64(b[8:]), true
}

type ProcEvent struct {
	Pid, Ppid uint32
	Exe, Cmd  string
}

func Proc(ver uint8, b []byte) (ProcEvent, bool) {
	var e ProcEvent
	if ver < 3 || len(b) < 40 {
		return e, false
	}
	e.Pid, e.Ppid = Le.Uint32(b[8:]), Le.Uint32(b[12:])
	o := 32
	if ver >= 4 {
		o = 36
	}
	if len(b) < o+4 {
		return e, false
	}
	if Le.Uint32(b[o:]) == 0 {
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
	e.Exe = string(b[o:i])
	if i+1 < len(b) {
		e.Cmd, _ = utf16z(b[i+1:])
	}
	return e, true
}

// utf16z reads a zero-terminated UTF-16 string and says how many bytes it used.
func utf16z(b []byte) (string, int) {
	var u []uint16
	i := 0
	for ; i+1 < len(b); i += 2 {
		c := Le.Uint16(b[i:])
		if c == 0 {
			i += 2
			break
		}
		u = append(u, c)
	}
	return string(utf16.Decode(u)), i
}

// DNS reads "name was looked up, these addresses came back" (event 3008).
func DNS(b []byte) (name string, ips []netip.Addr) {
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
