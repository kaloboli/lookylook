//go:build windows && standin

package main

import (
	"os"
	"reflect"
	"testing"
)

// Against structures from Microsoft's own headers, see standin/standin.c.
func TestReadsSettings(t *testing.T) {
	os.Remove(`C:\standin\nolocation`)
	f := &TuneFacts{}
	(&winTune{}).card(f)
	if f.WattNow != 220 || f.WattStd != 220 || f.WattMax != 242 || f.Offset != -45 || !f.OffsetOK {
		t.Errorf("%+v", f)
	}
	s, ok := ssdLink(`SCSI\DISK&VEN_NVME&PROD_TEST\1`, "x")
	if !ok || s != (SSDFact{"x", 3, 4, 4, 4}) { // the drive could do 5, the slot can't
		t.Errorf("%+v %v", s, ok)
	}
	want := &Air{Mine: &Net5{5180, 5210, 80, -48}, Others: []Net5{{5180, 5210, 80, -62}, {2412, 2412, 20, -63}}}
	if a := listen(); !reflect.DeepEqual(a, want) {
		t.Errorf("%+v", a)
	}
	if b := wifiBand(1201e6); b != "5" {
		t.Error(b)
	}
	os.WriteFile(`C:\standin\nolocation`, nil, 0o644)
	defer os.Remove(`C:\standin\nolocation`)
	if a := listen(); a == nil || !a.Denied {
		t.Errorf("%+v", a)
	}
}
