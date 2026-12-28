package tune

import (
	"math"
	"slices"

	"lookylook/internal/model"
	"lookylook/internal/store"
)

// Before and after. The hard part isn't the average, it's knowing when a
// difference is more than the usual ups and downs: a game runs at another speed
// in every place, and those spells last. So minutes are joined into blocks,
// blocks that resemble their neighbours count for less than one, and the bar is
// high enough to look at the result over and over without being fooled.

type Metric struct {
	Key  string
	Name string
	Unit string // fps, ms, W, or h for "times an hour"
	Up   bool   // more is better
	Game bool   // only while one game is in front
	Net  bool
	mean func(r *store.Minute) (v, weight float64) // weight 0 leaves the minute out
	rate func(r *store.Minute) (times int, seconds float64)
	need int // minutes on each side before anything is said
}

var allMetrics = []*Metric{
	{Key: "fps", Name: "Frames a second", Unit: "fps", Up: true, Game: true, need: 30, mean: func(r *store.Minute) (float64, float64) { return float64(r.F), float64(r.GN) }},
	{Key: "slow", Name: "Slowest frame each second", Unit: "ms", Game: true, need: 30, mean: func(r *store.Minute) (float64, float64) { return float64(r.S), float64(r.GN) }},
	{Key: "hitch", Name: "Hitches in an hour of play", Unit: "h", Game: true, need: 60, rate: func(r *store.Minute) (int, float64) { return r.H, float64(r.GN) }},
	{Key: "busy", Name: "Ping while the line is busy", Unit: "ms", Net: true, need: 4, mean: func(r *store.Minute) (float64, float64) {
		if r.LN < 8 {
			return 0, 0
		}
		return float64(r.L), float64(r.LN)
	}},
	{Key: "quiet", Name: "Ping while the line is quiet", Unit: "ms", Net: true, need: 60, mean: func(r *store.Minute) (float64, float64) { return float64(r.Q), float64(r.QN) }},
	{Key: "loss", Name: "Minutes with a lost ping, an hour", Unit: "h", Net: true, need: 120, rate: func(r *store.Minute) (int, float64) { return model.B2i(r.X > 0), float64(r.XN) }},
	{Key: "router", Name: "Ping to your router", Unit: "ms", Net: true, need: 60, mean: func(r *store.Minute) (float64, float64) { return float64(r.R), float64(r.RN - r.RX) }},
	{Key: "rloss", Name: "Minutes with a lost ping to the router, an hour", Unit: "h", Net: true, need: 120, rate: func(r *store.Minute) (int, float64) { return model.B2i(r.RX > 0), float64(r.RN) }},
	{Key: "rspike", Name: "Minutes your router took over 20 ms, an hour", Unit: "h", Net: true, need: 120, rate: func(r *store.Minute) (int, float64) {
		if r.RW == 0 { // recorded before this was kept
			return 0, 0
		}
		return model.B2i(r.RW >= spikeMs), float64(r.RN)
	}},
	{Key: "disk", Name: "Slowest disk request each second", Unit: "ms", need: 60, mean: func(r *store.Minute) (float64, float64) { return float64(r.D), float64(r.N) }},
	{Key: "driver", Name: "Longest driver hold-up each minute", Unit: "ms", need: 60, mean: func(r *store.Minute) (float64, float64) { return float64(r.V), float64(r.N) }},
	{Key: "stall", Name: "Seconds the whole PC stood still, an hour", Unit: "h", need: 240, rate: func(r *store.Minute) (int, float64) { return r.Z, float64(r.N) }},
	{Key: "fpw", Name: "Frames a second for each 100 W", Unit: "", Up: true, Game: true, need: 30, mean: func(r *store.Minute) (float64, float64) {
		if r.W < 20 || r.GN < r.N*9/10 {
			return 0, 0
		}
		return float64(r.F / r.W * 100), float64(r.GN)
	}},
	{Key: "watts", Name: "Power, processor and graphics card", Unit: "W", Game: true, need: 30, mean: func(r *store.Minute) (float64, float64) { return float64(r.W), float64(r.GN) }},
}

// spikeMs is what a router at home should never need for an answer.
const spikeMs = 20

func metricOf(k string) *Metric {
	for _, m := range allMetrics {
		if m.Key == k {
			return m
		}
	}
	return nil
}

