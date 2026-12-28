//go:build windows

package record

import (
	"fmt"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"lookylook/internal/decode"
	"lookylook/internal/win"
)

// Windows' own event tracing: the same feed that Microsoft's performance tools
// use. Two sessions, one for the kernel (disk, network, drivers, new programs)
// and one for games' frames and website lookups.

var (
	pStartTrace   = win.Trace.NewProc("StartTraceW")
	pControlTrace = win.Trace.NewProc("ControlTraceW")
	pEnableTrace  = win.Trace.NewProc("EnableTraceEx2")
	pOpenTrace    = win.Trace.NewProc("OpenTraceW")
	pProcessTrace = win.Trace.NewProc("ProcessTrace")
	pCloseTrace   = win.Trace.NewProc("CloseTrace")
)

var (
	gDisk    = win.NewGuid(0x3d6fa8d4, 0xfe05, 0x11d0, [8]byte{0x9d, 0xda, 0, 0xc0, 0x4f, 0xd7, 0xba, 0x7c})
	gProcess = win.NewGuid(0x3d6fa8d0, 0xfe05, 0x11d0, [8]byte{0x9d, 0xda, 0, 0xc0, 0x4f, 0xd7, 0xba, 0x7c})
	gTcp     = win.NewGuid(0x9a280ac0, 0xc8e0, 0x11d1, [8]byte{0x84, 0xe2, 0, 0xc0, 0x4f, 0xb9, 0x98, 0xa2})
	gUdp     = win.NewGuid(0xbf3a50c5, 0xa9c9, 0x4988, [8]byte{0xa0, 0x05, 0x2d, 0xf0, 0xb7, 0xc8, 0x0f, 0x80})
	gPerf    = win.NewGuid(0xce1dbfb4, 0x137e, 0x4da6, [8]byte{0x87, 0xb0, 0x3f, 0x59, 0xaa, 0x10, 0x2c, 0xbc})
	gDxgi    = win.NewGuid(0xca11c036, 0x0102, 0x4a2d, [8]byte{0xa6, 0xad, 0xf0, 0x3c, 0xfe, 0xd5, 0xd3, 0xc9})
	gD3d9    = win.NewGuid(0x783aca0a, 0x790e, 0x4d7f, [8]byte{0x84, 0x51, 0xaa, 0x85, 0x05, 0x11, 0xc6, 0xb9})
	gDxgk    = win.NewGuid(0x802ec45a, 0x1e99, 0x4b83, [8]byte{0x99, 0x20, 0x87, 0xc9, 0x82, 0x77, 0xba, 0x9d})
	gDns     = win.NewGuid(0x1c95126e, 0x7eea, 0x49a9, [8]byte{0xa3, 0xfe, 0xa3, 0x78, 0xb0, 0x3d, 0xdb, 0x4d})
)

const (
	flagProcess  = 0x1
	flagDpc      = 0x20
	flagIntr     = 0x40
	flagDiskIO   = 0x100
	flagTcpip    = 0x10000
	modeRealTime = 0x100
	modeSystem   = 0x02000000
)

type traceSession struct {
	name   string
	handle uint64
	props  []byte
	reader uint64
	events atomic.Int64
	mu     sync.Mutex
	closed bool
}

func traceProps(name string, id win.Guid, mode, flags uint32) []byte {
	b := make([]byte, 120+1024)
	decode.Le.PutUint32(b[0:], uint32(len(b)))
	*(*win.Guid)(unsafe.Pointer(&b[24])) = id
	decode.Le.PutUint32(b[40:], 1) // QPC clock
	decode.Le.PutUint32(b[44:], 0x20000)
	decode.Le.PutUint32(b[48:], 128) // KB per buffer
	decode.Le.PutUint32(b[52:], 24)
	decode.Le.PutUint32(b[56:], 96)
	decode.Le.PutUint32(b[64:], mode)
	decode.Le.PutUint32(b[68:], 1)
	decode.Le.PutUint32(b[72:], flags)
	decode.Le.PutUint32(b[116:], 120)
	return b
}

func startSession(name string, id win.Guid, mode, flags uint32) (*traceSession, error) {
	s := &traceSession{name: name}
	for try := 0; try < 2; try++ {
		s.props = traceProps(name, id, mode, flags)
		r, _, _ := pStartTrace.Call(uintptr(unsafe.Pointer(&s.handle)), win.At(win.UTF16(name)), uintptr(unsafe.Pointer(&s.props[0])))
		if r == 0 {
			return s, nil
		}
		if r == 183 && try == 0 { // left over from a crash
			p := traceProps(name, id, mode, 0)
			pControlTrace.Call(0, win.At(win.UTF16(name)), uintptr(unsafe.Pointer(&p[0])), 1)
			time.Sleep(200 * time.Millisecond)
			continue
		}
		switch r {
		case 5:
			return nil, fmt.Errorf("needs administrator rights")
		case 1450:
			return nil, fmt.Errorf("Windows has no trace slots left. Close other monitoring tools and restart LookyLook")
		}
		return nil, win.WinErr("StartTrace", r)
	}
	return nil, fmt.Errorf("another copy is holding the trace")
}

