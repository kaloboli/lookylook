//go:build windows

package app

import (
	"bytes"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"lookylook/internal/model"
	"lookylook/internal/win"
)

// Putting LookyLook on this PC and taking it off again.

const appName = "LookyLook"

const uninstallKey = `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\LookyLook`

var (
	ole32        = win.Dll("ole32.dll")
	pCoInit      = ole32.NewProc("CoInitializeEx")
	pCoUninit    = ole32.NewProc("CoUninitialize")
	pCoCreate    = ole32.NewProc("CoCreateInstance")
	pMoveFileEx  = win.Kernel32.NewProc("MoveFileExW")
	pRegDropTree = win.Advapi32.NewProc("RegDeleteTreeW")
)

func installedExe() string { return filepath.Join(installDir(), "LookyLook.exe") }

func dataDir() string {
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		base = os.TempDir()
	}
	return dataIn(base)
}

// putExe makes b the installed program. A program that is running can be renamed
// but not written over, so the old one steps aside and is never half replaced.
func putExe(b []byte, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(dst+".new", b, 0o755); err != nil {
		return err
	}
	aside := ""
	if win.FileExists(dst) {
		aside = fmt.Sprintf("%s.%d.old", dst, time.Now().UnixNano())
		if err := os.Rename(dst, aside); err != nil {
			os.Remove(dst + ".new")
			return err
		}
	}
	if err := os.Rename(dst+".new", dst); err != nil {
		if aside != "" {
			os.Rename(aside, dst)
		}
		os.Remove(dst + ".new")
		return err
	}
	if aside != "" {
		os.Remove(aside) // still in use the first time; sweepOld gets it later
	}
	return nil
}

// sweepOld removes programs that were in use when they were replaced.
func sweepOld() {
	l, _ := filepath.Glob(installedExe() + ".*.old")
	for _, f := range l {
		os.Remove(f)
	}
}

// install copies the running program into Program Files, where only
// administrators can change it.
func (a *app) install() (string, error) {
	self, err := os.Executable()
	if err != nil {
		return "", err
	}
	dst := installedExe()
	if strings.EqualFold(self, dst) {
		return dst, nil
	}
	b, err := os.ReadFile(self)
	if err != nil {
		return "", err
	}
	if old, err := os.ReadFile(dst); err == nil && bytes.Equal(old, b) {
		return dst, nil
	}
	return dst, putExe(b, dst)
}

// settle installs this copy and tells Windows about it, so that LookyLook is in
// the Start menu and can be removed like any other program.
func (a *app) settle() {
	if !win.IsAdmin() {
		return
	}
	defer a.clearOld()
	sweepOld()
	dst, err := a.install()
	if err != nil {
		log.Printf("install: %v", err)
		return
	}
	if win.RegGet(syscall.HKEY_LOCAL_MACHINE, uninstallKey, "DisplayVersion") == model.Version {
		return
	}
	if err := shortcut(startMenu(), dst, "Records what this PC is doing so lag can be explained later"); err != nil {
		log.Printf("start menu: %v", err)
	}
	size := int64(0)
	if st, err := os.Stat(dst); err == nil {
		size = st.Size()
	}
	for _, v := range [][2]string{
		{"DisplayName", "LookyLook"}, {"Publisher", "kaloboli"}, {"DisplayIcon", dst}, {"InstallLocation", installDir()},
		{"UninstallString", `"` + dst + `" -uninstall`}, {"QuietUninstallString", `"` + dst + `" -uninstall -quiet`},
		{"EstimatedSize", fmt.Sprint(size / 1024)}, {"NoModify", "1"}, {"NoRepair", "1"},
	} {
		if err := (regSpot{path: uninstallKey, name: v[0]}).write(v[1]); err != nil {
			log.Printf("installed programs: %v", err)
			return
		}
	}
	// Last, and always text: it marks the rest as done.
	if err := regText(uninstallKey, "DisplayVersion", model.Version); err != nil {
		log.Printf("installed programs: %v", err)
	}
	log.Printf("installed %s", dst)
}

func regText(path, name, v string) error {
	var k syscall.Handle
	if r, _, _ := pRegCreate.Call(uintptr(syscall.HKEY_LOCAL_MACHINE), win.At(win.UTF16(path)), 0, 0, 0, 0x20006|0x100, 0, uintptr(unsafe.Pointer(&k)), 0); r != 0 {
		return win.WinErr("registry", r)
	}
	defer syscall.RegCloseKey(k)
	b, _ := syscall.UTF16FromString(v)
	if r, _, _ := pRegSet.Call(uintptr(k), win.At(win.UTF16(name)), 0, syscall.REG_SZ, uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)*2)); r != 0 {
		return win.WinErr("registry", r)
	}
	return nil
}

