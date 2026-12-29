package detect

import (
	"math/rand"
	"strings"
	"testing"
	"time"

	"lookylook/internal/demo"
	"lookylook/internal/model"
)

type netRun struct {
	*Detector
	ids  []string
	last map[string]model.Incident
	sent int
}

func watch(two bool) *netRun {
	r := &netRun{Detector: New(), last: map[string]model.Incident{}}
	r.AsksTwo = two
	r.Emit = func(in *model.Incident) {
		if in.Kind != "net" {
			return
		}
		r.sent++
		if _, ok := r.last[in.ID]; !ok {
			r.ids = append(r.ids, in.ID)
		}
		r.last[in.ID] = *in
	}
	return r
}

func (r *netRun) play(ticks []model.Tick) []model.Incident {
	for i := range ticks {
		r.Push(&ticks[i])
	}
	r.CloseNet()
	var out []model.Incident
	for _, id := range r.ids {
		out = append(out, r.last[id])
	}
	return out
}

func hasCause(in model.Incident, kind string) bool {
	for _, c := range in.Causes {
		if c.Kind == kind {
			return true
		}
	}
	return false
}

func TestTheRealDropouts(t *testing.T) {
	ticks, lost := demo.Recording(nil)
	a := time.Date(2026, 12, 28, 12, 17, 49, 0, demo.CET).UnixMilli()
	in97, router := 0, 0
	for _, k := range ticks {
		if k.PN == -1 && k.T >= a && k.T <= a+232_000 {
			in97++
		}
		if k.PG == -1 {
			router++
		}
	}
	if in97 != 97 || router != 0 {
		t.Fatalf("the rebuilt recording has %d and %d lost, not 97 and 0", in97, router)
	}
	got := watch(false).play(ticks)
	if len(got) != 1 {
		t.Fatalf("%d events: %+v", len(got), got)
	}
	in := got[0]
	t.Logf("%s, %s, %s: %s %v", time.UnixMilli(in.T0).In(demo.CET).Format("15:04:05"), in.Title, in.What, in.Causes[0].Text, in.Causes[0].Ev)
	if in.Title != "Unstable connection" || in.Causes[0].Kind != "isp" || hasCause(in, "lan") || in.Open {
		t.Fatalf("%+v", in)
	}
	if in.Count != lost {
		t.Fatalf("counted %d of %d lost pings", in.Count, lost)
	}
	if s := time.UnixMilli(in.T0).In(demo.CET).Format("15:04:05"); s != "12:15:25" {
		t.Fatalf("starts at %s, and the first lost ping was at 12:15:25", s)
	}
	if in.Conf != "likely" {
		t.Fatalf("%s, though only one address was asked back then", in.Conf)
	}
	// The same trouble with a second address asked along: now it's certain.
	ticks, _ = demo.Recording(func(i int, lost bool) float32 {
		if lost {
			return -1
		}
		return 0
	})
	got = watch(true).play(ticks)
	if len(got) != 1 || got[0].Causes[0].Kind != "isp" || got[0].Conf != "strong" || hasCause(got[0], "lan") {
		t.Fatalf("%+v", got)
	}
}

// line makes n quiet seconds and lets fn change each of them.
func line(n int, fn func(i int, t *model.Tick)) []model.Tick {
	out := make([]model.Tick, n)
	for i := range out {
		out[i] = model.Tick{T: 1_800_000_000_000 + int64(i)*1000, PN: 20, PG: 1.5}
		fn(i, &out[i])
	}
	return out
}

func TestOneSlowReplyBlamesNothing(t *testing.T) {
	for _, ms := range []float32{27, 300, 900} {
		got := watch(true).play(line(400, func(i int, t *model.Tick) {
			if i >= 200 && i < 204 {
				t.PN, t.P2 = -1, -1
			}
			if i == 202 {
				t.PG = ms
			}
		}))
		if len(got) != 1 || hasCause(got[0], "lan") || got[0].Causes[0].Kind != "isp" || got[0].Conf != "strong" {
			t.Fatalf("a single %v ms: %+v", ms, got)
		}
	}
	// and a slow reply with nothing lost at all is not an event
	if got := watch(true).play(line(400, func(i int, t *model.Tick) {
		if i == 200 {
			t.PG = 400
		}
	})); len(got) != 0 {
		t.Fatalf("%+v", got)
	}
}

