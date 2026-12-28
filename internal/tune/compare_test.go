package tune

import (
	"math"
	"math/rand"
	"testing"

	"lookylook/internal/model"
	"lookylook/internal/store"
)

// play invents minutes of a game whose speed depends on the place, which
// changes every quarter of an hour or so, with a little jitter on top.
func play(r *rand.Rand, t0 int64, mins int, base float64) []store.Minute {
	var out []store.Minute
	t, place := t0, 0.0
	left := 0
	for i := 0; i < mins; i++ {
		if left == 0 {
			place, left = r.NormFloat64()*.12, 5+r.Intn(25)
		}
		if i > 0 && i%90 == 0 {
			t += 3 * 3600_000 // another session
		}
		left--
		f := base * math.Exp(place+r.NormFloat64()*.03)
		out = append(out, store.Minute{T: t, N: 60, G: "wow", GN: 60, F: float32(f), S: float32(1000 / f * 1.4), H: model.B2i(r.Float64() < .02), Q: float32(25 + r.NormFloat64()), QN: 55, XN: 60, RN: 60, R: 1})
		t += 60_000
	}
	return out
}

// Nothing changed, and someone looks at the result every ten minutes for hours.
// It may be fooled now and then, not often.
func TestNoChangeSaysNothing(t *testing.T) {
	r := rand.New(rand.NewSource(7))
	fps, fooled, once := metricOf("fps"), 0, 0
	const runs = 300
	for i := 0; i < runs; i++ {
		a, b := play(r, 0, 600, 120), play(r, 1e9, 300, 120)
		hit := false
		for n := 30; n <= 300; n += 10 {
			s := fps.compare(a, b[:n]).Say
			hit = hit || s == "better" || s == "worse"
			if n == 300 && (s == "better" || s == "worse") {
				once++
			}
		}
		fooled += model.B2i(hit)
	}
	t.Logf("fooled at the end %.1f%%, at any moment in five hours %.1f%%", float64(once)*100/runs, float64(fooled)*100/runs)
	if once > runs*4/100 || fooled > runs*9/100 {
		t.Error("too easily fooled")
	}
}

func TestRealChangeIsFound(t *testing.T) {
	r := rand.New(rand.NewSource(9))
	fps := metricOf("fps")
	for _, c := range []struct {
		gain       float64
		mins       int
		atLeast    int // of 100
		wrongWay   int
		wantWithin float64
	}{{1.08, 600, 40, 1, 12}, {1.15, 180, 50, 0, 15}, {1.25, 120, 80, 0, 18}, {.8, 180, 85, 0, 14}} {
		found, wrong, off := 0, 0, 0.0
		for i := 0; i < 100; i++ {
			x := fps.compare(play(r, 0, 900, 120), play(r, 1e9, c.mins, 120*c.gain))
			want := "better"
			if c.gain < 1 {
				want = "worse"
			}
			found += model.B2i(x.Say == want)
			wrong += model.B2i(x.Say != want && (x.Say == "better" || x.Say == "worse"))
			off = math.Max(off, math.Abs(x.Pct-(c.gain-1)*100))
			if x.Lo > x.Pct || x.Hi < x.Pct {
				t.Fatal("range doesn't hold its own middle", x)
			}
		}
		t.Logf("a change of %+.0f%% over %d min: found %d of 100, wrong way %d, worst miss %.0f points", (c.gain-1)*100, c.mins, found, wrong, off)
		if found < c.atLeast || wrong > c.wrongWay {
			t.Error("missed too often, or got it backwards")
		}
	}
}

func TestRates(t *testing.T) {
	mk := func(n, every int) (l []store.Minute) {
		for i := 0; i < n; i++ {
			l = append(l, store.Minute{T: int64(i) * 60_000, N: 60, G: "wow", GN: 60, F: 100, S: 12, H: model.B2i(every > 0 && i%every == 0), XN: 60})
		}
		return
	}
	h := metricOf("hitch")
	for _, c := range []struct {
		a, b []store.Minute
		say  string
	}{
		{mk(600, 10), mk(30, 0), "early"}, // half an hour without one proves little
		{mk(600, 10), mk(300, 0), "better"},
		{mk(600, 10), mk(300, 10), "unclear"},
		{mk(6000, 5), mk(6000, 5), "same"},
		{mk(600, 0), mk(300, 0), "same"},
		{mk(600, 30), mk(300, 4), "worse"},
		{nil, mk(300, 4), "none"},
	} {
		if x := h.compare(c.a, c.b); x.Say != c.say {
			t.Errorf("%d and %d minutes: %s (%+v), want %s", len(c.a), len(c.b), x.Say, x, c.say)
		}
	}
}

// Pings during downloads: rare, short, and very different once a queue is gone.
func TestBusyLine(t *testing.T) {
	r := rand.New(rand.NewSource(3))
	mk := func(t0 int64, spells int, ms float64) (l []store.Minute) {
		for i := 0; i < spells; i++ {
			for k := 0; k < 3; k++ {
				l = append(l, store.Minute{T: t0 + int64(i)*5400_000 + int64(k)*60_000, N: 60, L: float32(ms * math.Exp(r.NormFloat64()*.25)), LN: 50, Q: 26, QN: 5, XN: 60})
			}
		}
		return
	}
	x := metricOf("busy").compare(mk(0, 12, 240), mk(1e10, 3, 40))
	if x.Say != "better" || x.Pct > -70 {
		t.Errorf("%+v", x)
	}
	if x = metricOf("busy").compare(mk(0, 12, 240), mk(1e10, 3, 240)); x.Say == "better" || x.Say == "worse" {
		t.Errorf("%+v", x)
	}
}

func TestRatio(t *testing.T) {
	// checked against SciPy: beta.ppf(.025, 10, 21) and beta.ppf(.975, 11, 20), as odds
	lo, hi := ratio(20, 10, 100, 100)
	if math.Abs(lo-.2090) > .0005 || math.Abs(hi-1.1192) > .0005 {
		t.Errorf("%.4f to %.4f", lo, hi)
	}
	if v := inBeta(2, 3, .4); math.Abs(v-.5248) > 1e-4 {
		t.Error(v)
	}
}
