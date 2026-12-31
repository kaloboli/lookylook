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
// that asks whether anyone could feel it. 5 expects a game to hitch when you
// switch windows, sets aside hitches with nothing to act on, and believes that
// a graphics card is too hot only if it is hot.
const Rules = 5

const (
	LanFix     = "On Wi-Fi, use the router's 5 or 6 GHz band on a fixed channel. Tuning says which settings fit your network."
	TrafficFix = "Pause it while you play, or set a limit in its own settings if it has one."
	HeatFix    = "Raise the fan curve, or lower the power limit a step in the maker's app."
	fullAt     = 90     // % of the processor in its busiest quarter-second; below this, nobody had to wait for it
	steadyFor  = 10     // seconds of even drawing before a gap in an unknown program's frames means anything
	gameLoad   = 30     // % of the graphics card that an unknown program uses if it is a game
	bigJump    = 15     // % of the processor a program has to take on top of its usual share to be blamed
	hotCard    = 80     // °C; the cards' own limits lie above this
	hotFor     = 3      // seconds in a row
	afterTab   = 10_000 // ms in which a game catches up after a switch of windows
	beforeTab  = 2_000  // and the switch itself can show up this much later than the hitch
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
	n, load := 0, float32(0)
	for i := range d.Ring {
		t := &d.Ring[i]
		if t.T >= t0-t0%1000 || t.T < t0-(steadyFor+2)*1000 {
			continue
		}
		if t.Game != id || t.Fg != id || t.FPS < 20 || len(t.Hit) > 0 {
			return false
		}
		n++
		for k := range t.Apps {
			if t.Apps[k].K == id {
				load += t.Apps[k].G
			}
		}
	}
	return n >= steadyFor && load >= gameLoad*float32(n)
}

// switched says whether all of a moment lies around the seconds in which its
// program came to the front or left it.
func (d *Detector) switched(in *model.Incident) bool {
	if len(d.Ring) == 0 || d.Ring[0].T > in.T0 {
		return false
	}
	var at []int64
	for i := 1; i < len(d.Ring); i++ {
		if a, b := d.Ring[i-1].Fg, d.Ring[i].Fg; a != b && (a == in.App || b == in.App) {
			at = append(at, d.Ring[i].T)
		}
	}
	near := func(t int64) bool {
		return slices.ContainsFunc(at, func(s int64) bool { return t >= s-beforeTab && t <= s+afterTab })
	}
	if in.Kind != "stutter" {
		return near(in.T0) || near(in.T0+5000) // a hang starts five seconds before Windows says so
	}
	n := 0
	for i := range d.Ring {
		if t := &d.Ring[i]; t.T > in.T0-1000 && t.T <= in.T1 && len(t.Hit) > 0 {
			if n++; !near(t.T) {
				return false
			}
		}
	}
	return n > 0
}

// byItself is the reason for hitches that nothing on the PC explains. There is
// nothing to do about one, so they count only when they are hard to miss.
func (d *Detector) byItself(in *model.Incident) string {
	if in.Worst >= 1000 || in.Lost >= 2000 && float64(in.Lost) >= .05*float64(in.T1-in.T0) {
		return ""
	}
	return d.nm(in.App) + " hitched by itself, and nothing on this PC got in its way"
}

func unexplained(in *model.Incident) bool {
	return in.Kind == "stutter" && len(in.Causes) > 0 && (in.Causes[0].Kind == "none" || in.Causes[0].Kind == "corebound")
}

// tooHot says whether the graphics card slowed down for heat in a moment, and
// how hot it was. NVIDIA's flag for it can show up for a second on a card that
// is nowhere near its limit, so the temperature has to agree, for some seconds
// in a row, and the clock has to have dropped.
func (d *Detector) tooHot(in *model.Incident) (float32, bool) {
	var top, low float32
	var usual []float32
	run, most := 0, 0
	for i := range d.Ring {
		t := &d.Ring[i]
		if t.T < in.T0-1000-hotFor*1000 && t.GPU >= 50 && t.GpuMz > 0 && t.GpuTh != "heat" {
			usual = append(usual, t.GpuMz)
		}
		if t.T < in.T0-1000-hotFor*1000 || t.T > in.T1+1000 {
			continue
		}
		if !burning(t) {
			run = 0
			continue
		}
		run++
		most, top = max(most, run), max(top, t.GpuT)
		if t.GpuMz > 0 && (low == 0 || t.GpuMz < low) {
			low = t.GpuMz
		}
	}
	if most < hotFor {
		return 0, false
	}
	if len(usual) >= 10 && low > 0 {
		slices.Sort(usual)
		if low > .95*usual[len(usual)/2] {
			return 0, false
		}
	}
	return top, true
}

func burning(t *model.Tick) bool { return t.GpuTh == "heat" && t.GpuT >= hotCard }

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
	case "heat":
		if top.Kind != "heat" {
			return "The graphics card stayed well below its limit, so heat didn't slow it down"
		}
	case "hang":
		if d.isGame(in.App) && in.T1-in.T0 <= 15_000 && d.switched(in) {
			return "You were switching windows, and " + d.nm(in.App) + " needed a moment"
		}
	case "stutter":
		switch {
		case d.isGame(in.App):
			if top.Kind == "loading" && top.App == in.App {
				return d.nm(in.App) + " was loading, and nothing got in its way"
			}
			if in.Worst < 3000 && d.switched(in) {
				return "You were switching windows, and a game hitches then"
			}
			if unexplained(in) {
				return d.byItself(in)
			}
		case d.drawsOnDemand(in.App) || in.Worst >= 3000 || !d.steady(in.App, in.T0):
			return d.nm(in.App) + " draws only when something changes, so a pause isn't lag"
		case unexplained(in):
			return d.byItself(in)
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
	if in.Vote == 0 {
		c.Causes = slices.DeleteFunc(c.Causes, func(k model.Cause) bool { return coolCard(k) })
		if len(c.Causes) < len(in.Causes) {
			d.describe(&c, []model.Tick{{}})
			if c.What = in.What; c.Causes[0].Kind == "none" {
				c.Causes[0].Ev = nil // its readings are gone
			}
		}
	}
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

// coolCard finds a verdict of heat that its own temperature speaks against.
func coolCard(c model.Cause) bool {
	var t float64
	if c.Kind != "heat" || len(c.Ev) == 0 {
		return false
	}
	n, _ := fmt.Sscanf(c.Ev[0], "%f", &t)
	return n == 1 && t > 0 && t < hotCard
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
