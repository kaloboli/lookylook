//go:build windows

package app

import (
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"lookylook/internal/model"
	"lookylook/internal/win"
)

// Switching to a new version. A copy of the running program stays behind as a
// guard: it puts the new one in place, starts it, and goes back if it doesn't
// come up.

func updateDir() string { return filepath.Join(installDir(), "update") }

// cleanUpdateDir gives an empty folder inside Program Files, so nobody without
// administrator rights can swap the file between the check and the start.
func cleanUpdateDir() (string, error) {
	if !win.IsAdmin() {
		return "", errors.New("LookyLook needs administrator rights for this. Close it, open it again and choose Yes")
	}
	if err := os.RemoveAll(updateDir()); err != nil {
		return "", errors.New("The last update is still finishing. Try again in a minute")
	}
	if err := os.MkdirAll(updateDir(), 0o755); err != nil {
		return "", errors.New("Couldn't make a folder for the new version")
	}
	return updateDir(), nil
}

func (a *app) switchTo(file, v string) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	b, err := os.ReadFile(self)
	if err != nil {
		return err
	}
	guard := filepath.Join(updateDir(), "previous.exe")
	if err := os.WriteFile(guard, b, 0o755); err != nil {
		return errors.New("Couldn't keep a copy of this version, so nothing was changed")
	}
	log.Printf("switching to %s", v)
	return exec.Command(guard, "-guard", v).Start()
}

// guardUpdate runs as the older version. It says "" when the new one is up.
func guardUpdate(v string) string {
	next, err := os.ReadFile(filepath.Join(updateDir(), "next.exe"))
	if err != nil {
		return "the new file is gone"
	}
	was := running()
	if err := putExe(next, installedExe()); err != nil {
		return "it couldn't be put in Program Files"
	}
	c := exec.Command(installedExe(), "-elevated", "-noui", "-updated")
	why := ""
	if err := c.Start(); err != nil {
		why = "Windows couldn't start it"
	} else {
		gone := make(chan struct{})
		go func() { c.Wait(); close(gone) }()
		why = watchNew(v, gone)
		if why == "" {
			os.Remove(filepath.Join(updateDir(), "next.exe"))
			return ""
		}
		c.Process.Kill()
		<-gone
	}
	// Go back.
	self, _ := os.Executable()
	if b, err := os.ReadFile(self); err == nil {
		if err := putExe(b, installedExe()); err != nil {
			log.Printf("going back: %v", err)
		}
	}
	os.WriteFile(filepath.Join(dataDir(), "update-failed.txt"), []byte(fmt.Sprintf("%s didn't start properly (%s), so LookyLook went back to %s", v, why, model.Version)), 0o644)
	if running() == "" && was != "" {
		exec.Command(installedExe(), "-elevated", "-noui").Start()
	}
	return why
}

// watchNew waits until the new version answers and has kept going for a while.
func watchNew(v string, gone <-chan struct{}) string {
	var since time.Time
	for end := time.Now().Add(60 * time.Second); time.Now().Before(end); {
		select {
		case <-gone:
			return "it closed again"
		case <-time.After(500 * time.Millisecond):
		}
		if running() != v {
			since = time.Time{}
		} else if since.IsZero() {
			since = time.Now()
		} else if time.Since(since) > 10*time.Second {
			return ""
		}
	}
	return "it didn't answer"
}

// updateFailed is what went wrong the last time, told once.
func updateFailed(dir string) string {
	p := filepath.Join(dir, "update-failed.txt")
	b, err := os.ReadFile(p)
	if err != nil {
		return ""
	}
	os.Remove(p)
	return model.Short(strings.TrimSpace(string(b)), 200)
}
