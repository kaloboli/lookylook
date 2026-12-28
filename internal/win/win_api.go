//go:build windows

package win

import (
	"fmt"
	"strings"
	"syscall"
	"unsafe"
)

var (
	Sysdir = func() string {
		k := syscall.NewLazyDLL("kernel32.dll")
		// Load system libraries from the Windows folder only, never from wherever this file sits.
		if p := k.NewProc("SetDefaultDllDirectories"); p.Find() == nil {
			p.Call(0x800)
		}
		b := make([]uint16, 300)
		n, _, _ := k.NewProc("GetSystemDirectoryW").Call(uintptr(unsafe.Pointer(&b[0])), 300)
		return syscall.UTF16ToString(b[:n])
	}()

	Kernel32 = Dll("kernel32.dll")
	Ntdll    = Dll("ntdll.dll")
	Advapi32 = Dll("advapi32.dll")
	User32   = Dll("user32.dll")
	Shell32  = Dll("shell32.dll")
	Gdi32    = Dll("gdi32.dll")
	psapi    = Dll("psapi.dll")
	Verdll   = Dll("version.dll")
	Iphlp    = Dll("iphlpapi.dll")
	Pdh      = Dll("pdh.dll")
	Wevt     = Dll("wevtapi.dll")
	Wintrust = Dll("wintrust.dll")
	Crypt32  = Dll("crypt32.dll")
	Trace    = Dll("trace:advapi32.dll")

	ProcNtQuery         = Ntdll.NewProc("NtQuerySystemInformation")
	ProcQPC             = Kernel32.NewProc("QueryPerformanceCounter")
	ProcQPF             = Kernel32.NewProc("QueryPerformanceFrequency")
	ProcUnbiased        = Kernel32.NewProc("QueryUnbiasedInterruptTime")
	ProcTick64          = Kernel32.NewProc("GetTickCount64")
	ProcOpenProcess     = Kernel32.NewProc("OpenProcess")
	ProcCloseHandle     = Kernel32.NewProc("CloseHandle")
	ProcImageName       = Kernel32.NewProc("QueryFullProcessImageNameW")
	ProcCreateTimerEx   = Kernel32.NewProc("CreateWaitableTimerExW")
	ProcSetTimer        = Kernel32.NewProc("SetWaitableTimer")
	ProcWait            = Kernel32.NewProc("WaitForSingleObject")
	ProcCurThread       = Kernel32.NewProc("GetCurrentThread")
	ProcThreadPrio      = Kernel32.NewProc("SetThreadPriority")
	ProcSetPrioClass    = Kernel32.NewProc("SetPriorityClass")
	ProcCurProcess      = Kernel32.NewProc("GetCurrentProcess")
	ProcCreateMutex     = Kernel32.NewProc("CreateMutexW")
	ProcOpenMap         = Kernel32.NewProc("OpenFileMappingW")
	ProcMapView         = Kernel32.NewProc("MapViewOfFile")
	ProcUnmap           = Kernel32.NewProc("UnmapViewOfFile")
	ProcVirtualQuery    = Kernel32.NewProc("VirtualQuery")
	ProcModuleHandle    = Kernel32.NewProc("GetModuleHandleW")
	ProcPerfInfo        = psapi.NewProc("GetPerformanceInfo")
	ProcForeground      = User32.NewProc("GetForegroundWindow")
	ProcGetDC           = User32.NewProc("GetDC")
	ProcWindowPid       = User32.NewProc("GetWindowThreadProcessId")
	ProcIsHung          = User32.NewProc("IsHungAppWindow")
	ProcShellWindow     = User32.NewProc("GetShellWindow")
	ProcMessageBox      = User32.NewProc("MessageBoxW")
	ProcOpenToken       = Advapi32.NewProc("OpenProcessToken")
	ProcTokenInfo       = Advapi32.NewProc("GetTokenInformation")
	ProcLookupPriv      = Advapi32.NewProc("LookupPrivilegeValueW")
	ProcAdjustPriv      = Advapi32.NewProc("AdjustTokenPrivileges")
	ProcDupToken        = Advapi32.NewProc("DuplicateTokenEx")
	ProcCreateWithToken = Advapi32.NewProc("CreateProcessWithTokenW")
	ProcShellExecute    = Shell32.NewProc("ShellExecuteW")
)

