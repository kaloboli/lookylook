package app

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"lookylook/internal/model"
)

// Do carries out what the page asks. All of it changes LookyLook's own notes;
// nothing here changes a device or the router.
func (n *HomeNet) Do(what, id, text string, v int) error {
	if n.io == nil {
		return errors.New("This works in the Windows app")
	}
	if what == "on" {
		n.readLink(n.now())
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.link == nil {
		return errors.New(model.FirstNonEmpty(n.why, "This PC isn't connected to a router right now."))
	}
	switch what {
	case "on":
		if len(spread(n.link)) == 0 {
			return errors.New("This connection has room for this PC only, so there is nothing to find on it.")
		}
		if n.home == nil {
			now := n.now()
			n.home = &NetHome{RMACs: []string{n.link.RMAC}, Devs: map[string]*NetDev{}}
			d := &NetDev{ID: model.HashID("dev|" + n.link.RMAC), MAC: n.link.RMAC, IP: n.link.Router.String(), First: now, Seen: now, Since: now, Up: true, Known: true}
			n.home.Devs[d.ID] = d
			n.homes = append(n.homes, n.home)
		}
		n.home.On, n.home.Last, n.gateAt = true, 0, 0
		n.page = n.now()
		n.save()
		return nil
	}
	if n.home == nil {
		return errors.New("Look for devices first")
	}
	switch what {
	case "off":
		n.home.On, n.gate = false, nil
		n.save()
		return nil
	case "wipe":
		n.homes = slices.DeleteFunc(n.homes, func(h *NetHome) bool { return h == n.home })
		n.home, n.gate, n.live = nil, nil, map[string]*devLive{}
		n.save()
		return nil
	case "look":
		n.home.Last, n.gateAt = 0, 0
		for _, d := range n.home.Devs {
			n.liveOf(d.ID).next = 0
			if len(d.Clue.Names) == 0 {
				d.Clue.T = 0
			}
		}
		return nil
	case "known":
		if id == "" {
			for _, d := range n.home.Devs {
				n.known(d, true)
			}
			n.save()
			return nil
		}
	}
	d := n.home.Devs[id]
	if d == nil {
		return errors.New("That device isn't on the list any more")
	}
	switch what {
	case "known":
		n.known(d, v != 0)
	case "name":
		d.Name = tidyName(text, 40)
		n.known(d, true)
	case "kind":
		if text != "" && text != "?" && kindWord[text] == "" {
			return errors.New("Pick one from the list")
		}
		was := d.personal()
		d.Kind = text
		if d.personal() && !was {
			d.Slots, d.Log, d.Tell = nil, nil, 0 // it moves with a person, so its past isn't kept
		}
		n.known(d, true)
	case "tell":
		if d.personal() {
			return errors.New("LookyLook doesn't report when people come and go")
		}
		d.Tell = max(-1, min(v, 1))
	case "forget":
		if d.MAC == n.link.RMAC {
			return errors.New("The router stays on the list for as long as you're connected to it")
		}
		delete(n.home.Devs, id)
		delete(n.live, id)
	default:
		return errors.New("Nothing to do")
	}
	n.save()
	n.tell()
	return nil
}

// FlagKnown keeps a device in step with its warning on the Flags page.
func (n *HomeNet) FlagKnown(id string, on bool) {
	n.mu.Lock()
	defer n.mu.Unlock()
	for _, h := range n.homes {
		for _, d := range h.Devs {
			if d.Flag == id && id != "" {
				d.Known = on
				n.save()
				n.tell()
				return
			}
		}
	}
}

func (n *HomeNet) known(d *NetDev, on bool) {
	d.Known = on
	if d.Flag != "" {
		if f := n.h.Flags().SetKnown(d.Flag, on); f != nil {
			go n.h.Cast("flag", f)
		}
	}
}

func speedText(v int64) string {
	switch {
	case v <= 0:
		return ""
	case v >= 1e9:
		return strings.TrimSuffix(fmt.Sprintf("%.1f", float64(v)/1e9), ".0") + " Gbit/s"
	}
	return fmt.Sprintf("%.0f Mbit/s", float64(v)/1e6)
}

// label describes a device to someone outside without its name, which may well
// be a person's.
func (d *NetDev) label(l *NetLink) string {
	k := cap1(model.FirstNonEmpty(kindWord[d.kind(l)], "unidentified device"))
	if d.personal() {
		return k
	}
	if m := model.FirstNonEmpty(chipMaker(d.MAC), d.Clue.Maker); m != "" {
		k += " by " + m
	}
	return k
}

// Report says how the looking itself is going, for when something seems off.
func (n *HomeNet) Report() string {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.link == nil {
		return "no network: " + n.why
	}
	l := n.link
	s := fmt.Sprintf("Wi-Fi %v, %s, /%d", l.Wifi, speedText(l.Speed), l.Net.Bits())
	if n.home == nil || !n.home.On {
		return s + ", not looking"
	}
	up, named, pings, kinds := 0, 0, 0, 0
	from := map[string]int{}
	for _, d := range n.home.Devs {
		if d.Up {
			up++
		}
		if d.heard() != "" {
			named++
		}
		if d.Pings > 0 {
			pings++
		}
		if d.kind(l) != "" {
			kinds++
		}
		for k := range d.Clue.Names {
			from[k]++
		}
	}
	s += fmt.Sprintf("\n  %d devices, %d up, %d named %v, %d identified, %d answer pings\n  last full look %s, relayed %v, router status %v", len(n.home.Devs), up, named, from, kinds, pings, longAgo(n.now()-n.home.Last), n.relay, n.gate != nil)
	if g := n.gate; g != nil {
		s += fmt.Sprintf(" (online %q, line %d, totals %v, port list %v)", g.Online, g.MaxDown, g.Down > 0, g.PortsOK)
	}
	if d, ok := n.io.(interface{ Diag() string }); ok {
		s += "\n  " + d.Diag()
	}
	return s
}

// Text describes the home network for Claude: health and kinds, no names, no
// addresses, and nothing about where people's phones have been.
func (n *HomeNet) Text(id string) string {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.home == nil || !n.home.On || n.link == nil {
		return ""
	}
	now := n.now()
	rl := n.routerLoss()
	how := "cable"
	if n.link.Wifi {
		how = "Wi-Fi"
	}
	out := []string{"This PC is connected by " + how + " at " + model.FirstNonEmpty(speedText(n.link.Speed), "an unknown speed")}
	if g := n.gate; g != nil {
		s := "The router shares its status. Internet connected: " + model.FirstNonEmpty(g.Online, "not said")
		if g.MaxDown > 0 {
			s += ", line speed " + speedText(g.MaxDown) + " down and " + model.FirstNonEmpty(speedText(g.MaxUp), "unknown") + " up"
		}
		if g.Behind {
			s += ", and it sits behind another router or shares its internet address"
		}
		if g.PortsOK {
			s += fmt.Sprintf(". Ports that devices opened to the internet: %d", len(g.Ports))
		}
		out = append(out, s)
	}
	var ds []*NetDev
	people := 0
	for _, d := range n.home.Devs {
		if d.personal() && d.ID != id {
			if d.Up {
				people++
			}
			continue
		}
		ds = append(ds, d)
	}
	slices.SortFunc(ds, func(a, b *NetDev) int { return strings.Compare(a.kind(n.link)+a.MAC, b.kind(n.link)+b.MAC) })
	for _, d := range ds {
		v := d.judge(now, n.live[d.ID], rl, n.link)
		h := d.recent(now, n.live[d.ID])
		s := d.label(n.link) + ": " + v.Say
		if d.ID == id {
			s = "THE QUESTION IS ABOUT THIS ONE. " + s
		}
		if h.asked > 0 && d.Up {
			s += fmt.Sprintf(". Last half hour: %d checks, %d missed, typically answered in %s, worst %s", h.asked, h.lost, msText(h.mid), msText(h.worst))
		}
		if u := d.usual(); u > 0 {
			s += ", usually " + msText(u)
		}
		if h.drops > 0 {
			s += ", dropped off " + model.Plural(h.drops, "time", "times") + " in the last day"
		}
		if d.always() {
			s += ", normally always on"
		}
		if d.newish(n.home) {
			s += ", new on this network and not yet recognised by the owner"
		}
		if private(d.MAC) && !d.personal() {
			s += ", uses a private hardware address"
		}
		if d.ID == id && d.Clue.Model != "" {
			s += ", calls itself model " + d.Clue.Model
		}
		if d.ID == id && len(d.Clue.Does) > 0 {
			s += ", offers " + strings.Join(d.Clue.Does, " ")
		}
		out = append(out, s)
		if len(out) > 60 {
			break
		}
	}
	if people > 0 {
		out = append(out, model.Plural(people, "phone, laptop or similar is", "phones, laptops or similar are")+" connected")
	}
	return strings.Join(out, "\n")
}
