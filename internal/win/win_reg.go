//go:build windows

package win

import (
	"fmt"
	"strconv"
	"syscall"
	"unsafe"
)

var (
	pRegCreate = Advapi32.NewProc("RegCreateKeyExW")
	pRegSet    = Advapi32.NewProc("RegSetValueExW")
	pRegDrop   = Advapi32.NewProc("RegDeleteValueW")
)

// A RegSpot is where Windows keeps one setting.
type RegSpot struct {
	User bool // the signed-in person's own settings
	Path string
	Name string
	Want string // the value that is suggested
	Text bool   // stored as text even when it's a number
}

// userHive is where the settings of the person at the desktop live. LookyLook
// runs with administrator rights, which can belong to someone else.
func userHive() (syscall.Handle, string) {
	hw, _, _ := ProcShellWindow.Call()
	var pid uint32
	if hw != 0 {
		ProcWindowPid.Call(hw, uintptr(unsafe.Pointer(&pid)))
	}
	if pid == 0 {
		return syscall.HKEY_CURRENT_USER, ""
	}
	p, err := syscall.OpenProcess(0x1000, false, pid)
	if err != nil {
		return syscall.HKEY_CURRENT_USER, ""
	}
	defer syscall.CloseHandle(p)
	var t syscall.Token
	if syscall.OpenProcessToken(p, syscall.TOKEN_QUERY, &t) != nil {
		return syscall.HKEY_CURRENT_USER, ""
	}
	defer t.Close()
	u, err := t.GetTokenUser()
	if err != nil {
		return syscall.HKEY_CURRENT_USER, ""
	}
	sid, err := u.User.Sid.String()
	if err != nil {
		return syscall.HKEY_CURRENT_USER, ""
	}
	if k := OpenKey(syscall.HKEY_USERS, sid, false); k != 0 {
		syscall.RegCloseKey(k)
		return syscall.HKEY_USERS, sid + `\`
	}
	return syscall.HKEY_CURRENT_USER, ""
}

func (s RegSpot) at() (syscall.Handle, string) {
	if !s.User {
		return syscall.HKEY_LOCAL_MACHINE, s.Path
	}
	root, pre := userHive()
	return root, pre + s.Path
}

func (s RegSpot) Read() string {
	root, path := s.at()
	return RegGet(root, path, s.Name)
}

// Has says whether the value exists at all, which an empty one also does.
func (s RegSpot) Has() bool {
	root, path := s.at()
	k := OpenKey(root, path, false)
	if k == 0 {
		return false
	}
	defer syscall.RegCloseKey(k)
	return syscall.RegQueryValueEx(k, UTF16(s.Name), nil, nil, nil, nil) == nil
}

func (s RegSpot) Write(v string) error {
	root, path := s.at()
	var k syscall.Handle
	if r, _, _ := pRegCreate.Call(uintptr(root), At(UTF16(path)), 0, 0, 0, 0x20006|0x100, 0, uintptr(unsafe.Pointer(&k)), 0); r != 0 {
		return fmt.Errorf("Windows didn't allow the change (%d)", r)
	}
	defer syscall.RegCloseKey(k)
	var r uintptr
	if n, err := strconv.ParseUint(v, 10, 32); err == nil && !s.Text {
		d := uint32(n)
		r, _, _ = pRegSet.Call(uintptr(k), At(UTF16(s.Name)), 0, syscall.REG_DWORD, uintptr(unsafe.Pointer(&d)), 4)
	} else {
		b, _ := syscall.UTF16FromString(v)
		r, _, _ = pRegSet.Call(uintptr(k), At(UTF16(s.Name)), 0, syscall.REG_SZ, uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)*2))
	}
	if r != 0 {
		return fmt.Errorf("Windows didn't allow the change (%d)", r)
	}
	return nil
}

func (s RegSpot) Drop() error {
	root, path := s.at()
	var k syscall.Handle
	if r, _, _ := pRegCreate.Call(uintptr(root), At(UTF16(path)), 0, 0, 0, 0x20006|0x100, 0, uintptr(unsafe.Pointer(&k)), 0); r != 0 {
		return fmt.Errorf("Windows didn't allow the change (%d)", r)
	}
	defer syscall.RegCloseKey(k)
	if r, _, _ := pRegDrop.Call(uintptr(k), At(UTF16(s.Name))); r != 0 && r != 2 {
		return fmt.Errorf("Windows didn't allow the change (%d)", r)
	}
	return nil
}
