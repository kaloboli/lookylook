package decode

import (
	"math"
	"testing"
)

func TestDriveTemp(t *testing.T) {
	b := make([]byte, 24+3*16)
	Le.PutUint16(b[12:], 3)
	none := int16(-32768) // "not reported"
	Le.PutUint16(b[24+2:], uint16(none))
	Le.PutUint16(b[40+2:], 47)
	Le.PutUint16(b[56+2:], 61)
	if v := DriveTemp(b); v != 47 {
		t.Errorf("got %v", v)
	}
	Le.PutUint16(b[24+2:], 44)
	if v := DriveTemp(b); v != 44 {
		t.Errorf("the drive as a whole: got %v", v)
	}
	Le.PutUint16(b[12:], 900) // says more than it sent
	Le.PutUint16(b[24+2:], 0)
	Le.PutUint16(b[40+2:], 0)
	Le.PutUint16(b[56+2:], 0)
	if v := DriveTemp(b); v != 0 {
		t.Errorf("nothing to say: got %v", v)
	}
	if DriveTemp(nil) != 0 || DriveTemp(b[:10]) != 0 {
		t.Error("a short answer is no answer")
	}
}

func TestDriveModel(t *testing.T) {
	mk := func(maker, name string) []byte {
		b := make([]byte, 40)
		if maker != "" {
			Le.PutUint32(b[12:], uint32(len(b)))
			b = append(append(b, maker...), 0)
		}
		Le.PutUint32(b[16:], uint32(len(b)))
		b = append(append(b, name...), 0)
		Le.PutUint32(b[24:], uint32(len(b)))
		return append(b, "SECRET123\x00"...)
	}
	for _, c := range [][3]string{{"", "Samsung SSD 990 PRO 2TB", "Samsung SSD 990 PRO 2TB"}, {"NVMe    ", "WD_BLACK  SN850X ", "WD_BLACK SN850X"}, {"Kingston", "DataTraveler", "Kingston DataTraveler"}} {
		if v := DriveModel(mk(c[0], c[1])); v != c[2] {
			t.Errorf("%q, want %q", v, c[2])
		}
	}
	if DriveModel(make([]byte, 40)) != "" || DriveModel(nil) != "" {
		t.Error("no name is no name")
	}
}

func TestCoreTemp(t *testing.T) {
	b := make([]byte, CoreTempSize)
	put := func(o int, v float32) { Le.PutUint32(b[o:], math.Float32bits(v)) }
	Le.PutUint32(b[1024:], 95)
	Le.PutUint32(b[1536:], 2)
	Le.PutUint32(b[1540:], 1)
	put(1544, 60)
	put(1548, 65)
	put(1552, 90) // a core that isn't there
	if c, w := CoreTemp(b); c != 65 || w != 0 {
		t.Errorf("got %v, %v", c, w)
	}
	b[2687] = 1
	put(3204, 88)
	b[2684] = 1
	put(1544, 140)
	put(1548, 149)
	if c, w := CoreTemp(b); c != 65 || w != 88 {
		t.Errorf("Fahrenheit: got %v, %v", c, w)
	}
	b[2684], b[2685] = 0, 1
	put(1544, 40)
	put(1548, 30)
	if c, _ := CoreTemp(b); c != 65 {
		t.Errorf("distance from the limit: got %v", c)
	}
	if c, _ := CoreTemp(make([]byte, CoreTempSize)); c != 0 {
		t.Error("an empty block says nothing")
	}
}
