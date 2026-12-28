package main

import (
	"fmt"
	"math"
	"math/bits"
	"os"
	"path/filepath"
	"slices"
	"time"
)

// Trouble with the connection is judged over the whole of it, not by its worst
// second. A line that flaps for six minutes is one event with one cause, and a
// single slow reply says nothing about a cable.

// linkStat is what a run of pings to one place says.
type linkStat struct {
	N    int     `json:"n"`
	Lost int     `json:"lost"`
	Mid  float32 `json:"mid"` // typical answer, ms
	Max  float32 `json:"max"`
}

const (
	badShare = .04 // this many lost, and a link counts as bad
	badMid   = 25  // or this slow to answer, typically
)

// bad is the one rule for whether the way to the router is at fault. The
// Network page and the lag verdicts both ask here.
func (s linkStat) bad() bool {
	return s.N > 0 && (s.lossy() || s.N >= 10 && s.Mid > badMid)
}

func (s linkStat) lossy() bool { return s.Lost > 0 && float64(s.Lost) >= badShare*float64(s.N) }

func (s linkStat) share() float64 { return float64(s.Lost) / float64(max(s.N, 1)) }

// tally adds up pings without keeping them, however long the trouble lasts.
type tally struct {
	linkStat
	bins [64]uint32 // answers by time, in steps of a fifth
}

func (t *tally) add(v float32) {
	t.N++
	if v < 0 {
		t.Lost++
		return
	}
	t.Max = max(t.Max, v)
	t.bins[int(clamp(math.Log(math.Max(float64(v), .1)/.1)/math.Log(1.2), 0, 63))]++
}

func (t *tally) stat() linkStat {
	s := t.linkStat
	half, sum := uint32(s.N-s.Lost)/2, uint32(0)
	for i, n := range t.bins {
		if sum += n; n > 0 && sum > half {
			s.Mid = min(float32(.1*math.Pow(1.2, float64(i)+.5)), s.Max)
			break
		}
	}
	return s
}

// inet is the ping to the internet once both addresses have had their say:
// if the second one answers, the internet is there and the first is just quiet.
func (t *Tick) inet() float32 {
	if t.PN == -1 && t.P2 > 0 {
		return t.P2
	}
	return t.PN
}

// dropout is one stretch of trouble. Everything in it is a running total,
// because the seconds themselves are forgotten after two minutes.
type dropout struct {
	t0, last    int64 // first and last bad second
	router, net tally
	second, hop tally   // only asked around a lost ping
	bad         []int64 // the last few
	badN        int
	opened      bool
	app         string // who moved the most data in one second
	in, out     float32
	told        int64
	worst       float32
	tail        []pinged // since the last bad second: these count only if it goes bad again
}

type pinged struct {
	t              int64
	pg, pn, p2, ph float32
}

const (
	joinGap   = 60_000 // quiet for this long, and it's over
	openAhead = 10_000 // how far back a single lost ping still belongs to it
	muteAfter = 10     // seconds of silence from the first address alone before the second takes over
)

