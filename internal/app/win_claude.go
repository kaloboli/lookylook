//go:build windows

package app

import (
	"errors"
	"log"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unsafe"

	"lookylook/internal/decode"
	"lookylook/internal/win"
)

var (
	shlwapi      = win.Dll("shlwapi.dll")
	pProtect     = win.Crypt32.NewProc("CryptProtectData")
	pUnprotect   = win.Crypt32.NewProc("CryptUnprotectData")
	pAssocString = shlwapi.NewProc("AssocQueryStringW")
)

// dpapi encrypts with the signed-in Windows account, so the file is useless to
// anyone else and on any other PC.
type dpapi struct{}

var keySealer sealer = dpapi{}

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

// ClaudeApp tells whether something on this PC opens claude:// links. It only
// steers the wording: the button works either way.
func (a *app) ClaudeApp() bool {
	k, sub := syscall.Handle(0), win.UTF16("claude")
	if syscall.RegOpenKeyEx(syscall.HKEY_CLASSES_ROOT, sub, 0, syscall.KEY_READ, &k) == nil {
		syscall.RegCloseKey(k)
		return true
	}
	if pAssocString.Find() != nil {
		return false
	}
	buf := make([]uint16, 512)
	n := uint32(len(buf))
	r, _, _ := pAssocString.Call(0x1000, 2, win.At(sub), 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&n)))
	return r == 0 && buf[0] != 0
}

// Show opens a file's folder, a device's properties or a Windows page as the
// signed-in person, never with LookyLook's own rights.
func (a *app) Show(what, arg string) error {
	if strings.ContainsAny(arg, "\"\r\n\x00") {
		return errors.New("Nothing to open")
	}
	sys := func(n string) string { return filepath.Join(win.Sysdir, n) }
	exe, args := filepath.Join(win.WindowsDir(), "explorer.exe"), `"`+arg+`"`
	switch {
	case what == "folder":
		if !win.FileExists(arg) {
			return errors.New("The file isn't there any more")
		}
		args = `/select,"` + arg + `"`
	case what == "device":
		exe, args = sys("rundll32.exe"), `devmgr.dll,DeviceProperties_RunDLL /DeviceID "`+arg+`"`
	case strings.HasSuffix(arg, ".msc"):
		exe, args = sys("mmc.exe"), `"`+sys(arg)+`"`
	case strings.HasSuffix(arg, ".exe"):
		exe, args = sys(arg), ""
	}
	if len(exe)+len(args) > 1000 {
		return errors.New("The path is too long to open from here")
	}
	if err := runAsDesktopUser(exe, args); err != nil {
		if !win.IsAdmin() {
			c := exec.Command(exe)
			c.SysProcAttr = &syscall.SysProcAttr{CmdLine: `"` + exe + `" ` + args}
			if err := c.Start(); err == nil {
				return nil
			}
		}
		log.Printf("show %s: %v", what, err)
		return errors.New("Windows wouldn't open it")
	}
	return nil
}
