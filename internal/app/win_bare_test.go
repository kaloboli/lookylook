//go:build windows

package app

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"lookylook/internal/win"
)

// TestBare switches Bare on and off in the running demo: each time the window
// has to close, come back on the right Board, and draw the right way.
func TestBare(t *testing.T) {
	out := os.Getenv("LOOKYLOOK_WINDOW")
	if out == "" {
		t.Skip("set LOOKYLOOK_WINDOW to a folder to run this")
	}
	exe := filepath.Join(t.TempDir(), "LookyLook.exe")
	if b, err := exec.Command("go", "build", "-ldflags", "-H windowsgui", "-o", exe, "lookylook/cmd/lookylook").CombinedOutput(); err != nil {
		t.Fatal(string(b))
	}
	c := exec.Command(exe, "-demo")
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	defer c.Process.Kill()
	defer closeWindows()
	window := func() uintptr {
		h, _, _ := pFindWindow.Call(win.At(win.UTF16("LookyLookWindow47811")), 0)
		return h
	}
	until := func(what string, ok func() bool) {
		t.Helper()
		for i := 0; i < 120; i++ {
			if ok() {
				return
			}
			time.Sleep(500 * time.Millisecond)
		}
		t.Fatal("never happened: " + what)
	}
	until("the first window", func() bool { return window() != 0 })
	key, err := os.ReadFile(filepath.Join(os.TempDir(), "LookyLook demo", "session.key"))
	if err != nil {
		t.Fatal(err)
	}
	call := func(method, path string, body []byte) []byte {
		r, _ := http.NewRequest(method, "http://127.0.0.1:47811"+path, bytes.NewReader(body))
		r.Header.Set("X-LookyLook", "1")
		r.Header.Set("Cookie", "lookylook47811="+string(key))
		a, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer a.Body.Close()
		b, _ := io.ReadAll(a.Body)
		if a.StatusCode > 299 {
			t.Fatalf("%s: %d %s", path, a.StatusCode, b)
		}
		return b
	}
	ps := func(s string) string {
		b, _ := exec.Command("powershell", "-NoProfile", "-Command", s).CombinedOutput()
		return strings.TrimSpace(string(b))
	}
	call("POST", "/api/mode", []byte(`{"what":"full"}`)) // past the welcome screen
	look := func(name string) string {                   // how Edge was started, with a picture and what it takes
		time.Sleep(25 * time.Second)
		ps(`Add-Type -AssemblyName System.Windows.Forms,System.Drawing; $r=[System.Windows.Forms.SystemInformation]::VirtualScreen; $b=New-Object System.Drawing.Bitmap $r.Width,$r.Height; [System.Drawing.Graphics]::FromImage($b).CopyFromScreen($r.Location,[System.Drawing.Point]::Empty,$r.Size); $b.Save('` + filepath.Join(out, name+".png") + `')`)
		t.Log(name, ps(`$p=Get-CimInstance Win32_Process -Filter "Name='msedgewebview2.exe'" | ? CommandLine -like '*LookyLook*'; $s=0; Get-CimInstance Win32_PerfRawData_PerfProc_Process | ? {$p.ProcessId -contains $_.IDProcess} | % {$s+=$_.WorkingSetPrivate}; "$(@($p).Count) Edge processes, $([math]::Round($s/1MB,1)) MB"`))
		return ps(`(Get-CimInstance Win32_Process -Filter "Name='msedgewebview2.exe'" | ? {$_.CommandLine -like '*LookyLook*' -and $_.CommandLine -notlike '*--type=*'}).CommandLine`)
	}
	set := func(bare bool) {
		var b struct {
			Settings map[string]any `json:"settings"`
		}
		if err := json.Unmarshal(call("GET", "/api/boot", nil), &b); err != nil {
			t.Fatal(err)
		}
		b.Settings["bare"] = bare
		j, _ := json.Marshal(b)
		was := window()
		call("POST", "/api/settings", j)
		until("the window coming back", func() bool { h := window(); return h != 0 && h != was })
	}
	if a := look("bare-0-before"); strings.Contains(a, "--disable-gpu ") {
		t.Errorf("the usual window doesn't use the graphics card: %s", a)
	}
	set(true)
	if a := look("bare-1-on"); !strings.Contains(a, "--disable-gpu") {
		t.Errorf("Bare still draws with the graphics card: %s", a)
	}
	set(false)
	if a := look("bare-2-off"); a == "" || strings.Contains(a, "--disable-gpu ") {
		t.Errorf("after Bare the window is wrong: %s", a)
	}
}
