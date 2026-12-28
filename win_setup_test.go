//go:build windows

package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestOnlyARecordingFolderIsDeleted(t *testing.T) {
	d := filepath.Join(t.TempDir(), "LookyLook")
	os.MkdirAll(d, 0o755)
	if isData(d) {
		t.Fatal("an empty folder passes for recordings")
	}
	os.WriteFile(filepath.Join(d, "settings.json"), []byte("{}"), 0o644)
	if !isData(d) {
		t.Fatal("recordings aren't recognised")
	}
	os.WriteFile(filepath.Join(filepath.Dir(d), "settings.json"), []byte("{}"), 0o644)
	if isData(filepath.Dir(d)) {
		t.Fatal("a folder with another name passes for recordings")
	}
}

func TestWithin(t *testing.T) {
	for f, want := range map[string]bool{`C:\Program Files\LookyLook\LookyLook.exe`: true, `c:\program files\lookylook\update\a.exe`: true, `C:\Program Files\LookyLook2\a.exe`: false, `C:\dl\LookyLook.exe`: false} {
		if within(f, `C:\Program Files\LookyLook`) != want {
			t.Errorf("%s: %v", f, !want)
		}
	}
}

func TestPutExeReplacesARunningProgram(t *testing.T) {
	dst := filepath.Join(t.TempDir(), "LookyLook.exe")
	for _, s := range []string{"one", "two"} {
		if err := putExe([]byte(s), dst); err != nil {
			t.Fatal(err)
		}
		if b, _ := os.ReadFile(dst); string(b) != s {
			t.Fatalf("%q", b)
		}
	}
	if l, _ := os.ReadDir(filepath.Dir(dst)); len(l) != 1 {
		t.Fatalf("%d files left", len(l))
	}
}
