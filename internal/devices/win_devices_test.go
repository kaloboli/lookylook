//go:build windows

package devices

import (
	"testing"
	"unicode/utf16"
	"unsafe"

	"lookylook/internal/decode"
	"lookylook/internal/model"
	"lookylook/internal/win"
)

func TestDevicesOnWindows(t *testing.T) {
	set, _, _ := pDevList.Call(0, 0, 0, 6)
	r := &devReader{set: set, info: win.Alloc(32), key: win.Alloc(24), buf: win.Alloc(8192)}
	n, named := 0, 0
	for i := 0; ; i++ {
		clear(r.info)
		decode.Le.PutUint32(r.info, 32)
		if ok, _, _ := pDevEnum.Call(set, uintptr(i), win.Addr(r.info)); ok == 0 {
			break
		}
		n++
		if r.text(9, 7) != "" {
			named++
		}
		t.Logf("%q class %q hw %q svc %q driver %q %q", model.FirstNonEmpty(r.text(14, 0xC), r.text(2, 0)), r.text(9, 7), r.list(gDevice, 3), r.text(6, 4), r.str(gDriver, 3), r.text(11, 9))
		if i == 0 {
			ok, _, e := pDevProp.Call(set, win.Addr(r.info), win.Addr(r.key), win.Addr(r.buf[8000:]), win.Addr(r.buf), 4000, win.Addr(r.buf[8100:]), 0)
			t.Logf("newer call: %d %v", ok, e)
		}
	}
	pDevFree.Call(set)
	if n == 0 || named == 0 {
		t.Fatalf("%d devices, %d with a class", n, named)
	}
	hw, err := ReadHardware()
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%d shown, %d plain, board %+v, memory %+v", len(hw.Devices), hw.Plain, hw.Board, hw.RAM)
}

// Writes made-up driver facts into Wine's registry and reads them back through
// the same calls the app uses. Never does this on a real PC.
func TestDriverFacts(t *testing.T) {
	if win.Ntdll.NewProc("wine_get_version").Find() != nil {
		t.Skip("only under Wine")
	}
	put := setupapi.NewProc("SetupDiSetDevicePropertyW")
	set, _, _ := pDevList.Call(0, 0, 0, 6)
	defer pDevFree.Call(set)
	r := &devReader{set: set, info: win.Alloc(32), key: win.Alloc(24), buf: win.Alloc(8192)}
	wide := func(s string) []byte {
		var b []byte
		for _, u := range append(utf16.Encode([]rune(s)), 0) {
			b = append(b, byte(u), byte(u>>8))
		}
		return b
	}
	when := int64(1785888000000) // 5 August 2026
	ft := make([]byte, 8)
	decode.Le.PutUint64(ft, uint64((when+11644473600000)*10000))
	done := false
	for i := 0; !done; i++ {
		clear(r.info)
		decode.Le.PutUint32(r.info, 32)
		if ok, _, _ := pDevEnum.Call(set, uintptr(i), win.Addr(r.info)); ok == 0 {
			t.Fatal("no display adapter")
		}
		if r.text(9, 7) != "Display" {
			continue
		}
		done = true
		for _, x := range []struct {
			pid uint32
			typ uintptr
			b   []byte
		}{{3, 0x12, wide("32.0.16.2147")}, {9, 0x12, wide("NVIDIA")}, {2, 0x10, ft}} {
			*(*win.Guid)(unsafe.Pointer(&r.key[0])) = gDriver
			decode.Le.PutUint32(r.key[16:], x.pid)
			b := win.Alloc(len(x.b))
			copy(b, x.b)
			if ok, _, e := put.Call(set, win.Addr(r.info), win.Addr(r.key), x.typ, win.Addr(b), uintptr(len(b)), 0); ok == 0 {
				t.Fatal(e)
			}
		}
	}
	hw, err := ReadHardware()
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range hw.Devices {
		if d.Kind == "gpu" {
			if d.Ver != "32.0.16.2147" || d.From != "NVIDIA" || d.Date != when || nvVersion(d.Ver) != "621.47" {
				t.Fatalf("%+v", d)
			}
			t.Logf("%+v", d)
			return
		}
	}
	t.Fatal("the graphics card is not in the list")
}