func TestRouterAndInternetLostTogether(t *testing.T) {
	got := watch(true).play(line(400, func(i int, t *model.Tick) {
		if i >= 200 && i < 206 {
			t.PN, t.PG, t.P2 = -1, -1, -1
		}
	}))
	if len(got) != 1 || got[0].Causes[0].Kind != "lan" || got[0].Conf != "strong" || hasCause(got[0], "isp") {
		t.Fatalf("%+v", got)
	}
	// Weak Wi-Fi loses at random, so the two don't always go missing in the same second.
	r := rand.New(rand.NewSource(4))
	got = watch(true).play(line(700, func(i int, t *model.Tick) {
		if i < 200 || i >= 500 {
			return
		}
		miss := func(p float32, was float32) float32 {
			if r.Float32() < p {
				return -1
			}
			return was
		}
		t.PG, t.PN = miss(.3, 4), miss(.45, 30)
		t.P2 = miss(.45, 30)
	}))
	if len(got) != 1 || got[0].Causes[0].Kind != "lan" || got[0].Conf != "strong" {
		t.Fatalf("%+v", got)
	}
	// Slow all the way through, nothing lost there: that's this link as well.
	got = watch(true).play(line(400, func(i int, t *model.Tick) {
		if i >= 200 && i < 220 {
			t.PG, t.PN = 90, 200
		}
	}))
	if len(got) != 1 || got[0].Causes[0].Kind != "lan" || got[0].Title != "Internet lagged" {
		t.Fatalf("%+v", got)
	}
}

func TestOneSilentAddressIsNoOutage(t *testing.T) {
	r := rand.New(rand.NewSource(5))
	quiet := func(i int, t *model.Tick) {
		if i >= 100 {
			t.PN, t.P2 = -1, 22
			if r.Intn(200) == 0 {
				t.P2 = -1 // the odd one gets lost on any line
			}
		}
	}
	if got := watch(true).play(line(4000, quiet)); len(got) != 0 {
		t.Fatalf("%d events, first %+v", len(got), got[0])
	}
	// While it stays silent, a real outage still has to show.
	got := watch(true).play(line(1500, func(i int, t *model.Tick) {
		quiet(i, t)
		if i >= 900 && i < 907 {
			t.P2 = -1
		}
	}))
	if len(got) != 1 || got[0].Count < 7 || got[0].Causes[0].Kind != "isp" || got[0].Conf != "strong" {
		t.Fatalf("%+v", got)
	}
}

func TestRandomLossIsStillTrouble(t *testing.T) {
	r := rand.New(rand.NewSource(6))
	lost := 0
	got := watch(true).play(line(900, func(i int, t *model.Tick) {
		if i >= 200 && i < 600 {
			t.P2 = 30
			if r.Float32() < .35 {
				t.PN = -1
				lost++
			}
			if r.Float32() < .35 {
				t.P2 = -1
			}
		}
	}))
	if len(got) != 1 || got[0].Title != "Unstable connection" || got[0].Causes[0].Kind != "isp" || got[0].Conf != "strong" {
		t.Fatalf("%+v", got)
	}
	if got[0].Count < lost*9/10 {
		t.Fatalf("counted %d of %d", got[0].Count, lost)
	}
}

func TestJoiningAndCounting(t *testing.T) {
	two := func(gap int) []model.Incident {
		return watch(true).play(line(600, func(i int, t *model.Tick) {
			if i >= 100 && i < 111 || i >= 111+gap && i < 122+gap {
				t.PN, t.P2 = -1, -1
			}
		}))
	}
	if g := two(40); len(g) != 1 || g[0].Count != 22 || g[0].What != "35% of pings lost over 1 min 2 s" {
		t.Fatalf("%+v", g)
	}
	if g := two(75); len(g) != 2 || g[0].Count != 11 || g[1].Count != 11 || g[0].Title != "Internet dropped out" || g[0].What != "Nothing came back for 11 s" {
		t.Fatalf("%+v", g)
	}
	// Longer than anything the detector remembers.
	n := 0
	g := watch(true).play(line(2600, func(i int, t *model.Tick) {
		if i >= 300 && i < 2200 && i%4 < 2 {
			t.PN, t.P2 = -1, -1
			n++
		}
	}))
	if len(g) != 1 || g[0].Count != n || !strings.HasPrefix(g[0].What, "50% of pings lost over 31 min") {
		t.Fatalf("%d lost, %+v", n, g)
	}
	// A ping lost now and then is ordinary.
	if g := watch(true).play(line(3600, func(i int, t *model.Tick) {
		if i%25 == 0 {
			t.PN, t.P2 = -1, -1
		}
	})); len(g) != 0 {
		t.Fatalf("%+v", g)
	}
	// Every other one isn't.
	if g := watch(true).play(line(400, func(i int, t *model.Tick) {
		if i > 200 && i < 240 && i%2 == 0 {
			t.PN, t.P2 = -1, -1
		}
	})); len(g) != 1 || g[0].Count != 19 {
		t.Fatalf("%+v", g)
	}
}

