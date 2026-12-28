package app

import (
	"math/rand"
	"strings"
	"testing"
	"time"

	"lookylook/internal/model"
)

// Three stretches of the real recording of 28 December 2026, second by second,
// as exported: what the ping to 1.1.1.1 said. x is a lost one.
var realPings = map[string]string{
	"12:15:22": "40 40 82 x 40 40 x x 40 40 84 x 44 54 62 x x 59 74 x x x 61 45 x x 60",
	"12:18:43": "68 86 x 41 42 49 x x 50 80 98 x x 68 x x x 61 85 x x 55 76 x x x x",
	"12:21:16": "49 73 73 53 78 67 x x x 58 83 x 55 41 76 x x x 44 40 x x 40 x x 41 41",
}

var cet = time.FixedZone("CET", 3600)

// recording rebuilds 12:12 to 12:24. The stretches above are as measured. The
// seconds between them weren't exported, only their totals: no router ping
// lost, one of 29 ms at 12:17:58, and 97 internet pings lost from 12:17:49 to
// 12:21:41. They're filled in to match.
func recording(p2 func(i int, lost bool) float32) (ticks []model.Tick, lost int) {
	day := time.Date(2026, 12, 28, 0, 0, 0, 0, cet)
	at := func(s string) int64 {
		c, _ := time.Parse("15:04:05", s)
		return day.Add(time.Duration(c.Hour())*time.Hour + time.Duration(c.Minute())*time.Minute + time.Duration(c.Second())*time.Second).UnixMilli()
	}
	pn := map[int64]float32{}
	for from, l := range realPings {
		for i, v := range strings.Fields(l) {
			ms := float32(-1)
			if v != "x" {
				ms = 0
				for _, c := range v {
					ms = ms*10 + float32(c-'0')
				}
			}
			pn[at(from)+int64(i)*1000] = ms
		}
	}
	a, b := at("12:17:49"), at("12:21:41")
	known := 0
	for t, v := range pn {
		if v == -1 && t >= a && t <= b {
			known++
		}
	}
	var open []int64
	for t := a; t <= b; t += 1000 {
		if _, ok := pn[t]; !ok && t != at("12:17:49") {
			open = append(open, t)
		}
	}
	need := 97 - known
	for i, t := range open { // spread evenly, two at a time, as in the measured stretches
		pn[t] = 52
		if (i/2*2+2)*need/len(open) > (i/2*2)*need/len(open) && i%2 < (i/2*2+2)*need/len(open)-(i/2*2)*need/len(open) {
			pn[t] = -1
		}
	}
	for t := at("12:15:49"); t < a; t += 1000 {
		pn[t] = 47
		if s := t / 1000 % 5; s == 1 || s == 2 {
			pn[t] = -1
		}
	}
	for i, t := 0, at("12:12:00"); t <= at("12:24:00"); i, t = i+1, t+1000 {
		k := model.Tick{T: t, PN: 41, PG: 4.3 + float32(i%7)*.4}
		if v, ok := pn[t]; ok {
			k.PN = v
		}
		if t == at("12:17:58") {
			k.PG = 29
		}
		if t == at("12:19:20") {
			k.PG = 27
		}
		if p2 != nil {
			k.P2 = p2(i, k.PN == -1)
		}
		if k.PN == -1 {
			lost++
		}
		ticks = append(ticks, k)
	}
	return
}

type netRun struct {
	*Detector
	ids  []string
	last map[string]model.Incident
	sent int
}

