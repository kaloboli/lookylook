//go:build windows

package main

import (
	"fmt"
	"strings"
	"syscall"
	"unsafe"
)

var (
	sysdir = func() string {
		k := syscall.NewLazyDLL("kernel32.dll")
		// Load system libraries from the Windows folder only, never from wherever this file sits.
		if p := k.NewProc("SetDefaultDllDirectories"); p.Find() == nil {
			p.Call(0x800)
		}
		b := make([]uint16, 300)
		n, _, _ := k.NewProc("GetSystemDirectoryW").Call(uintptr(unsafe.Pointer(&b[0])), 300)
		return syscall.UTF16ToString(b[:n])
	}()

	kernel32 = dll("kernel32.dll")
	ntdll    = dll("ntdll.dll")
	advapi32 = dll("advapi32.dll")
	user32   = dll("user32.dll")
	shell32  = dll("shell32.dll")
	gdi32    = dll("gdi32.dll")
	psapi    = dll("psapi.dll")
	verdll   = dll("version.dll")
	iphlp    = dll("iphlpapi.dll")
	pdh      = dll("pdh.dll")
	wevt     = dll("wevtapi.dll")
	wintrust = dll("wintrust.dll")
	crypt32  = dll("crypt32.dll")
	trace    = dll("trace:advapi32.dll")

	pNtQuery         = ntdll.NewProc("NtQuerySystemInformation")
	pQPC             = kernel32.NewProc("QueryPerformanceCounter")
	pQPF             = kernel32.NewProc("QueryPerformanceFrequency")
	pUnbiased        = kernel32.NewProc("QueryUnbiasedInterruptTime")
	pTick64          = kernel32.NewProc("GetTickCount64")
	pOpenProcess     = kernel32.NewProc("OpenProcess")
	pCloseHandle     = kernel32.NewProc("CloseHandle")
	pImageName       = kernel32.NewProc("QueryFullProcessImageNameW")
	pCreateTimerEx   = kernel32.NewProc("CreateWaitableTimerExW")
	pSetTimer        = kernel32.NewProc("SetWaitableTimer")
	pWait            = kernel32.NewProc("WaitForSingleObject")
	pCurThread       = kernel32.NewProc("GetCurrentThread")
	pThreadPrio      = kernel32.NewProc("SetThreadPriority")
	pSetPrioClass    = kernel32.NewProc("SetPriorityClass")
	pCurProcess      = kernel32.NewProc("GetCurrentProcess")
	pCreateMutex     = kernel32.NewProc("CreateMutexW")
	pOpenMap         = kernel32.NewProc("OpenFileMappingW")
	pMapView         = kernel32.NewProc("MapViewOfFile")
	pUnmap           = kernel32.NewProc("UnmapViewOfFile")
	pVirtualQuery    = kernel32.NewProc("VirtualQuery")
	pModuleHandle    = kernel32.NewProc("GetModuleHandleW")
	pPerfInfo        = psapi.NewProc("GetPerformanceInfo")
	pForeground      = user32.NewProc("GetForegroundWindow")
	pWindowPid       = user32.NewProc("GetWindowThreadProcessId")
	pIsHung          = user32.NewProc("IsHungAppWindow")
	pShellWindow     = user32.NewProc("GetShellWindow")
	pMessageBox      = user32.NewProc("MessageBoxW")
	pOpenToken       = advapi32.NewProc("OpenProcessToken")
	pTokenInfo       = advapi32.NewProc("GetTokenInformation")
	pLookupPriv      = advapi32.NewProc("LookupPrivilegeValueW")
	pAdjustPriv      = advapi32.NewProc("AdjustTokenPrivileges")
	pDupToken        = advapi32.NewProc("DuplicateTokenEx")
	pCreateWithToken = advapi32.NewProc("CreateProcessWithTokenW")
	pShellExecute    = shell32.NewProc("ShellExecuteW")
)