// watchNet follows the connection from second to second. It says whether this
// second was a bad one.
func (d *Detector) watchNet(t *Tick) bool {
	if t.PN == -2 && t.PG == -2 {
		return false
	}
	if t.P2 != 0 {
		d.twoLost = d.twoLost<<1 | uint32(b2i(t.P2 == -1))
	} else {
		d.twoLost = 0
	}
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
	if d.mute >= muteAfter || d.muted && t.PN == -1 {
		// The first address has gone quiet by itself. The second one stands in for it.
		d.muted = true
		p.pn = t.P2
		bad = t.P2 == -1
		sure = true
	} else {
		d.muted = false
		slow := t.PN > 0 && d.pnBase > 0 && float64(t.PN) > math.Max(80, d.pnBase*3)
		shaky := bits.OnesCount32(d.twoLost&(1<<30-1)) >= 2 // the second address keeps losing some too
		bad = slow || t.PN == -1 && (t.P2 <= 0 || shaky)
		sure = slow || t.P2 == -1 || shaky || !d.asksTwo // one silent address is not an outage
		if t.PN == -1 && t.P2 > 0 && !shaky {
			p.pn = t.P2
		}
	}
	o := d.drop
	if o != nil && !o.opened && t.T-o.t0 > openAhead { // a ping lost now and then is just that
		var k []int64
		for _, b := range o.bad {
			if t.T-b <= openAhead {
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
	o.take(p, bad, t)
	if bad {
		n := len(o.bad)
		run := n >= 2 && o.bad[n-1]-o.bad[n-2] <= 1500 || n >= 3
		if !o.opened && run && sure {
			o.opened = true
			d.tellNet(true)
		}
	} else if o.opened && t.T-o.last >= joinGap {
		d.closeNet()
		return false
	}
	if o.opened && t.T-o.told >= 10_000 {
		d.tellNet(true)
	}
	return bad
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// startAt begins again at a later lost ping, from the seconds still at hand.
func (d *Detector) startAt(bad []int64) *dropout {
	o := &dropout{t0: bad[0]}
	for i := range d.ring[:max(len(d.ring)-1, 0)] {
		if t := &d.ring[i]; t.T >= bad[0] {
			o.take(pinged{t.T, t.PG, t.PN, t.P2, t.PH}, slices.Contains(bad, t.T), t)
		}
	}
	return o
}

func (o *dropout) take(p pinged, bad bool, t *Tick) {
	o.tail = append(o.tail, p)
	if !bad {
		return
	}
	for _, q := range o.tail {
		if q.pg != -2 {
			o.router.add(q.pg)
		}
		if q.pn != -2 {
			o.net.add(q.pn)
		}
		if q.p2 != 0 {
			o.second.add(q.p2)
		}
		if q.ph != 0 {
			o.hop.add(q.ph)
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
	for i := range t.Apps {
		if a := &t.Apps[i]; a.I+a.O > o.in+o.out {
			o.app, o.in, o.out = a.K, a.I, a.O
		}
	}
}

// Close writes down trouble that's still going on, and takes no more readings.
func (d *Detector) Close() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.closeNet()
	d.over = true
}

func (d *Detector) closeNet() {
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
	in := &Incident{ID: hashID(fmt.Sprint("net", o.t0)), Kind: "net", T0: o.t0, T1: o.last + 999, Open: open, V: 2, Count: o.net.Lost}
	in.Causes = o.verdict(d)
	in.Lost = float32(o.badN) * 1000 // every second with a lost or a slow answer
	in.Worst = max(o.worst, 0)
	if o.net.Lost > 0 {
		in.Worst = 1000
	}
	top := in.Causes[0]
	switch {
	case top.Score >= .78:
		in.Conf = "strong"
	case top.Score >= .55:
		in.Conf = "likely"
	default:
		in.Conf = "guess"
	}
	in.Sig = "net||" + top.Kind + "|" + top.App
	span := lasted(in.T1 - in.T0 + 1)
	lost := o.net.share() * 100
	switch {
	case o.net.Lost < 2:
		in.Title, in.Sev = "Internet lagged", 1
		in.What = fmt.Sprintf("Ping up to %s for %s", fmtMs(float64(o.worst)), span)
	case lost >= 90:
		in.Title, in.Sev = "Internet dropped out", 2
		in.What = "Nothing came back for " + span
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
	d.emit(in)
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
func (o *dropout) verdict(d *Detector) []Cause {
	r, n, two, hop := o.router.stat(), o.net.stat(), o.second.stat(), o.hop.stat()
	var cs []Cause
	flooded := false
	if tot := float64(o.in + o.out); tot > 1.5e6 && tot > d.maxNet*.35 {
		flooded = true
		dir, v := "downloading", o.in
		if o.out > o.in {
			dir, v = "uploading", o.out
		}
		cs = append(cs, Cause{Kind: "traffic", App: o.app, Lane: "net", Text: fmt.Sprintf("%s was %s at %s/s and filled the connection", d.nm(o.app), dir, fmtBytes(float64(v))),
			Score: .6 + .3*clamp(tot/math.Max(d.maxNet, 1), 0, 1), Fix: firstOf(d.fixFor(o.app), "Limit its speed, or turn on smart queue (SQM/QoS) in your router."),
			Ev: []string{fmt.Sprintf("%.0f%% of the most this connection has carried", clamp(tot/math.Max(d.maxNet, 1)*100, 0, 100))}})
	}
	reply := ""
	if r.N > r.Lost {
		reply = fmt.Sprintf(", typically answering in %s", fmtMs(float64(r.Mid)))
	}
	router := fmt.Sprintf("Your router missed %d of %s%s", r.Lost, plural(r.N, "ping", "pings"), reply)
	if r.bad() {
		// What gets lost on the way to the router is lost to the internet too. If
		// that explains less than half of the losses, the rest happened further on.
		s := .88
		if n.Lost > 0 && r.Mid <= badMid && r.share() < n.share()/2 {
			s = .5
		}
		cs = append(cs, Cause{Kind: "lan", Lane: "ping", Text: "The link between this PC and your router", Score: s, Ev: []string{router},
			Fix: "Use a cable if you're on Wi-Fi. On a cable, try another port or lead, then restart the router."})
	}
	blamed := len(cs) > 0 && cs[len(cs)-1].Kind == "lan" && cs[len(cs)-1].Score > .6
	if r.N > 0 && !blamed && (!flooded || n.Lost >= 3) {
		c := Cause{Kind: "isp", Lane: "ping", Text: "The trouble was beyond your router, at your provider or further", Score: .62, Ev: []string{router},
			Fix: "Nothing on this PC to fix. Restart the modem once. If it keeps happening, send your provider these times and the share of pings lost."}
		if n.Lost > 0 {
			c.Ev = append(c.Ev, fmt.Sprintf("%d of %s past it got lost", n.Lost, plural(n.N, "ping", "pings")))
			switch {
			case two.N == 0:
				c.Ev = append(c.Ev, "Only one address was asked, so that address itself could have been the silent one")
			case two.Lost >= 2 && two.share() >= math.Max(badShare, n.share()/3):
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
		cs = append(cs, Cause{Kind: "none", Lane: "ping", Text: "The connection slowed down and nothing here explains it", Score: .3})
	}
	slices.SortStableFunc(cs, func(a, b Cause) int {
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

// Rejudge goes over the connection trouble of the past week with the rules of
// today, so that "same cause 8 times" counts like with like.
func (h *Hub) Rejudge(now int64) {
	type span struct{ a, b int64 }
	var spans []span
	h.mu.RLock()
	for _, i := range h.incs {
		if i.Kind != "net" || i.V >= 2 {
			continue
		}
		if n := len(spans); n > 0 && i.T0-spans[n-1].b < 3*joinGap {
			spans[n-1].b = max(spans[n-1].b, i.T1)
		} else {
			spans = append(spans, span{i.T0, i.T1})
		}
	}
	h.mu.RUnlock()
	if len(spans) == 0 {
		return
	}
	top := 0.0
	for _, t := range h.store.Roll(now-7*86400_000, now) {
		top = math.Max(top, float64(t.NI+t.NO))
	}
	for _, s := range spans {
		var found []*Incident
		d := NewDetector()
		d.name, d.info, d.maxNet = h.AppName, h.App, top
		d.emit = func(in *Incident) {
			if in.Open || in.Kind != "net" {
				return
			}
			c := *in
			found = append(found, &c)
		}
		secs := 0
		h.store.each(s.a-5*60_000, s.b+joinGap+10_000, func(t *Tick) {
			if t.T >= s.a-openAhead {
				secs++
			}
			d.Push(t)
		})
		d.closeNet()
		h.replaceNet(s.a, s.b, found, secs > 0)
		time.Sleep(20 * time.Millisecond) // stay out of the way
	}
	h.Flush()
}

// replaceNet swaps the old verdicts in a stretch for the new ones. Where the
// seconds are gone, the old event stays but no longer counts as "the same".
func (h *Hub) replaceNet(a, b int64, found []*Incident, have bool) {
	found = slices.DeleteFunc(found, func(i *Incident) bool { return i.T1 < a-joinGap || i.T0 > b+joinGap })
	h.mu.Lock()
	votes := map[string]int{}
	var gone []string
	keep := h.incs[:0:0]
	for _, i := range h.incs {
		if i.Kind != "net" || i.V >= 2 || i.T0 < a || i.T0 > b {
			keep = append(keep, i)
			continue
		}
		if !have {
			c := *i
			c.V, c.Sig = 2, c.Sig+"|before"
			keep = append(keep, &c)
			continue
		}
		if i.Vote != 0 && len(i.Causes) > 0 {
			votes[i.Causes[0].Kind] = i.Vote
		}
		gone = append(gone, i.ID)
	}
	for _, f := range found {
		if have && !slices.ContainsFunc(keep, func(k *Incident) bool { return k.ID == f.ID }) {
			f.Vote = votes[f.Causes[0].Kind] // a yes or no to a verdict that still stands
			keep = append(keep, f)
		}
	}
	slices.SortStableFunc(keep, func(x, y *Incident) int { return int(clamp(float64(x.T0-y.T0), -1, 1)) })
	h.incs, h.incDirty = keep, true
	h.mu.Unlock()
	for _, id := range gone {
		os.Remove(filepath.Join(h.store.dir, "inc", id+".json"))
		h.cast("drop", id)
	}
	if have {
		for _, f := range found {
			h.cast("incident", f)
		}
	}
}
