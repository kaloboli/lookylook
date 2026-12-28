//go:build windows

package app

import (
	"log"
	"os"
	"path/filepath"
	"syscall"

	"lookylook/internal/win"
)

// LookyLook used to be called Blackbox. A PC that still has it gets its
// recordings, settings and start with Windows carried over, once.

const (
	oldName = "Blackbox"
	oldPing = "blackbox"
	oldTray = "BlackboxTray"
	oldLock = `Local\BlackboxRecorder`
)

// renumbered gives the versions from before the first release their place in the
// count. They were called 1.5.3 to 1.5.6, and the first release is 0.5.6.
func renumbered(v string) string {
	switch v {
	case "1.5.3", "1.5.4", "1.5.5":
		return "0" + v[1:]
	case "1.5.6":
		return "0.5.5" // only ever a trial
	}
	return v
}

func oldInstallDir() string { return filepath.Join(filepath.Dir(installDir()), oldName) }

// moveData takes over the recordings of the old name. The caller has made sure
// that nothing is recording. When Windows refuses, dataDir stays with the old folder.
func moveData(base string) {
	from, to := filepath.Join(base, oldName), filepath.Join(base, appName)
	if _, err := os.Stat(to); err == nil || !isData(from) {
		return
	}
	if err := os.Rename(from, to); err != nil {
		log.Printf("moving the recordings: %v", err)
	}
}

// dataIn is where the recordings are, inside the folder for program data.
func dataIn(base string) string {
	d, old := filepath.Join(base, appName), filepath.Join(base, oldName)
	if _, err := os.Stat(d); err != nil && isData(old) {
		return old
	}
	return d
}

// clearOld takes the program with the old name off this PC, after moving its start with
// Windows to this one. It removes only what that program put there itself.
func (a *app) clearOld() {
	st := filepath.Join(win.Sysdir, "schtasks.exe")
	if quiet(st, "/Query", "/TN", oldName).Run() == nil {
		if err := a.SetAutostart(true); err != nil {
			log.Printf("start with Windows: %v", err)
			return // the old task still points at the old program
		}
		quiet(st, "/Delete", "/TN", oldName, "/F").Run()
	}
	d := oldInstallDir()
	exe := filepath.Join(d, oldName+".exe")
	if !win.FileExists(exe) {
		return
	}
	l, _ := filepath.Glob(exe + ".*.old")
	for _, f := range append(l, exe) {
		os.Remove(f)
	}
	os.RemoveAll(filepath.Join(d, "update"))
	os.Remove(d) // only when nothing else is in it
	os.Remove(filepath.Join(filepath.Dir(startMenu()), oldName+".lnk"))
	pRegDropTree.Call(uintptr(syscall.HKEY_LOCAL_MACHINE), win.At(win.UTF16(filepath.Dir(uninstallKey)+`\`+oldName)))
	log.Printf("removed the program called %s", oldName)
}