func dll(name string) *syscall.LazyDLL {
	if p := standIn(name); p != "" {
		return syscall.NewLazyDLL(p)
	}
	return syscall.NewLazyDLL(sysdir + `\` + name[strings.IndexByte(name, ':')+1:])
}

// alloc returns memory that never moves, for structures that hold raw addresses.
//
//go:noinline
func alloc(n int) []byte {
	b := make([]uint64, (n+7)/8)
	keep = b
	return unsafe.Slice((*byte)(unsafe.Pointer(&b[0])), n)
}

var keep any // forces alloc onto the heap

func addr(b []byte) uintptr { return uintptr(unsafe.Pointer(&b[0])) }

func u16(s string) *uint16 {
	p, err := syscall.UTF16PtrFromString(s)
	if err != nil {
		p, _ = syscall.UTF16PtrFromString("")
	}
	return p
}

func up(p *uint16) uintptr { return uintptr(unsafe.Pointer(p)) }

// ptr turns an address that Windows handed over into a pointer.
func ptr(a uintptr) unsafe.Pointer { return *(*unsafe.Pointer)(unsafe.Pointer(&a)) }

func rd32(a uintptr) uint32 { return *(*uint32)(ptr(a)) }
func rd64(a uintptr) uint64 { return *(*uint64)(ptr(a)) }
func rd16(a uintptr) uint16 { return *(*uint16)(ptr(a)) }

func wstr(a uintptr, limit int) string {
	if a == 0 {
		return ""
	}
	n := 0
	for n < limit && rd16(a+uintptr(n)*2) != 0 {
		n++
	}
	return syscall.UTF16ToString(unsafe.Slice((*uint16)(ptr(a)), n))
}

func qpc() int64 {
	var v int64
	pQPC.Call(uintptr(unsafe.Pointer(&v)))
	return v
}

var qpf = func() int64 {
	var v int64
	pQPF.Call(uintptr(unsafe.Pointer(&v)))
	if v == 0 {
		v = 10_000_000
	}
	return v
}()

func unbiased() int64 { // 100 ns units, stops while the PC sleeps
	var v int64
	pUnbiased.Call(uintptr(unsafe.Pointer(&v)))
	return v
}

func closeHandle(h uintptr) {
	if h != 0 && h != ^uintptr(0) {
		pCloseHandle.Call(h)
	}
}

func winErr(what string, code uintptr) error {
	return fmt.Errorf("%s: %s (%d)", what, syscall.Errno(code).Error(), code)
}

func isAdmin() bool {
	p, _, _ := pCurProcess.Call()
	var t uintptr
	if r, _, _ := pOpenToken.Call(p, 8, uintptr(unsafe.Pointer(&t))); r == 0 {
		return false
	}
	defer closeHandle(t)
	var el, n uint32
	pTokenInfo.Call(t, 20, uintptr(unsafe.Pointer(&el)), 4, uintptr(unsafe.Pointer(&n)))
	return el != 0
}

func enablePrivilege(name string) bool {
	p, _, _ := pCurProcess.Call()
	var t uintptr
	if r, _, _ := pOpenToken.Call(p, 0x28, uintptr(unsafe.Pointer(&t))); r == 0 {
		return false
	}
	defer closeHandle(t)
	var tp struct {
		n    uint32
		lo   uint32
		hi   int32
		attr uint32
	}
	if r, _, _ := pLookupPriv.Call(0, up(u16(name)), uintptr(unsafe.Pointer(&tp.lo))); r == 0 {
		return false
	}
	tp.n, tp.attr = 1, 2
	r, _, e := pAdjustPriv.Call(t, 0, uintptr(unsafe.Pointer(&tp)), 0, 0, 0)
	return r != 0 && e == syscall.Errno(0)
}

// ---- registry ----

func openKey(root syscall.Handle, path string, wow bool) syscall.Handle {
	var k syscall.Handle
	acc := uint32(syscall.KEY_READ | 0x100)
	if wow {
		acc = syscall.KEY_READ | 0x200
	}
	if syscall.RegOpenKeyEx(root, u16(path), 0, acc, &k) != nil {
		return 0
	}
	return k
}

func regStr(k syscall.Handle, name string) string {
	var typ, n uint32
	if syscall.RegQueryValueEx(k, u16(name), nil, &typ, nil, &n) != nil || n == 0 || n > 1<<20 {
		return ""
	}
	b := make([]uint16, n/2+2)
	if syscall.RegQueryValueEx(k, u16(name), nil, &typ, (*byte)(unsafe.Pointer(&b[0])), &n) != nil {
		return ""
	}
	if typ == syscall.REG_DWORD {
		return fmt.Sprint(*(*uint32)(unsafe.Pointer(&b[0])))
	}
	return syscall.UTF16ToString(b)
}

func regGet(root syscall.Handle, path, name string) string {
	k := openKey(root, path, false)
	if k == 0 {
		return ""
	}
	defer syscall.RegCloseKey(k)
	return regStr(k, name)
}

func regKeys(k syscall.Handle) []string {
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

var pRegEnumValue = advapi32.NewProc("RegEnumValueW")

func regValues(k syscall.Handle) []string {
	var out []string
	b := make([]uint16, 16384)
	for i := uint32(0); ; i++ {
		n := uint32(len(b))
		r, _, _ := pRegEnumValue.Call(uintptr(k), uintptr(i), uintptr(unsafe.Pointer(&b[0])), uintptr(unsafe.Pointer(&n)), 0, 0, 0, 0)
		if r != 0 {
			return out
		}
		out = append(out, syscall.UTF16ToString(b[:n]))
	}
}
