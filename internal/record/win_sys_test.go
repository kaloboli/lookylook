//go:build windows

package record

import (
	"testing"
	"unicode/utf16"
)

func TestAidaText(t *testing.T) {
	x := `<pwr><id>PCPUPKG</id><label>CPU Package</label><value>43.21</value></pwr>`
	one := append([]byte(x), 0, 0, 7, 7)
	var two []byte
	for _, u := range utf16.Encode([]rune(x)) {
		two = append(two, byte(u), byte(u>>8))
	}
	two = append(two, 0, 0, 7, 7)
	for _, b := range [][]byte{one, two} {
		if s := aidaText(b); s != x || parseWatts(s) != 43.21 {
			t.Errorf("%q", s)
		}
	}
}