func watch(two bool) *netRun {
	r := &netRun{Detector: NewDetector(), last: map[string]model.Incident{}}
	r.asksTwo = two
	r.emit = func(in *model.Incident) {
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
	r.closeNet()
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
	ticks, lost := recording(nil)
	a := time.Date(2026, 12, 28, 12, 17, 49, 0, cet).UnixMilli()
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
	t.Logf("%s, %s, %s: %s %v", time.UnixMilli(in.T0).In(cet).Format("15:04:05"), in.Title, in.What, in.Causes[0].Text, in.Causes[0].Ev)
	if in.Title != "Unstable connection" || in.Causes[0].Kind != "isp" || hasCause(in, "lan") || in.Open {
		t.Fatalf("%+v", in)
	}
	if in.Count != lost {
		t.Fatalf("counted %d of %d lost pings", in.Count, lost)
	}
	if s := time.UnixMilli(in.T0).In(cet).Format("15:04:05"); s != "12:15:25" {
		t.Fatalf("starts at %s, and the first lost ping was at 12:15:25", s)
	}
	if in.Conf != "likely" {
		t.Fatalf("%s, though only one address was asked back then", in.Conf)
	}
	// The same trouble with a second address asked along: now it's certain.
	ticks, _ = recording(func(i int, lost bool) float32 {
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

func TestRejudgesThePastWeek(t *testing.T) {
	h, err := NewHub(t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	ticks, lost := recording(nil)
	for i := range ticks {
		if err := h.store.Add(&ticks[i]); err != nil {
			t.Fatal(err)
		}
	}
	at := func(m, s int) int64 { return time.Date(2026, 12, 28, 12, m, s, 0, cet).UnixMilli() }
	old := func(id string, a, b int64, kind string, vote int) *model.Incident {
		return &model.Incident{ID: id, Kind: "net", T0: a, T1: b, Title: "Internet dropped out", Sig: "net||" + kind + "|", Causes: []model.Cause{{Kind: kind}}, Vote: vote}
	}
	other := &model.Incident{ID: "aaaaaaaaaaaa", Kind: "stutter", T0: at(16, 0), T1: at(16, 1), Sig: "x", Causes: []model.Cause{{Kind: "cpu"}}}
	long := old("bbbbbbbbbbbb", at(0, 0)-6*86400_000, at(0, 30)-6*86400_000, "lan", 0) // its seconds are gone
	h.incs = []*model.Incident{long, old("000000000001", at(15, 28), at(17, 30), "lan", 0), other, old("000000000002", at(18, 2), at(18, 24), "isp", 1), old("000000000003", at(18, 49), at(20, 50), "lan", -1), old("000000000004", at(21, 22), at(22, 20), "isp", 0)}
	h.Rejudge(at(30, 0))
	var nets []*model.Incident
	for _, i := range h.incs {
		if i.Kind == "net" {
			nets = append(nets, i)
		}
	}
	if len(nets) != 2 || len(h.incs) != 3 {
		t.Fatalf("%d connection events, %d in all", len(nets), len(h.incs))
	}
	n := nets[1]
	if n.Causes[0].Kind != "isp" || n.Count != lost || n.Vote != 1 || n.V != 2 || hasCause(*n, "lan") {
		t.Fatalf("%+v", n)
	}
	if nets[0].ID != long.ID || nets[0].Sig == "net||lan|" {
		t.Fatalf("an old verdict that can't be checked still counts as the same: %+v", nets[0])
	}
	before := len(h.incs)
	h.Rejudge(at(30, 0))
	if len(h.incs) != before {
		t.Fatal("judged twice")
	}
	h.Close()
}

func TestExportShowsBothLinks(t *testing.T) {
	h, err := NewHub(t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	ticks, _ := recording(nil)
	for i := range ticks {
		h.Push(&ticks[i])
	}
	h.Range(2000, 1000, 10) // a span that ends before it begins must not hurt
	at := func(m, s int) int64 { return time.Date(2026, 12, 28, 12, m, s, 0, cet).UnixMilli() }
	b := h.Brief(ask{From: at(17, 49), To: at(21, 41), Q: "?"})
	for _, w := range []string{"Pings lost: 97 of 233 to the internet, 0 of 233 to the router.", "Only one internet address was asked", "| Internet ping | Router ping |", "lost, up to ", "Unstable connection", "% of pings lost over 6 min 16 s", "beyond your router"} {
		if !strings.Contains(b, w) {
			t.Errorf("no %q", w)
		}
	}
	if strings.Contains(b, "link between this PC and your router") || strings.Contains(b, "within a week") {
		t.Error("still blames the wrong link, or counts one event as several")
	}
	if t.Failed() {
		t.Log(b)
	}
}
