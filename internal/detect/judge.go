package detect

import (
	"fmt"
	"slices"
	"strings"

	"lookylook/internal/model"
)

// A PC that works hard is a PC being used. A moment counts as lag only if
// someone could feel it, and a program is at fault only if it held up something
// else. What fails that is kept with the reason in Aside, and raised nowhere.

// Rules is the generation of rules for every kind of moment. 4 is the first
// that asks whether anyone could feel it.
const Rules = 4

const (
	LanFix     = "Put this PC on the router's 5 or 6 GHz band and give that band a fixed channel. Tuning, Network has the settings."
	TrafficFix = "Pause it while you play, or set a limit in its own settings if it has one."
	HeatFix    = "Raise the fan curve, or lower the power limit a step in the maker's app."
	fullAt     = 90 // % of the processor in its busiest quarter-second; below this, nobody had to wait for it
	steadyFor  = 10 // seconds of even drawing before a gap in an unknown program's frames means anything
)

func (d *Detector) isGame(id string) bool {
	a := d.appInfo(id)
	return a != nil && a.Tag == "game"
}

// drawsOnDemand is true for programs that are known to be something else than a
// game. Browsers and editors stop drawing when nothing changes, which looks
// just like a long frame.
func (d *Detector) drawsOnDemand(id string) bool {
	a := d.appInfo(id)
	return a != nil && a.Tag != "" && a.Tag != "other" && a.Tag != "game"
}

// steady says whether a program drew without a pause in the seconds before t0.
func (d *Detector) steady(id string, t0 int64) bool {
	n := 0
	for i := range d.Ring {
		t := &d.Ring[i]
		if t.T >= t0-t0%1000 || t.T < t0-(steadyFor+2)*1000 {
			continue
		}
		if t.Game != id || t.Fg != id || t.FPS < 20 || len(t.Hit) > 0 {
			return false
		}
		n++
	}
	return n >= steadyFor
}

// aside gives the reason why a moment is no lag, or nothing if it is.
func (d *Detector) aside(in *model.Incident) string {
	if len(in.Causes) == 0 {
		return ""
	}
	top := in.Causes[0]
	if top.Score >= .9 && (top.Kind == "gpudrv" || top.Kind == "drive" || top.Kind == "hw") {
		return "" // Windows itself logged a fault
	}
	switch in.Kind {
	case "cpu":
		return "The processor was busy, and nothing stuttered or froze"
	case "disk":
		return "The disk was busy, and nothing stuttered or froze"
	case "vram":
		return "Graphics memory was full, and nothing stuttered"
	case "stutter":
		switch {
		case d.isGame(in.App):
			if top.Kind == "loading" && top.App == in.App {
				return d.nm(in.App) + " was loading, and nothing got in its way"
			}
		case d.drawsOnDemand(in.App) || in.Worst >= 3000 || !d.steady(in.App, in.T0):
			return d.nm(in.App) + " draws only when something changes, so a pause isn't lag"
		}
	}
	return ""
}

// aside does the same for the connection.
func (o *dropout) aside(d *Detector, top model.Cause) string {
	played := 0
	for id, n := range o.front {
		if d.isGame(id) {
			played += n & 0xffff
		} else if !d.drawsOnDemand(id) { // a game nobody told us about
			played += n >> 16
		}
	}
	if played >= 2 && 4*played >= o.badN {
		return ""
	}
	switch {
	case top.Kind == "traffic" && o.net.share() < .5:
		return d.nm(top.App) + " was using the connection, and no game was in front to feel it"
	case o.net.Lost < 2:
		return "Ping went up, and no game was in front to feel it"
	}
	return ""
}

// kernel is Windows' own process. It writes on behalf of everyone else, so its
// name says nothing about who was behind it.
func (d *Detector) kernel(id string) bool {
	a := d.appInfo(id)
	return a != nil && a.Kind == "windows" && strings.EqualFold(a.Exe, "System")
}

// Again judges a recorded moment from its seconds, with the rules of today. It
// returns nil if they are gone. The moment keeps its id and its place.
func (d *Detector) Again(in *model.Incident, each func(from, to int64, fn func(*model.Tick))) *model.Incident {
	c := *in
	c.V = Rules
	var during []model.Tick
	each(in.T0-110_000, in.T1+1000, func(t *model.Tick) {
		k := t.Full()
		d.Ring = append(d.Ring, k)
		if k.T < in.T0-1000 {
			d.Learn(&k, false)
		} else if len(during) < 900 {
			during = append(during, k)
		}
	})
	if len(during) == 0 {
		return nil
	}
	c.Causes = d.Causes(&c, during)
	d.describe(&c, during)
	c.What = in.What // it was put together from every hitch, some of them joined later
	c.Aside = d.aside(&c)
	return &c
}

// Settle is for a moment whose seconds are gone. Only what the moment says
// about itself can be used, so whatever isn't certain stays as it was.
func (d *Detector) Settle(in *model.Incident) *model.Incident {
	c := *in
	c.V = Rules
	c.Causes = slices.Clone(in.Causes)
	for i := range c.Causes {
		if c.Causes[i].Kind == "heat" {
			c.Causes[i].Fix = HeatFix
		}
	}
	if in.Kind != "stutter" || d.isGame(in.App) || d.drawsOnDemand(in.App) || in.Worst >= 3000 {
		c.Aside = d.aside(&c)
	}
	return &c
}

// slowDrive is what's left to say when only Windows itself was using the disk.
func slowDrive(m *model.Tick, score float64) model.Cause {
	name := "The drive"
	if m.DNam != "" {
		name = "Drive " + m.DNam
	}
	return model.Cause{Kind: "slowdrive", Lane: "disk", Text: name + " was slow to answer Windows", Score: score,
		Ev:  []string{fmt.Sprintf("One disk request took %s, normally a few ms at most", model.FmtMs(float64(m.DLat))), "No program was using the disk much, only Windows itself"},
		Fix: "Update the drive's firmware in its maker's app, and look at its health there."}
}
