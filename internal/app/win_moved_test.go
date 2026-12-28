//go:build windows

package app

import (
	"os"
	"path/filepath"
	"testing"

	"lookylook/internal/model"
	"lookylook/internal/update"
	"lookylook/internal/win"
)

func TestRecordingsMoveFromTheOldName(t *testing.T) {
	base := t.TempDir()
	old, now := filepath.Join(base, "Blackbox"), filepath.Join(base, appName)
	if dataIn(base) != now {
		t.Fatal("a new PC should use the new name")
	}
	os.MkdirAll(old, 0o755)
	moveData(base)
	if _, err := os.Stat(old); err != nil {
		t.Fatal("moved a folder that isn't ours")
	}
	os.WriteFile(filepath.Join(old, "settings.json"), []byte("{}"), 0o644)
	if dataIn(base) != old {
		t.Fatal("recordings that couldn't be moved should stay in use")
	}
	moveData(base)
	if dataIn(base) != now || !isData(now) || win.FileExists(filepath.Join(old, "settings.json")) {
		t.Fatal("the recordings didn't move")
	}
	// Someone who opens the old program again gets a second folder. It stays.
	os.MkdirAll(old, 0o755)
	os.WriteFile(filepath.Join(old, "settings.json"), []byte("old"), 0o644)
	moveData(base)
	if b, _ := os.ReadFile(filepath.Join(now, "settings.json")); string(b) != "{}" {
		t.Fatal("wrote over the newer recordings")
	}
}

func TestTheFirstReleaseReplacesWhatCameBefore(t *testing.T) {
	for v, want := range map[string]bool{"0": true, "1.5.3": true, "1.5.5": true, "1.5.6": true, model.Version: false, "99.0": false} {
		if got := update.Newer(model.Version, renumbered(v)); got != want {
			t.Errorf("%s over %s: %v", model.Version, v, got)
		}
	}
}