func startMenu() string {
	base := os.Getenv("ProgramData")
	if base == "" {
		base = `C:\ProgramData`
	}
	return filepath.Join(base, `Microsoft\Windows\Start Menu\Programs\LookyLook.lnk`)
}

// comCall calls method n of a COM object.
func comCall(o uintptr, n int, a ...uintptr) error {
	f := uintptr(win.Rd64(uintptr(win.Rd64(o)) + uintptr(n)*8))
	if r, _, _ := syscall.SyscallN(f, append([]uintptr{o}, a...)...); int32(r) < 0 {
		return fmt.Errorf("Windows refused (%#x)", uint32(r))
	}
	return nil
}

// shortcut writes a .lnk file through the shell's own ShellLink object.
func shortcut(at, target, about string) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if r, _, _ := pCoInit.Call(0, 2); int32(r) >= 0 {
		defer pCoUninit.Call()
	}
	link := syscall.GUID{Data1: 0x00021401, Data4: [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	iLink := syscall.GUID{Data1: 0x000214F9, Data4: [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	iFile := syscall.GUID{Data1: 0x0000010b, Data4: [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	var l, f uintptr
	if r, _, _ := pCoCreate.Call(uintptr(unsafe.Pointer(&link)), 0, 1, uintptr(unsafe.Pointer(&iLink)), uintptr(unsafe.Pointer(&l))); int32(r) < 0 || l == 0 {
		return fmt.Errorf("no ShellLink (%#x)", uint32(r))
	}
	defer comCall(l, 2)
	if err := errors.Join(comCall(l, 20, win.At(win.UTF16(target))), comCall(l, 7, win.At(win.UTF16(about))), comCall(l, 9, win.At(win.UTF16(filepath.Dir(target))))); err != nil {
		return err
	}
	if err := comCall(l, 0, uintptr(unsafe.Pointer(&iFile)), uintptr(unsafe.Pointer(&f))); err != nil {
		return err
	}
	defer comCall(f, 2)
	return comCall(f, 6, win.At(win.UTF16(at)), 1)
}

// uninstall takes LookyLook off this PC. The recordings go only when the person says so.
func uninstall(quietly bool) error {
	wipe := false
	if !quietly {
		r, _, _ := win.ProcMessageBox.Call(0, win.At(win.UTF16("Remove LookyLook from this PC?\n\nYes: remove it and delete its recordings.\nNo: remove it and keep the recordings.\nCancel: leave everything as it is.\n\nWindows settings you changed in Tuning stay as they are now. To put them back, cancel and press Undo there first.")), win.At(win.UTF16("LookyLook")), 0x3|0x20|0x100)
		if r != 6 && r != 7 {
			return nil
		}
		wipe = r == 6
	}
	if !takeOver() {
		return errors.New("LookyLook is still recording. Right-click its icon next to the clock, choose Stop recording and quit, then try again.")
	}
	closeWindows()
	quiet(filepath.Join(win.Sysdir, "schtasks.exe"), "/Delete", "/TN", taskName, "/F").Run()
	os.Remove(startMenu())
	pRegDropTree.Call(uintptr(syscall.HKEY_LOCAL_MACHINE), win.At(win.UTF16(uninstallKey)))
	said := "LookyLook is removed."
	if d := dataDir(); wipe && isData(d) {
		if err := os.RemoveAll(d); err != nil {
			said += "\n\nSome recordings couldn't be deleted. They are in " + d
		}
	} else if isData(d) {
		said += "\n\nYour recordings are still in " + d
	}
	// This program may be the installed one. It can't delete itself, but it can
	// step out of its folder and leave the rest to the next restart.
	if self, err := os.Executable(); err == nil && within(self, installDir()) {
		out := filepath.Join(os.TempDir(), fmt.Sprintf("lookylook-removed-%d.exe", os.Getpid()))
		if os.Rename(self, out) != nil {
			out = self
		}
		pMoveFileEx.Call(win.At(win.UTF16(out)), 0, 4)
	}
	if err := os.RemoveAll(installDir()); err != nil {
		pMoveFileEx.Call(win.At(win.UTF16(installDir())), 0, 4)
	}
	if !quietly {
		say(said)
	}
	return nil
}

func within(file, dir string) bool {
	r, err := filepath.Rel(strings.ToLower(dir), strings.ToLower(file))
	return err == nil && r != ".." && !strings.HasPrefix(r, `..\`)
}

// isData says whether a folder really holds LookyLook's recordings.
func isData(d string) bool {
	b := filepath.Base(d)
	return (b == appName || b == model.OldName) && (win.FileExists(filepath.Join(d, "settings.json")) || win.FileExists(filepath.Join(d, "lookylook.log")) || win.FileExists(filepath.Join(d, oldPing+".log")))
}
