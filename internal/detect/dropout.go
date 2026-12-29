package detect

import (
	"fmt"
	"math"
	"math/bits"
	"slices"

	"lookylook/internal/model"
)

// Trouble with the connection is judged over the whole of it, not by its worst
// second. A line that flaps for six minutes is one event with one cause, and a
// single slow reply says nothing about a cable.

// LinkStat is what a run of pings to one place says.
type LinkStat struct {
	N    int     `json:"n"`
	Lost int     `json:"lost"`
	Mid  float32 `json:"mid"` // typical answer, ms
	Max  float32 `json:"max"`
}

const (
	BadShare = .04 // this many lost, and a link counts as bad
	badMid   = 25  // or this slow to answer, typically
)

// AtFault is the one rule for whether the way to the router is at fault. The
// Network page and the lag verdicts both ask here.
func (s LinkStat) AtFault() bool {
	return s.N > 0 && (s.Lossy() || s.N >= 10 && s.Mid > badMid)
}

func (s LinkStat) Lossy() bool { return s.Lost > 0 && float64(s.Lost) >= BadShare*float64(s.N) }

func (s LinkStat) share() float64 { return float64(s.Lost) / float64(max(s.N, 1)) }

// Tally adds up pings without keeping them, however long the trouble lasts.
type Tally struct {
	LinkStat
	bins [64]uint32 // answers by time, in steps of a fifth
}

func (t *Tally) Add(v float32) {
	t.N++
	if v < 0 {
		t.Lost++
		return
	}
	t.Max = max(t.Max, v)
	t.bins[int(model.Clamp(math.Log(math.Max(float64(v), .1)/.1)/math.Log(1.2), 0, 63))]++
}

func (t *Tally) Stat() LinkStat {
	s := t.LinkStat
	half, sum := uint32(s.N-s.Lost)/2, uint32(0)
	for i, n := range t.bins {
		if sum += n; n > 0 && sum > half {
			s.Mid = min(float32(.1*math.Pow(1.2, float64(i)+.5)), s.Max)
			break
		}
	}
	return s
}

// dropout is one stretch of trouble. Everything in it is a running total,
// because the seconds themselves are forgotten after two minutes.
type dropout struct {
	t0, last    int64 // first and last bad second
	router, net Tally
	second, hop Tally   // only asked around a lost ping
	bad         []int64 // the last few
	badN        int
	opened      bool
	shown       bool                  // it has been told to the page
	quiet       bool                  // pings got no answer, but the connection worked
	heard       int                   // bad seconds in which something did come in
	busy        int                   // bad seconds in which the connection was well filled
	by          map[string][2]float64 // who filled it then, in and out
	front       map[string]int        // bad seconds by the program that was drawing in front, and in the upper half those with the graphics card busy
	told        int64
	worst       float32
	tail        []pinged // since the last bad second: these count only if it goes bad again
}

type pinged struct {
	t              int64
	pg, pn, p2, ph float32
}

const (
	JoinGap   = 60_000 // quiet for this long, and it's over
	OpenAhead = 10_000 // how far back a single lost ping still belongs to it
	last30    = 1<<30 - 1
	muteAfter = 10 // seconds of silence from the first address alone before the second takes over
)