func TestFirstBoxPastTheRouter(t *testing.T) {
	run := func(ph float32) model.Incident {
		g := watch(true).play(line(400, func(i int, t *model.Tick) {
			if i >= 200 && i < 230 {
				t.PN, t.P2, t.PH = -1, -1, ph
			}
		}))
		if len(g) != 1 {
			t.Fatalf("%+v", g)
		}
		return g[0]
	}
	a, b, c := run(-1), run(8), run(0)
	if !strings.HasSuffix(a.Causes[0].Text, "on the line to your provider") || !strings.HasSuffix(b.Causes[0].Text, "past your provider's first box") || !strings.HasSuffix(c.Causes[0].Text, "at your provider or further") {
		t.Fatalf("%s\n%s\n%s", a.Causes[0].Text, b.Causes[0].Text, c.Causes[0].Text)
	}
	if a.Sig != b.Sig || b.Sig != c.Sig {
		t.Fatal("the same trouble has to count as the same")
	}
}

func TestShowsWhileItLasts(t *testing.T) {
	r := watch(true)
	k := line(300, func(i int, t *model.Tick) {
		if i >= 100 {
			t.PN, t.P2 = -1, -1
		}
	})
	for i := range k[:103] {
		r.Push(&k[i])
	}
	if r.sent != 1 || !r.last[r.ids[0]].Open {
		t.Fatalf("three seconds in, told %d times", r.sent)
	}
	for i := 103; i < 300; i++ {
		r.Push(&k[i])
	}
	if r.sent < 15 || r.sent > 25 || len(r.ids) != 1 || !strings.HasSuffix(r.last[r.ids[0]].What, " so far") {
		t.Fatalf("told %d times under %d names, %q", r.sent, len(r.ids), r.last[r.ids[0]].What)
	}
}

// As seen on a real PC on 29 December 2026: one ping in twenty got an answer,
// from either address, while a game and a browser went on as usual.
func deaf(i int, t *model.Tick) {
	if i >= 100 && i%20 != 0 {
		t.PN, t.P2, t.PH = -1, -1, 7
	}
	if i%3 != 0 {
		t.Conns = []model.ConnS{{K: "wow", A: "37.244.28.10", P: 3724, I: 300}}
	}
}

func TestUnansweredPingsAreNoOutage(t *testing.T) {
	r := watch(true)
	r.Remove = func(id string) { delete(r.last, id) }
	r.play(line(3000, deaf))
	if len(r.last) != 0 {
		t.Fatalf("%+v", r.last)
	}
	// The same with an ordinary connection tried beside the ping.
	if g := watch(true).play(line(3000, func(i int, t *model.Tick) {
		if deaf(i, t); t.P2 == -1 {
			t.P2 = 24
		}
	})); len(g) != 0 {
		t.Fatalf("%+v", g)
	}
	// Traffic inside the home proves nothing about the internet.
	g := watch(true).play(line(400, func(i int, t *model.Tick) {
		t.Conns = []model.ConnS{{K: "nas", A: "192.168.1.9", I: 9e5}}
		if i >= 100 && i < 160 {
			t.PN, t.P2 = -1, -1
		}
	}))
	if len(g) != 1 || g[0].Title != "Internet dropped out" {
		t.Fatalf("%+v", g)
	}
	// A real outage in the middle of ordinary use.
	g = watch(true).play(line(400, func(i int, t *model.Tick) {
		if deaf(i%100, t); i >= 100 && i < 160 {
			t.PN, t.P2, t.Conns = -1, -1, nil
		}
	}))
	if len(g) != 1 || g[0].What != "Nothing came back for 1 min" {
		t.Fatalf("%+v", g)
	}
}

func TestOneBurstIsNotAFullLine(t *testing.T) {
	run := func(busy int) model.Incident {
		w := watch(true)
		w.MaxNet = 2e6
		g := w.play(line(500, func(i int, t *model.Tick) {
			if i >= 100 && i < 300 && i%4 != 0 {
				t.PN, t.P2 = -1, -1
			}
			if i >= 110 && i < 110+busy {
				t.NI, t.Apps = 1.8e6, []model.AppS{{K: "firefox", I: 1.8e6}}
			}
		}))
		if len(g) != 1 {
			t.Fatalf("%d events", len(g))
		}
		return g[0]
	}
	if in := run(3); hasCause(in, "traffic") {
		t.Fatalf("blamed on 3 seconds of 200: %+v", in.Causes)
	}
	if in := run(180); in.Causes[0].Kind != "traffic" || in.Causes[0].App != "firefox" {
		t.Fatalf("%+v", in.Causes)
	}
}