// Result is one number before and after.
type Result struct {
	Key   string  `json:"key"`
	Name  string  `json:"name"`
	Unit  string  `json:"unit"`
	Up    bool    `json:"up,omitempty"`
	Game  bool    `json:"game,omitempty"`
	A     float64 `json:"a"`
	B     float64 `json:"b"`
	Pct   float64 `json:"pct"` // change from A to B, %
	Lo    float64 `json:"lo"`  // and where it almost certainly lies
	Hi    float64 `json:"hi"`
	MinsA int     `json:"minsA"` // minutes that count
	MinsB int     `json:"minsB"`
	Need  int     `json:"need"`
	Say   string  `json:"say"` // none, early, better, worse, same, unclear

	Before []float64  `json:"before,omitempty"` // blocks, oldest first
	After  []float64  `json:"after,omitempty"`
	Band   [2]float64 `json:"band"` // where 8 in 10 of the blocks before lie
}

type blockV struct {
	v, w float64
	t    int64
}

const blockMins = 5

// blocks joins minutes of the same spell into fives.
func (m *Metric) blocks(l []store.Minute) (out []blockV, mins int, times int, secs float64) {
	var last int64
	var cur blockV
	n := 0
	put := func() {
		if n > 0 && cur.w > 0 {
			cur.v /= cur.w
			out = append(out, cur)
		}
		cur, n = blockV{}, 0
	}
	size := blockMins
	if m.Key == "busy" { // busy spells are short and rare
		size = 2
	}
	for i := range l {
		r := &l[i]
		var v, w float64
		if m.rate != nil {
			k, s := m.rate(r)
			if s <= 0 {
				continue
			}
			times, secs = times+k, secs+s
			v, w = float64(k)*3600/s, s
		} else if v, w = m.mean(r); w <= 0 || v <= 0 {
			continue
		}
		mins++
		if n >= size || r.T-last > 10*60_000 {
			put()
		}
		if n == 0 {
			cur.t = r.T
		}
		cur.v, cur.w, n, last = cur.v+v*w, cur.w+w, n+1, r.T
	}
	put()
	return
}

// logSpread gives the average and variance of the logs, and how many blocks'
// worth of independent evidence there is.
func logSpread(b []blockV) (mean, vari, eff float64) {
	n := float64(len(b))
	if n == 0 {
		return
	}
	x := make([]float64, len(b))
	for i := range b {
		x[i] = math.Log(b[i].v)
		mean += x[i] / n
	}
	if n < 2 {
		return mean, 0, 1
	}
	var c float64
	for i := range x {
		d := x[i] - mean
		vari += d * d
		if i > 0 {
			c += d * (x[i-1] - mean)
		}
	}
	rho := 0.0
	if vari > 0 {
		rho = math.Max(0, math.Min(.95, c/vari+1/n)) // short runs look less alike than they are
	}
	return mean, vari / (n - 1), math.Max(1, n*(1-rho)/(1+rho))
}

// tail is how far out to look for 95 in 100 with this much evidence (Student's t).
func tail(df float64) float64 {
	t := [][2]float64{{1, 12.7}, {2, 4.30}, {3, 3.18}, {4, 2.78}, {5, 2.57}, {6, 2.45}, {8, 2.31}, {10, 2.23}, {15, 2.13}, {20, 2.09}, {30, 2.04}, {60, 2}, {1e9, 1.96}}
	if df <= 1 {
		return t[0][1]
	}
	for i := 1; i < len(t); i++ {
		if df <= t[i][0] {
			f := (1/t[i-1][0] - 1/df) / (1/t[i-1][0] - 1/t[i][0])
			return t[i-1][1] + f*(t[i][1]-t[i-1][1])
		}
	}
	return 1.96
}

// inBeta is the chance that a share drawn from Beta(a, b) lies under x.
func inBeta(a, b, x float64) float64 {
	if x <= 0 {
		return 0
	}
	if x >= 1 {
		return 1
	}
	if x > (a+1)/(a+b+2) {
		return 1 - inBeta(b, a, 1-x)
	}
	la, _ := math.Lgamma(a)
	lb, _ := math.Lgamma(b)
	lab, _ := math.Lgamma(a + b)
	front := math.Exp(lab-la-lb+a*math.Log(x)+b*math.Log(1-x)) / a
	f, c, d := 1.0, 1.0, 0.0 // Lentz's continued fraction
	for i := 0; i <= 300; i++ {
		m, n := float64(i/2), 1.0
		if i > 0 && i%2 == 0 {
			n = m * (b - m) * x / ((a + 2*m - 1) * (a + 2*m))
		} else if i > 0 {
			n = -(a + m) * (a + b + m) * x / ((a + 2*m) * (a + 2*m + 1))
		}
		d = 1 / nonZero(1+n*d)
		c = nonZero(1 + n/c)
		f *= c * d
		if math.Abs(1-c*d) < 1e-10 {
			break
		}
	}
	return front * (f - 1)
}

