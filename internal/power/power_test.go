package power

import (
	"testing"

	"lookylook/internal/model"
)

func TestWattsGuess(t *testing.T) {
	for n, want := range map[string]float64{"AMD Ryzen 5 7600 6-Core Processor": 88, "AMD Ryzen 7 7800X3D 8-Core Processor": 120, "AMD Ryzen 9 7950X 16-Core Processor": 200, "13th Gen Intel(R) Core(TM) i7-13700K": 230, "AMD Ryzen 7 7840HS w/ Radeon": 54, "Something else": 100} {
		if _, m := Range(n); m != want {
			t.Errorf("%s: %v", n, m)
		}
	}
	i, m := Range("AMD Ryzen 5 7600 6-Core Processor")
	if a, b, c := Guess(i, m, 0), Guess(i, m, 8), Guess(i, m, 100); a != 24 || c != 88 || b < 30 || b > 45 {
		t.Errorf("%v %v %v", a, b, c)
	}
}

func TestShareWatts(t *testing.T) {
	idle := [2]float32{20, 15}
	a := map[string]*model.AppS{"game": {C: 10, G: 90}, "idle": {}, "chat": {C: 10}}
	Share(&idle, 60, 215, a)
	if a["game"].E != 220 || a["chat"].E != 20 || a["idle"].E != 0 {
		t.Errorf("%v %v %v", a["game"].E, a["chat"].E, a["idle"].E)
	}
	b := map[string]*model.AppS{"x": {G: 50}}
	Share(&idle, 0, 115, b) // no processor reading
	if b["x"].E < 99 || b["x"].E > 101 {
		t.Errorf("%v", b["x"].E)
	}
}
