package detect

import (
	"math"
	"math/rand"
	"slices"
	"testing"
)

func TestBeatIsFound(t *testing.T) {
	for _, c := range []struct {
		every float64
		n     int
	}{{5, 80}, {20, 15}, {20.4, 41}, {59.7, 12}, {300, 9}} {
		r := rand.New(rand.NewSource(3))
		var at []int64
		for i := 0; i < c.n; i++ {
			at = append(at, 1_700_000_000+int64(float64(i)*c.every+r.Float64()*.5))
		}
		b, ok := FindBeat(at)
		if !ok || math.Abs(b.Every-c.every) > .02*c.every || len(b.Hits) < c.n-1 {
			t.Errorf("every %v s: found %v, %v s, %d of %d times", c.every, ok, b.Every, len(b.Hits), c.n)
		}
	}
}

func TestBeatSurvivesGapsAndStrays(t *testing.T) {
	var at []int64
	for i := int64(0); i < 30; i++ {
		if i%9 != 4 { // now and then it isn't noticed
			at = append(at, 1000+i*20)
		}
	}
	at = append(at, 1007, 1233, 1391, 1590) // the last one comes after the beat's last
	slices.Sort(at)
	b, ok := FindBeat(at)
	if !ok || math.Abs(b.Every-20) > .3 {
		t.Fatalf("%v %+v", ok, b)
	}
}

func TestBeatNotInRandomTimes(t *testing.T) {
	r := rand.New(rand.NewSource(11))
	for _, mean := range []float64{6, 15, 40, 120} {
		for try := 0; try < 1500; try++ {
			var at []int64
			for x := 0.0; x < 7200 && len(at) < 300; {
				x += 2 + r.ExpFloat64()*mean
				if r.Float64() < .2 { // trouble comes in clusters
					x += 200
				}
				at = append(at, int64(x))
			}
			if b, ok := FindBeat(at); ok {
				t.Fatalf("one in about %v s: a beat of %v s, %d times", mean, b.Every, len(b.Hits))
			}
		}
	}
}

func TestBeatNeedsTime(t *testing.T) {
	if b, ok := FindBeat([]int64{0, 20, 40, 60, 80}); ok {
		t.Fatalf("five times is no beat: %+v", b)
	}
	if _, ok := FindBeat(nil); ok {
		t.Fatal("found a beat in nothing")
	}
}
