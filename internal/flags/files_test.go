package flags

import (
	"os"
	"path/filepath"
	"testing"

	"lookylook/internal/model"
)

func TestOwnIsNotAboutTheName(t *testing.T) {
	was := OwnPath
	defer func() { OwnPath = was }()
	d := t.TempDir()
	os.Mkdir(filepath.Join(d, "x"), 0o755)
	put := func(name, s string) string {
		p := filepath.Join(d, name)
		if err := os.WriteFile(p, []byte(s), 0o755); err != nil {
			t.Fatal(err)
		}
		return p
	}
	OwnPath = put("LookyLook.exe", "the program")
	if !Own(OwnPath) || !Own(put("LookyLook (1).exe", "the program")) {
		t.Error("a copy of itself is a stranger")
	}
	if Own(put("x/LookyLook.exe", "the pr0gram")) || Own(put("x/LookyLook2.exe", "older")) || Own("") || Own(filepath.Join(d, "gone.exe")) {
		t.Error("trusted for its name")
	}
	pf := `C:\Program Files`
	self := pf + `\LookyLook\LookyLook.exe`
	if !movedAside(self+".17.old", self, pf) {
		t.Error("the one an update moved aside")
	}
	if !movedAside(pf+`\LookyLook\update\previous.exe`, self, pf) {
		t.Error("the copy that watches over an update")
	}
	for _, p := range []string{pf + `\Other\update\previous.exe`, pf + `\LookyLook\previous.exe`, pf + `\LookyLook\update\next.exe`, `C:\Users\g\update\previous.exe`, `C:\Users\g\LookyLook.exe.17.old`, self + `.x\bad.old`, self + ".17.exe"} {
		if movedAside(p, self, pf) {
			t.Error("trusted", p)
		}
	}
	if u := `C:\Users\g\LookyLook.exe`; movedAside(u+".17.old", u, pf) || movedAside(`C:\Users\g\update\previous.exe`, u, pf) {
		t.Error("trusted outside the protected folder")
	}
}

func TestStoreApp(t *testing.T) {
	pf := `C:\Program Files`
	if !storeApp(`c:\program files\windowsapps\Microsoft.Widgets_1\WidgetService.exe`, pf) {
		t.Error("not seen")
	}
	for _, p := range []string{`C:\Users\g\WindowsApps\a.exe`, pf + `\WindowsAppsX\a.exe`, pf + `\WindowsApps\..\a.exe`} {
		if storeApp(p, pf) {
			t.Error("trusted", p)
		}
	}
	if storeApp(`\WindowsApps\a.exe`, "") {
		t.Error("trusted without a folder")
	}
}

func TestFalseAlarmStaysQuietForTheSameFile(t *testing.T) {
	f := NewFlagger()
	raised := 0
	f.emit = func(*model.Flag) { raised++ }
	p := filepath.Join(t.TempDir(), "x.exe")
	os.WriteFile(p, []byte("one"), 0o755)
	one := model.Flag{T: 1000, Sev: 2, Rule: "loose", Title: "x.exe ran", Detail: p, File: p}
	f.add(one)
	id := []string{f.List()[0].ID}
	f.Mark(id, -1)
	f.Archive(id, true, 2000)
	one.T = 9000
	if f.add(one); raised != 1 {
		t.Fatal("a false alarm came back")
	}
	os.WriteFile(p, []byte("another"), 0o755)
	if f.add(one); raised != 2 || f.List()[0].Mark != 0 || f.List()[0].Arch != 0 {
		t.Fatalf("a changed file stayed quiet: %+v", f.List()[0])
	}
	f.Mark(id, -1)
	f.Archive(id, true, 9500)
	if f.Mark(id, 1); f.List()[0].Arch != 0 || f.List()[0].Mark != 1 {
		t.Fatalf("real after all: %+v", f.List()[0])
	}
}