// watchNet follows the connection from second to second. It says whether this
// second was a bad one.
func (d *Detector) watchNet(t *model.Tick) bool {
	if t.PN == -2 && t.PG == -2 {
		return false
	}
	if t.P2 != 0 {
		d.twoLost = d.twoLost<<1 | uint32(model.B2i(t.P2 == -1))
		d.oneLost = d.oneLost<<1 | uint32(model.B2i(t.PN == -1))
	} else {
		d.oneLost, d.twoLost = 0, 0
	}
	// If the first loses far more than whatever is tried beside it, it says little about the line.
	one, two := bits.OnesCount32(d.oneLost&last30), bits.OnesCount32(d.twoLost&last30)
	unfit := t.PN == -1 && one >= 15 && 2*two <= one
	switch {
	case t.PN != -1:
		d.mute = 0
	case t.P2 > 0:
		d.mute++
	case t.P2 == 0:
		d.mute = 0
	}
	p := pinged{t.T, t.PG, t.PN, t.P2, t.PH}
	var bad, sure bool
	if d.mute >= muteAfter || d.muted && t.PN == -1 || unfit {
		// The first address has gone quiet by itself. The second one stands in for it.
		d.muted = true
		p.pn = t.P2
		bad = t.P2 == -1
		sure = true
	} else {
		d.muted = false
		slow := t.PN > 0 && d.pnBase > 0 && float64(t.PN) > math.Max(80, d.pnBase*3)
		shaky := two >= 2 // the second address keeps losing some too
		bad = slow || t.PN == -1 && (t.P2 <= 0 || shaky)
		sure = slow || t.P2 == -1 || shaky || !d.AsksTwo // one silent address is not an outage
		if t.PN == -1 && t.P2 > 0 && !shaky {
			p.pn = t.P2
		}
	}
	o := d.drop
	if o != nil && !o.opened && t.T-o.t0 > OpenAhead { // a ping lost now and then is just that
		var k []int64
		for _, b := range o.bad {
			if t.T-b <= OpenAhead {
				k = append(k, b)
			}
		}
		if o = nil; len(k) > 0 {
			o = d.startAt(k)
		}
		d.drop = o
	}
	if o == nil {
		if !bad {
			return false
		}
		o = &dropout{t0: t.T}
		d.drop = o
	}
	o.take(p, bad, t, d.MaxNet)
	if bad {
		n := len(o.bad)
		run := n >= 2 && o.bad[n-1]-o.bad[n-2] <= 1500 || n >= 3
		if !o.opened && run && sure {
			o.opened = true
			d.tellNet(true)
		}
	} else if o.opened && t.T-o.last >= JoinGap {
		d.CloseNet()
		return false
	}
	if o.opened && t.T-o.told >= 10_000 {
		d.tellNet(true)
	}
	return bad
}

// startAt begins again at a later lost ping, from the seconds still at hand.
func (d *Detector) startAt(bad []int64) *dropout {
	o := &dropout{t0: bad[0]}
	for i := range d.Ring[:max(len(d.Ring)-1, 0)] {
		if t := &d.Ring[i]; t.T >= bad[0] {
			o.take(pinged{t.T, t.PG, t.PN, t.P2, t.PH}, slices.Contains(bad, t.T), t, d.MaxNet)
		}
	}
	return o
}

func (o *dropout) take(p pinged, bad bool, t *model.Tick, most float64) {
	o.tail = append(o.tail, p)
	if !bad {
		return
	}
	for _, q := range o.tail {
		if q.pg != -2 {
			o.router.Add(q.pg)
		}
		if q.pn != -2 {
			o.net.Add(q.pn)
		}
		if q.p2 != 0 {
			o.second.Add(q.p2)
		}
		if q.ph != 0 {
			o.hop.Add(q.ph)
		}
	}
	o.tail = o.tail[:0]
	o.last = p.t
	o.badN++
	if o.bad = append(o.bad, p.t); len(o.bad) > 8 {
		o.bad = o.bad[len(o.bad)-8:]
	}
	if p.pn > 0 {
		o.worst = max(o.worst, p.pn)
	}
	if t.Heard {
		o.heard++
	}
	if t.Game != "" && t.Fg == t.Game {
		if o.front == nil {
			o.front = map[string]int{}
		}
		n := 1
		for i := range t.Apps {
			if a := &t.Apps[i]; a.K == t.Game && a.G >= 30 {
				n += 1 << 16 // it keeps the graphics card busy, as a game does
			}
		}
		o.front[t.Game] += n
	}
	if tot := float64(t.NI + t.NO); tot > busyNet && tot > most*.35 {
		o.busy++
		if o.by == nil {
			o.by = map[string][2]float64{}
		}
		for i := range t.Apps {
			if a := &t.Apps[i]; a.I+a.O > 0 {
				v := o.by[a.K]
				o.by[a.K] = [2]float64{v[0] + float64(a.I), v[1] + float64(a.O)}
			}
		}
	}
}

