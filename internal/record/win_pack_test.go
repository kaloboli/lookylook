//go:build windows

package record

import (
	"os"
	"syscall"
	"testing"

	"lookylook/internal/win"
)

func TestPackageNames(t *testing.T) {
	const a, b = "Microsoft.YourPhone_1.25_x64__8wekyb3d8bbwe", "Microsoft.YourPhone_1.26_x64__8wekyb3d8bbwe"
	if packageShort(a) != "YourPhone" || packageFamily(a) != packageFamily(b) || packageFamily("odd") != "odd" {
		t.Fatal(packageShort(a), packageFamily(a), packageFamily("odd"))
	}
	if p := packageOf(uint32(os.Getpid())); p != "" {
		t.Fatalf("this test belongs to no app, not to %q", p)
	}
	k := win.OpenKey(syscall.HKEY_CURRENT_USER, packagesKey[:len(packagesKey)-1], false)
	if k == 0 {
		t.Skip("no app packages here")
	}
	defer syscall.RegCloseKey(k)
	for i, full := range win.RegKeys(k) {
		s := packageTitle(full)
		if s == "" || s[0] == '@' {
			t.Errorf("%s: %q", full, s)
		}
		if i < 40 {
			t.Logf("%-70s %s", full, s)
		}
	}
}
