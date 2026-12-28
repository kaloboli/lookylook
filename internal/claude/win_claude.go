//go:build windows

package claude

import (
	"errors"
	"runtime"
	"syscall"
	"unsafe"

	"lookylook/internal/decode"
	"lookylook/internal/win"
)

var (
	pProtect   = win.Crypt32.NewProc("CryptProtectData")
	pUnprotect = win.Crypt32.NewProc("CryptUnprotectData")
)

// dpapi encrypts with the signed-in Windows account, so the file is useless to
// anyone else and on any other PC.
type dpapi struct{}

var KeySealer Sealer = dpapi{}

func (dpapi) Seal(b []byte) ([]byte, error)   { return dpapiRun(pProtect, b) }
func (dpapi) Unseal(b []byte) ([]byte, error) { return dpapiRun(pUnprotect, b) }

func dpapiRun(p *syscall.LazyProc, b []byte) ([]byte, error) {
	if len(b) == 0 {
		return nil, errors.New("nothing to do")
	}
	in, out := win.Alloc(16), win.Alloc(16)
	data := win.Alloc(len(b))
	clear(in)
	clear(out)
	copy(data, b)
	defer clear(data)
	decode.Le.PutUint32(in, uint32(len(b)))
	decode.Le.PutUint64(in[8:], uint64(win.Addr(data)))
	if err := p.Find(); err != nil {
		return nil, err
	}
	r, _, e := p.Call(win.Addr(in), 0, 0, 0, 0, 1, win.Addr(out)) // 1: never show a window
	runtime.KeepAlive(data)
	if r == 0 {
		return nil, e
	}
	n, at := int(decode.Le.Uint32(out)), uintptr(decode.Le.Uint64(out[8:]))
	defer win.ProcLocalFree.Call(at)
	if n <= 0 || n > 1<<20 || at == 0 {
		return nil, errors.New("unexpected answer from Windows")
	}
	res := make([]byte, n)
	copy(res, unsafe.Slice((*byte)(win.Ptr(at)), n))
	return res, nil
}