func nonZero(v float64) float64 {
	if math.Abs(v) < 1e-30 {
		return 1e-30
	}
	return v
}

// ratio is the range in which 95 in 100 true ratios of two rates would lie,
// after ka times in sa seconds and kb times in sb.
func ratio(ka, kb, sa, sb float64) (lo, hi float64) {
	at := func(a, b, want float64) float64 {
		l, h := 0.0, 1.0
		for i := 0; i < 60; i++ {
			if m := (l + h) / 2; inBeta(a, b, m) < want {
				l = m
			} else {
				h = m
			}
		}
		return (l + h) / 2
	}
	odds := func(p float64) float64 { return p / math.Max(1-p, 1e-9) * sa / sb }
	if kb > 0 {
		lo = odds(at(kb, ka+1, .025))
	}
	hi = 1e9
	if ka > 0 {
		hi = odds(at(kb+1, ka, .975))
	}
	return
}

func (m *Metric) compare(before, after []store.Minute) Result {
	a, ma, ka, sa := m.blocks(before)
	b, mb, kb, sb := m.blocks(after)
	r := Result{Key: m.Key, Name: m.Name, Unit: m.Unit, Up: m.Up, Game: m.Game, MinsA: ma, MinsB: mb, Need: m.need, Say: "early"}
	r.Before, r.After = newest(a), newest(b)
	r.Band = band(a)
	if ma == 0 {
		r.Say = "none"
	}
	if m.rate != nil {
		if sa > 0 {
			r.A = float64(ka) * 3600 / sa
		}
		if sb > 0 {
			r.B = float64(kb) * 3600 / sb
		}
		if ma < m.need || mb < m.need {
			return r
		}
		if ka == 0 && kb == 0 {
			r.Say = "same"
			return r
		}
		// Rare things come in bursts, so two of them count as one.
		lo, hi := ratio(float64(ka)/2, float64(kb)/2, sa, sb)
		r.Lo, r.Hi = math.Max(-100, (lo-1)*100), math.Min(9999, (hi-1)*100)
		if r.Pct = 9999; ka > 0 {
			r.Pct = (r.B/r.A - 1) * 100
		}
		r.judge(20)
		return r
	}
	av, va, ea := logSpread(a)
	bv, vb, eb := logSpread(b)
	if len(a) > 0 {
		r.A = math.Exp(av)
	}
	if len(b) > 0 {
		r.B = math.Exp(bv)
	}
	if len(a) > 0 && len(b) > 0 {
		r.Pct = pctOf(bv - av)
	}
	if ma < m.need || mb < m.need || len(a) < 2 || len(b) < 2 {
		return r
	}
	// A short stretch after the change shows too little of its own ups and downs,
	// so it is assumed to vary at least as much as the time before. And a stretch
	// is never worth more than its blocks would be at the likeness seen before.
	eb = math.Max(1, math.Min(eb, float64(len(b))*ea/float64(len(a))))
	vb = math.Max(vb, va)
	se := math.Sqrt(va/ea + vb/eb)
	z := tail(ea + eb - 2)
	d := bv - av
	r.Lo, r.Hi = pctOf(d-z*se), pctOf(d+z*se)
	r.judge(3)
	return r
}

func pctOf(d float64) float64 { return math.Max(-99.9, math.Min(9999, (math.Exp(d)-1)*100)) }

// judge puts the range into a word. near is how small a change is no change.
func (r *Result) judge(near float64) {
	good, bad := r.Lo > 0, r.Hi < 0
	if !r.Up {
		good, bad = bad, good
	}
	switch {
	case good && math.Abs(r.Pct) >= 1:
		r.Say = "better"
	case bad && math.Abs(r.Pct) >= 1:
		r.Say = "worse"
	case r.Lo > -near && r.Hi < near:
		r.Say = "same"
	default:
		r.Say = "unclear"
	}
}

func band(b []blockV) (out [2]float64) {
	if len(b) < 3 {
		return
	}
	v := make([]float64, len(b))
	for i := range b {
		v[i] = b[i].v
	}
	slices.Sort(v)
	return [2]float64{v[len(v)/10], v[len(v)-1-len(v)/10]}
}

// newest keeps the newest blocks, few enough to draw.
func newest(b []blockV) []float64 {
	if len(b) > 72 {
		b = b[len(b)-72:]
	}
	out := make([]float64, len(b))
	for i := range b {
		out[i] = math.Round(b[i].v*1000) / 1000
	}
	return out
}
