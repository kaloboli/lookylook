//go:build windows

package app

import (
	"errors"
	"log"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"lookylook/internal/win"
)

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
