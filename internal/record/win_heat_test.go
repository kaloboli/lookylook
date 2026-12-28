//go:build windows

package record

import (
	"math"
	"syscall"
	"testing"
	"unsafe"

	"lookylook/internal/decode"
	"lookylook/internal/win"
)

// Drives in a virtual machine often say nothing. What does come back has to make sense.
func TestDriveWarmth(t *testing.T) {
	l := driveWarmth()
	t.Logf("%d drives answered: %v", len(l), l)
	for _, d := range l {
		if d.N == "" || d.C < 1 || d.C > 120 {
			t.Errorf("odd: %+v", d)
		}
	}
	// The name is asked the same way, and every drive has one.
	h, err := syscall.CreateFile(syscall.StringToUTF16Ptr(`\\.\PhysicalDrive0`), 0, syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE, nil, syscall.OPEN_EXISTING, 0, 0)
	if err != nil {
		t.Skip("no first drive here: ", err)
	}
	defer syscall.CloseHandle(h)
	if n := decode.DriveModel(askDrive(h, askModel, make([]byte, 1024))); n == "" {
		t.Error("the first drive has no name")
	} else {
		t.Log(n)
	}
}

// Plays Core Temp: shares a block under its name and reads it back.
func TestReadCoreTemp(t *testing.T) {
	if c, _ := readCoreTemp(); c != 0 {
		t.Skip("Core Temp is running here")
	}
	h, err := syscall.CreateFileMapping(syscall.InvalidHandle, nil, syscall.PAGE_READWRITE, 0, 8192, syscall.StringToUTF16Ptr("CoreTempMappingObjectEx"))
	if err != nil {
		t.Fatal(err)
	}
	defer syscall.CloseHandle(h)
	v, err := syscall.MapViewOfFile(h, syscall.FILE_MAP_WRITE, 0, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer syscall.UnmapViewOfFile(v)
	b := unsafe.Slice((*byte)(win.Ptr(v)), decode.CoreTempSize)
	decode.Le.PutUint32(b[1536:], 1)
	decode.Le.PutUint32(b[1540:], 1)
	decode.Le.PutUint32(b[1544:], math.Float32bits(61))
	if c, _ := readCoreTemp(); c != 61 {
		t.Errorf("got %v", c)
	}
}