func Dll(name string) *syscall.LazyDLL {
	if p := StandIn(name); p != "" {
		return syscall.NewLazyDLL(p)
	}
	return syscall.NewLazyDLL(Sysdir + `\` + name[strings.IndexByte(name, ':')+1:])
}

// Alloc returns memory that never moves, for structures that hold raw addresses.
//
//go:noinline
func Alloc(n int) []byte {
	b := make([]uint64, (n+7)/8)
	keep = b
	return unsafe.Slice((*byte)(unsafe.Pointer(&b[0])), n)
}

var keep any // forces alloc onto the heap

func Addr(b []byte) uintptr { return uintptr(unsafe.Pointer(&b[0])) }

func UTF16(s string) *uint16 {
	p, err := syscall.UTF16PtrFromString(s)
	if err != nil {
		p, _ = syscall.UTF16PtrFromString("")
	}
	return p
}

func At(p *uint16) uintptr { return uintptr(unsafe.Pointer(p)) }

// Ptr turns an address that Windows handed over into a pointer.
func Ptr(a uintptr) unsafe.Pointer { return *(*unsafe.Pointer)(unsafe.Pointer(&a)) }

func Rd32(a uintptr) uint32 { return *(*uint32)(Ptr(a)) }
func Rd64(a uintptr) uint64 { return *(*uint64)(Ptr(a)) }
func Rd16(a uintptr) uint16 { return *(*uint16)(Ptr(a)) }

func Wstr(a uintptr, limit int) string {
	if a == 0 {
		return ""
	}
	n := 0
	for n < limit && Rd16(a+uintptr(n)*2) != 0 {
		n++
	}
	return syscall.UTF16ToString(unsafe.Slice((*uint16)(Ptr(a)), n))
}

func Qpc() int64 {
	var v int64
	ProcQPC.Call(uintptr(unsafe.Pointer(&v)))
	return v
}

var Qpf = func() int64 {
	var v int64
	ProcQPF.Call(uintptr(unsafe.Pointer(&v)))
	if v == 0 {
		v = 10_000_000
	}
	return v
}()

func Unbiased() int64 { // 100 ns units, stops while the PC sleeps
	var v int64
	ProcUnbiased.Call(uintptr(unsafe.Pointer(&v)))
	return v
}

func CloseHandle(h uintptr) {
	if h != 0 && h != ^uintptr(0) {
		ProcCloseHandle.Call(h)
	}
}

func WinErr(what string, code uintptr) error {
	return fmt.Errorf("%s: %s (%d)", what, syscall.Errno(code).Error(), code)
}

func IsAdmin() bool {
	p, _, _ := ProcCurProcess.Call()
	var t uintptr
	if r, _, _ := ProcOpenToken.Call(p, 8, uintptr(unsafe.Pointer(&t))); r == 0 {
		return false
	}
	defer CloseHandle(t)
	var el, n uint32
	ProcTokenInfo.Call(t, 20, uintptr(unsafe.Pointer(&el)), 4, uintptr(unsafe.Pointer(&n)))
	return el != 0
}

func EnablePrivilege(name string) bool {
	p, _, _ := ProcCurProcess.Call()
	var t uintptr
	if r, _, _ := ProcOpenToken.Call(p, 0x28, uintptr(unsafe.Pointer(&t))); r == 0 {
		return false
	}
	defer CloseHandle(t)
	var tp struct {
		n    uint32
		lo   uint32
		hi   int32
		attr uint32
	}
	if r, _, _ := ProcLookupPriv.Call(0, At(UTF16(name)), uintptr(unsafe.Pointer(&tp.lo))); r == 0 {
		return false
	}
	tp.n, tp.attr = 1, 2
	r, _, e := ProcAdjustPriv.Call(t, 0, uintptr(unsafe.Pointer(&tp)), 0, 0, 0)
	return r != 0 && e == syscall.Errno(0)
}

// ---- registry ----

func OpenKey(root syscall.Handle, path string, wow bool) syscall.Handle {
	var k syscall.Handle
	acc := uint32(syscall.KEY_READ | 0x100)
	if wow {
		acc = syscall.KEY_READ | 0x200
	}
	if syscall.RegOpenKeyEx(root, UTF16(path), 0, acc, &k) != nil {
		return 0
	}
	return k
}

func RegStr(k syscall.Handle, name string) string {
	var typ, n uint32
	if syscall.RegQueryValueEx(k, UTF16(name), nil, &typ, nil, &n) != nil || n == 0 || n > 1<<20 {
		return ""
	}
	b := make([]uint16, n/2+2)
	if syscall.RegQueryValueEx(k, UTF16(name), nil, &typ, (*byte)(unsafe.Pointer(&b[0])), &n) != nil {
		return ""
	}
	if typ == syscall.REG_DWORD {
		return fmt.Sprint(*(*uint32)(unsafe.Pointer(&b[0])))
	}
	return syscall.UTF16ToString(b)
}

func RegGet(root syscall.Handle, path, name string) string {
	k := OpenKey(root, path, false)
	if k == 0 {
		return ""
	}
	defer syscall.RegCloseKey(k)
	return RegStr(k, name)
}

func RegKeys(k syscall.Handle) []string {
	var out []string
	b := make([]uint16, 512)
	for i := uint32(0); ; i++ {
		n := uint32(len(b))
		if syscall.RegEnumKeyEx(k, i, &b[0], &n, nil, nil, nil, nil) != nil {
			return out
		}
		out = append(out, syscall.UTF16ToString(b[:n]))
	}
}

var ProcRegEnumValue = Advapi32.NewProc("RegEnumValueW")

func RegValues(k syscall.Handle) []string {
	var out []string
	b := make([]uint16, 16384)
	for i := uint32(0); ; i++ {
		n := uint32(len(b))
		r, _, _ := ProcRegEnumValue.Call(uintptr(k), uintptr(i), uintptr(unsafe.Pointer(&b[0])), uintptr(unsafe.Pointer(&n)), 0, 0, 0, 0)
		if r != 0 {
			return out
		}
		out = append(out, syscall.UTF16ToString(b[:n]))
	}
}