func (s *traceSession) control(code uintptr) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	p := traceProps(s.name, win.Guid{}, 0, 0)
	pControlTrace.Call(uintptr(s.handle), 0, uintptr(unsafe.Pointer(&p[0])), code)
	if code == 1 {
		s.closed = true
	}
}

func (s *traceSession) Stop() { s.control(1) }

// enable turns on a provider, limited to the event numbers we read.
func (s *traceSession) enable(g win.Guid, keywords uint64, ids ...uint16) error {
	f := win.Alloc(4 + 2*len(ids))
	f[0] = 1
	decode.Le.PutUint16(f[2:], uint16(len(ids)))
	for i, id := range ids {
		decode.Le.PutUint16(f[4+2*i:], id)
	}
	fd := win.Alloc(16)
	decode.Le.PutUint64(fd, uint64(win.Addr(f)))
	decode.Le.PutUint32(fd[8:], uint32(len(f)))
	decode.Le.PutUint32(fd[12:], 0x80000200)
	pb := win.Alloc(48)
	decode.Le.PutUint32(pb, 2)
	decode.Le.PutUint64(pb[32:], uint64(win.Addr(fd)))
	decode.Le.PutUint32(pb[40:], 1)
	r, _, _ := pEnableTrace.Call(uintptr(s.handle), uintptr(unsafe.Pointer(&g)), 1, 5, uintptr(keywords), 0, 0, uintptr(unsafe.Pointer(&pb[0])))
	runtime.KeepAlive(f)
	runtime.KeepAlive(fd)
	if r != 0 {
		// Older Windows without event filters: take everything and sort it here.
		r, _, _ = pEnableTrace.Call(uintptr(s.handle), uintptr(unsafe.Pointer(&g)), 1, 5, uintptr(keywords), 0, 0, 0)
	}
	if r != 0 {
		return win.WinErr("EnableTrace", r)
	}
	return nil
}

// event is one trace record, valid only during the callback.
type event struct {
	prov     *win.Guid
	id       uint16
	ver, op  uint8
	pid, tid uint32
	ts       int64
	data     []byte
}

// read delivers events until the session stops. It blocks.
func (s *traceSession) read(fn func(*event)) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	name := win.UTF16(s.name)
	lf := win.Alloc(448) // EVENT_TRACE_LOGFILEW
	base := win.Addr(lf)
	*(*uintptr)(win.Ptr(base + 8)) = win.At(name)
	*(*uint32)(win.Ptr(base + 28)) = 0x100 | 0x10000000 | 0x1000
	var ev event
	*(*uintptr)(win.Ptr(base + 424)) = syscall.NewCallback(func(rec uintptr) uintptr {
		n := int(win.Rd16(rec + 86))
		ud := *(*uintptr)(win.Ptr(rec + 96))
		ev = event{prov: (*win.Guid)(win.Ptr(rec + 24)), id: win.Rd16(rec + 40), ver: *(*uint8)(win.Ptr(rec + 42)), op: *(*uint8)(win.Ptr(rec + 45)),
			tid: win.Rd32(rec + 8), pid: win.Rd32(rec + 12), ts: int64(win.Rd64(rec + 16))}
		if ud != 0 && n > 0 {
			ev.data = unsafe.Slice((*byte)(win.Ptr(ud)), n)
		}
		s.events.Add(1)
		safely(func() { fn(&ev) })
		return 0
	})
	h, _, e := pOpenTrace.Call(base)
	if uint64(h) == ^uint64(0) {
		return fmt.Errorf("OpenTrace: %v", e)
	}
	s.reader = uint64(h)
	r, _, _ := pProcessTrace.Call(uintptr(unsafe.Pointer(&s.reader)), 1, 0, 0)
	pCloseTrace.Call(h)
	runtime.KeepAlive(lf)
	runtime.KeepAlive(name)
	if r != 0 {
		return win.WinErr("ProcessTrace", r)
	}
	return nil
}

func safely(f func()) {
	defer func() { recover() }()
	f()
}

// flushEvery pushes half-full buffers through so the page stays close to live.
func (s *traceSession) flushEvery(d time.Duration, stop <-chan struct{}) {
	t := time.NewTicker(d)
	defer t.Stop()
	for {
		select {
		case <-stop:
			return
		case <-t.C:
			s.control(3)
		}
	}
}