const busyNet = 1.5e6 // B/s

// filled says who kept the connection full, and how fast on average. One burst
// in a long stretch of trouble explains nothing, so it takes half of it.
func (o *dropout) filled() (app string, in, out float64, ok bool) {
	if o.busy == 0 || 2*o.busy < o.badN {
		return
	}
	for k, v := range o.by {
		if s := v[0] + v[1]; s > in+out || s == in+out && k < app {
			app, in, out = k, v[0], v[1]
		}
	}
	n := float64(o.busy)
	in, out = in/n, out/n
	return app, in, out, in+out > busyNet/2
}

// unanswered says that pings got lost while programs went on receiving. Then
// something drops the pings, and calling it an outage would be wrong.
func (o *dropout) unanswered() bool {
	if o.net.share() < .8 {
		return false
	}
	need := .25
	switch {
	case o.quiet:
		need = .15
	case o.badN < 8:
		need = .6
	}
	o.quiet = float64(o.heard) >= need*float64(o.badN)
	return o.quiet
}

// Close writes down trouble that's still going on, and takes no more readings.
func (d *Detector) Close() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.CloseNet()
	d.over = true
}

func (d *Detector) CloseNet() {
	if d.drop != nil && d.drop.opened {
		d.tellNet(false)
	}
	d.drop = nil
}

// tellNet writes the event as it stands. It keeps its id, so the page updates
// the same line while the trouble goes on.
func (d *Detector) tellNet(open bool) {
	o := d.drop
	o.told = o.last
	if n := len(o.tail); n > 0 {
		o.told = o.tail[n-1].t
	}
	id := model.HashID(fmt.Sprint("net", o.t0))
	if o.unanswered() {
		if o.shown && d.Remove != nil {
			d.Remove(id)
		}
		o.shown = false
		return
	}
	o.shown = true
	in := &model.Incident{ID: id, Kind: "net", T0: o.t0, T1: o.last + 999, Open: open, V: NetRules, Count: o.net.Lost}
	in.Causes = o.verdict(d)
	in.Lost = float32(o.badN) * 1000 // every second with a lost or a slow answer
	in.Worst = max(o.worst, 0)
	if o.net.Lost > 0 {
		in.Worst = 1000
	}
	top := in.Causes[0]
	in.Aside = o.aside(d, top)
	switch {
	case top.Score >= .78:
		in.Conf = "strong"
	case top.Score >= .55:
		in.Conf = "likely"
	default:
		in.Conf = "guess"
	}
	in.Sig = netSig(top)
	span := lasted(in.T1 - in.T0 + 1)
	lost := o.net.share() * 100
	switch {
	case o.net.Lost < 2:
		in.Title, in.Sev = "Internet lagged", 1
		in.What = fmt.Sprintf("Ping up to %s for %s", model.FmtMs(float64(o.worst)), span)
	case o.net.Lost == o.net.N:
		in.Title, in.Sev = "Internet dropped out", 2
		in.What = "Nothing came back for " + span
	case lost >= 95:
		in.Title, in.Sev = "Internet dropped out", 2
		in.What = fmt.Sprintf("%.0f%% of pings lost over %s", math.Min(lost, 99), span)
	default:
		in.Title, in.Sev = "Unstable connection", 1
		if o.net.Lost >= 3 {
			in.Sev = 2
		}
		in.What = fmt.Sprintf("%.0f%% of pings lost over %s", math.Max(lost, 1), span)
	}
	if open {
		in.What += " so far"
	}
	d.Emit(in)
}

