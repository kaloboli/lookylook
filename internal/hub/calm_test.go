package hub

import (
	"testing"

	"lookylook/internal/model"
)

func TestCalmOf(t *testing.T) {
	v := func() []float32 { return []float32{30, 10, 20, 40} }
	for _, c := range []struct {
		n    int
		p    float64
		want float32
	}{{4, 0, 25}, {8, 0, 12.5}, {4, 50, 20}, {4, 75, 30}, {4, 99, 40}, {8, 50, 0}, {8, 75, 20}, {4, 1, 10}} {
		if got := calmOf(v(), c.n, c.p); got != c.want {
			t.Errorf("n %d, p %v: got %v, want %v", c.n, c.p, got, c.want)
		}
	}
	if calmOf(nil, 5, 95) != 0 || calmOf(v(), 0, 0) != 0 {
		t.Error("nothing should be nought")
	}
}

func TestCalm(t *testing.T) {
	h, err := New(t.TempDir(), true)
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	t0 := int64(1_800_000_000_000)
	for i := int64(0); i < 100; i++ {
		k := &model.Tick{T: t0 + i*1000, PG: 1, PN: 20, Apps: []model.AppS{{K: "aa", N: 2, C: float32(i + 1), M: 50}}}
		if i >= 90 { // busy for the last ten seconds only
			k.Apps = append(k.Apps, model.AppS{K: "bb", C: 50, R: 10, W: 5})
			k.Conns = []model.ConnS{{K: "bb", H: "example.net", A: "203.0.113.9", I: 1000}}
		}
		h.Push(k)
	}
	get := func(p float64) (a, b model.AppS, c Calmed) {
		c = h.Calm(t0, t0+99_999, p)
		for _, x := range c.Apps {
			if x.K == "aa" {
				a = x
			} else {
				b = x
			}
		}
		return
	}
	a, b, c := get(0)
	if a.C != 50.5 || a.M != 50 || a.N != 2 || b.C != 5 || b.R != 1.5 {
		t.Errorf("average: %+v %+v", a, b)
	}
	if len(c.Sites["bb"]) != 1 {
		t.Errorf("sites: %v", c.Sites)
	}
	if a, b, _ := get(95); a.C != 95 || b.C != 50 {
		t.Errorf("p95: %+v %+v", a, b)
	}
	if a, b, c := get(50); a.C != 50 || b.C != 0 || len(c.Sites) != 0 {
		t.Errorf("p50: %+v %+v %v", a, b, c.Sites)
	}
}
