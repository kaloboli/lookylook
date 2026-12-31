package hub

import (
	"math"
	"slices"

	"lookylook/internal/model"
)

// calmApp collects one program's readings over a stretch.
type calmApp struct {
	last model.AppS
	v    [8][]float32
}

// Calmed is every program over a stretch of time, in place of one second of it.
type Calmed struct {
	Apps  []model.AppS                     `json:"a"`
	Sites map[string]map[string][2]float32 `json:"n"` // program -> service -> bytes a second, in and out
}

const calmMost = 1800 // seconds looked at for a percentile; more than that changes nothing you can see

// Calm gives the average of every program over a stretch, or with p the value
// that it stayed at or under for p percent of the time. A second in which a
// program did nothing counts as nought.
func (h *Hub) Calm(from, to int64, p float64) Calmed {
	_, step := h.grain(from, to)
	skip := max(1, (to-from)/max(step, 1000)/calmMost)
	apps, sites := map[string]*calmApp{}, map[[2]string]*[2][]float32{}
	seen, n := int64(0), 0
	h.eachRow(from, to, func(r *AppRow) {
		seen++
		if seen%skip != 0 {
			return
		}
		n++
		for i := range r.A {
			a := &r.A[i]
			c := apps[a.K]
			if c == nil {
				c = &calmApp{}
				apps[a.K] = c
			}
			c.last.K, c.last.N = a.K, a.N
			for j, v := range [...]float32{a.C, a.G, a.E, a.R + a.W, a.I, a.O, a.M, a.V} {
				if v > 0 {
					c.v[j] = append(c.v[j], v)
				}
			}
		}
		for k, m := range r.N {
			for s, b := range m {
				o := sites[[2]string{k, s}]
				if o == nil {
					o = &[2][]float32{}
					sites[[2]string{k, s}] = o
				}
				for j := range b {
					if b[j] > 0 {
						o[j] = append(o[j], b[j]/float32(max(r.S, 1)))
					}
				}
			}
		}
	})
	out := Calmed{Apps: make([]model.AppS, 0, len(apps)), Sites: map[string]map[string][2]float32{}}
	for _, c := range apps {
		a, one := c.last, func(j int) float32 { return calmOf(c.v[j], n, p) }
		a.C, a.G, a.E, a.R, a.I, a.O, a.M, a.V = one(0), one(1), one(2), one(3), one(4), one(5), one(6), one(7)
		out.Apps = append(out.Apps, a)
	}
	slices.SortFunc(out.Apps, func(a, b model.AppS) int {
		if a.K < b.K {
			return -1
		}
		return 1
	})
	for k, o := range sites {
		if v := [2]float32{calmOf(o[0], n, p), calmOf(o[1], n, p)}; v[0]+v[1] > 0 {
			if out.Sites[k[0]] == nil {
				out.Sites[k[0]] = map[string][2]float32{}
			}
			out.Sites[k[0]][k[1]] = v
		}
	}
	return out
}

// calmOf is the average of n values, or their p-th percentile. v holds the ones
// that aren't nought, and is sorted on the way.
func calmOf(v []float32, n int, p float64) float32 {
	if len(v) == 0 || n == 0 {
		return 0
	}
	if p <= 0 {
		sum := 0.0
		for _, x := range v {
			sum += float64(x)
		}
		return float32(sum / float64(n))
	}
	slices.Sort(v)
	if i := int(math.Ceil(p/100*float64(n)-1e-9)) - 1 - (n - len(v)); i >= 0 {
		return v[min(i, len(v)-1)]
	}
	return 0
}