// lasted writes a length of time the way people say it.
func lasted(ms int64) string {
	s := (ms + 500) / 1000
	switch {
	case s < 60:
		return fmt.Sprintf("%d s", max(s, 1))
	case s < 3600:
		if s%60 == 0 {
			return fmt.Sprintf("%d min", s/60)
		}
		return fmt.Sprintf("%d min %d s", s/60, s%60)
	}
	return fmt.Sprintf("%d h %d min", s/3600, s%3600/60)
}

// verdict names the link that explains the losses.
func (o *dropout) verdict(d *Detector) []model.Cause {
	r, n, two, hop := o.router.Stat(), o.net.Stat(), o.second.Stat(), o.hop.Stat()
	var cs []model.Cause
	app, down, up, flooded := o.filled()
	if flooded {
		tot, dir, v := down+up, "downloading", down
		if up > down {
			dir, v = "uploading", up
		}
		took := "filled the connection"
		if tot < .7*d.MaxNet {
			took = "took much of the connection"
		}
		cs = append(cs, model.Cause{Kind: "traffic", App: app, Lane: "net", Text: fmt.Sprintf("%s was %s at %s/s and %s", d.nm(app), dir, model.FmtBytes(v), took),
			Score: .6 + .3*model.Clamp(tot/math.Max(d.MaxNet, 1), 0, 1), Fix: model.FirstOf(d.FixFor(app), TrafficFix),
			Ev: []string{fmt.Sprintf("%.0f%% of the most this connection has carried", model.Clamp(tot/math.Max(d.MaxNet, 1)*100, 0, 100))}})
	}
	reply := ""
	if r.N > r.Lost {
		reply = fmt.Sprintf(", typically answering in %s", model.FmtMs(float64(r.Mid)))
	}
	router := fmt.Sprintf("Your router missed %d of %s%s", r.Lost, model.Plural(r.N, "ping", "pings"), reply)
	if r.AtFault() {
		// What gets lost on the way to the router is lost to the internet too. If
		// that explains less than half of the losses, the rest happened further on.
		s := .88
		if n.Lost > 0 && r.Mid <= badMid && r.share() < n.share()/2 {
			s = .5
		}
		cs = append(cs, model.Cause{Kind: "lan", Lane: "ping", Text: "The link between this PC and your router", Score: s, Ev: []string{router},
			Fix: LanFix})
	}
	blamed := len(cs) > 0 && cs[len(cs)-1].Kind == "lan" && cs[len(cs)-1].Score > .6
	if r.N > 0 && !blamed && (!flooded || n.Lost >= 3) {
		c := model.Cause{Kind: "isp", Lane: "ping", Text: "The trouble was beyond your router, at your provider or further", Score: .62, Ev: []string{router},
			Fix: "Nothing on this PC to fix. Restart the modem once. If it keeps happening, send your provider these times and the share of pings lost."}
		if n.Lost > 0 {
			c.Ev = append(c.Ev, fmt.Sprintf("%d of %s past it got lost", n.Lost, model.Plural(n.N, "ping", "pings")))
			switch {
			case two.N == 0:
				c.Ev = append(c.Ev, "Only one address was asked, so that address itself could have been the silent one")
			case two.Lost >= 2 && two.share() >= math.Max(BadShare, n.share()/3):
				c.Score = .9
				c.Ev = append(c.Ev, fmt.Sprintf("A second address was silent too, %d of %d times", two.Lost, two.N))
			default:
				c.Ev = append(c.Ev, fmt.Sprintf("A second address missed %d of %d", two.Lost, two.N))
			}
			if hop.N >= 2 {
				if hop.share() >= .5 {
					c.Text = "The trouble was beyond your router, on the line to your provider"
					c.Ev = append(c.Ev, fmt.Sprintf("Your provider's first box was silent too, %d of %d times", hop.Lost, hop.N))
					c.Fix = "Check the cable between the modem and the wall, and restart the modem. If it keeps happening, tell your provider the line itself drops, with these times."
				} else {
					c.Text = "The trouble was beyond your router, past your provider's first box"
					c.Ev = append(c.Ev, fmt.Sprintf("Your provider's first box kept answering, %d of %d times", hop.N-hop.Lost, hop.N))
					c.Fix = "Your line held, so the fault is inside your provider's network or further. Send them these times."
				}
			}
		}
		if flooded {
			c.Score = math.Min(c.Score, .55)
		}
		cs = append(cs, c)
	}
	if len(cs) == 0 {
		cs = append(cs, model.Cause{Kind: "none", Lane: "ping", Text: "The connection slowed down and nothing here explains it", Score: .3})
	}
	slices.SortStableFunc(cs, func(a, b model.Cause) int {
		switch {
		case a.Score > b.Score:
			return -1
		case a.Score < b.Score:
			return 1
		}
		return 0
	})
	return cs
}

