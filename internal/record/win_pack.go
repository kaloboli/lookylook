//go:build windows

package record

import (
	"strings"
	"syscall"
	"unsafe"

	"lookylook/internal/win"
)

// Some Windows processes only run work for an app from the Store. Their own
// name says nothing, but Windows knows which app each one belongs to.

var hosts = map[string]string{"backgroundtaskhost.exe": "background task", "wwahost.exe": "app window"}

var (
	pPackageName    = win.Kernel32.NewProc("GetPackageFullName")
	pIndirectString = win.Dll("shlwapi.dll").NewProc("SHLoadIndirectString")
)

const packagesKey = `Software\Classes\Local Settings\Software\Microsoft\Windows\CurrentVersion\AppModel\Repository\Packages\`

// packageOf is the full name of the app package a process runs for, or nothing.
func packageOf(pid uint32) string {
	h, _, _ := win.ProcOpenProcess.Call(0x1000, 0, uintptr(pid))
	if h == 0 || pPackageName.Find() != nil {
		return ""
	}
	defer win.CloseHandle(h)
	b := make([]uint16, 256)
	n := uint32(len(b))
	if r, _, _ := pPackageName.Call(h, uintptr(unsafe.Pointer(&n)), uintptr(unsafe.Pointer(&b[0]))); r != 0 {
		return ""
	}
	return syscall.UTF16ToString(b)
}

// packageTitle is the name people know the app by.
func packageTitle(full string) string {
	s := win.RegGet(syscall.HKEY_CURRENT_USER, packagesKey+full, "DisplayName")
	if strings.HasPrefix(s, "@") {
		b, src := make([]uint16, 256), win.UTF16(s)
		s = ""
		if pIndirectString.Find() == nil {
			if r, _, _ := pIndirectString.Call(win.At(src), uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)), 0); r == 0 {
				s = syscall.UTF16ToString(b)
			}
		}
	}
	if s == "" || strings.HasPrefix(s, "ms-resource:") {
		s = packageShort(full)
	}
	return s
}

// packageFamily leaves the version out, so that an update doesn't make a new program.
func packageFamily(full string) string {
	name, rest, _ := strings.Cut(full, "_")
	return name + rest[strings.LastIndex(rest, "_")+1:]
}

// packageShort makes the best of a package's technical name: Microsoft.YourPhone_1.2_x64__8wekyb3d8bbwe is YourPhone.
func packageShort(full string) string {
	s, _, _ := strings.Cut(full, "_")
	return s[strings.LastIndex(s, ".")+1:]
}
