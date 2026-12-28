package decode

import (
	"math"
	"strings"
)

// DriveTemp reads Windows' answer to "how warm is this drive"
// (STORAGE_TEMPERATURE_DATA_DESCRIPTOR). The first sensor is the drive as a
// whole, any others are parts of it. Zero means it doesn't say.
func DriveTemp(b []byte) float32 {
	if len(b) < 24 {
		return 0
	}
	for i := 0; i < int(Le.Uint16(b[12:])) && 24+(i+1)*16 <= len(b); i++ {
		if c := int16(Le.Uint16(b[24+i*16+2:])); c > 0 && c < 150 {
			return float32(c)
		}
	}
	return 0
}

// DriveModel reads the name out of STORAGE_DEVICE_DESCRIPTOR. The serial number
// is in there too and is left alone.
func DriveModel(b []byte) string {
	if len(b) < 20 {
		return ""
	}
	at := func(o int) string {
		p := int(Le.Uint32(b[o:]))
		if p < 20 || p >= len(b) {
			return ""
		}
		s, _, _ := strings.Cut(string(b[p:]), "\x00")
		return strings.Join(strings.Fields(s), " ")
	}
	maker, name := at(12), at(16)
	if maker == "" || maker == "NVMe" || maker == "ATA" || strings.HasPrefix(name, maker) {
		return name
	}
	return strings.TrimSpace(maker + " " + name)
}

// CoreTempSize is how much of Core Temp's shared block is read.
const CoreTempSize = 3716

// CoreTemp reads the block Core Temp shares, CORE_TEMP_SHARED_DATA_EX: the
// hottest core, and the processor's watts if it knows them.
func CoreTemp(b []byte) (temp, watts float32) {
	if len(b) < CoreTempSize {
		return 0, 0
	}
	f32 := func(o int) float32 { return math.Float32frombits(Le.Uint32(b[o:])) }
	cores, chips := int(Le.Uint32(b[1536:])), int(Le.Uint32(b[1540:]))
	if cores < 1 || chips < 1 || cores > 256 || chips > 128 {
		return 0, 0
	}
	fahrenheit, below := b[2684] != 0, b[2685] != 0
	for i := 0; i < min(cores*chips, 256); i++ {
		t := f32(1544 + i*4)
		if below { // told as how far it is from its limit
			if fahrenheit {
				t = t * 5 / 9
			}
			t = float32(Le.Uint32(b[1024+i/cores*4:])) - t
		} else if fahrenheit {
			t = (t - 32) * 5 / 9
		}
		if t > temp && t < 150 {
			temp = t
		}
	}
	if b[2687] != 0 {
		for i := 0; i < chips; i++ {
			if w := f32(3204 + i*4); w > 0 && w < 600 {
				watts += w
			}
		}
	}
	return temp, watts
}