// ---- judging what's already on record ----

// NetRules is the generation of rules for connection trouble. 3 no longer takes
// unanswered pings for an outage, or one burst for a full connection. 4 asks
// whether anyone could feel it.
const NetRules = Rules

func netSig(c model.Cause) string { return "net||" + c.Kind + "|" + c.App }

// Review goes over a recorded connection event with the seconds it was made
// from. It returns nil if there are none. d only has to know the programs. The event keeps its id and its place
// on record: only what it says about itself changes.
func (d *Detector) Review(in *model.Incident, most float64, each func(func(*model.Tick))) *model.Incident {
	o, n := &dropout{}, 0
	each(func(t *model.Tick) {
		if n++; t.PN == -2 && t.PG == -2 {
			return
		}
		t.Heard = t.PN == -1 && t.Outside()
		v := t.PN
		if v == -1 && t.P2 > 0 {
			v = t.P2
		}
		o.take(pinged{t.T, t.PG, v, t.P2, t.PH}, v == -1 || v > 80, t, most)
	})
	if n == 0 {
		return nil
	}
	c := *in
	c.V = NetRules
	if o.unanswered() {
		c.Title, c.Sev, c.Lost, c.Conf = "Pings went unanswered", 0, 0, "likely"
		c.What = fmt.Sprintf("Programs stayed online for the %s it lasted", lasted(in.T1-in.T0+1))
		c.Causes = []model.Cause{{Kind: Unanswered, Lane: "ping", Score: .3, Text: "Something dropped LookyLook's pings, and your internet kept working",
			Ev:  []string{fmt.Sprintf("%d of %s got lost", o.net.Lost, model.Plural(o.net.N, "ping", "pings")), fmt.Sprintf("Programs still received data in %d of %s with a lost ping", o.heard, model.Plural(o.badN, "second", "seconds")), "An earlier version called this an outage"},
			Fix: "Nothing to fix. It no longer counts as lag."}}
		c.Sig = netSig(c.Causes[0])
		return &c
	}
	if _, _, _, ok := o.filled(); !ok && len(c.Causes) > 1 { // blamed on a burst that didn't last
		c.Causes = slices.DeleteFunc(slices.Clone(c.Causes), func(x model.Cause) bool { return x.Kind == "traffic" })
		if len(c.Causes) == 0 {
			c.Causes = in.Causes
		} else if top := c.Causes[0]; top.Kind != in.Causes[0].Kind {
			c.Sig, c.Conf = netSig(top), "guess"
			if top.Score >= .55 {
				c.Conf = "likely"
			}
		}
	}
	if len(c.Causes) > 0 {
		c.Causes = slices.Clone(c.Causes)
		for i := range c.Causes {
			switch x := &c.Causes[i]; x.Kind {
			case "lan":
				x.Fix = LanFix
			case "traffic":
				x.Fix = model.FirstOf(d.FixFor(x.App), TrafficFix)
			}
		}
		c.Aside = o.aside(d, c.Causes[0])
	}
	return &c
}

// Unanswered is the cause of an event that turned out to be no trouble at all.
const Unanswered = "unanswered"
