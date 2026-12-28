package app

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"fmt"
	"net/netip"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"lookylook"
	"lookylook/internal/hub"
	"lookylook/internal/model"
	"lookylook/internal/store"
)

// The home network, seen from this PC. There is no router login anywhere in
// here: every device is asked directly whether it's there, and the router is
// only asked what it tells anyone on the network.

// NetLink is how this PC is attached to its network.
type NetLink struct {
	Name   string
	Wifi   bool
	Speed  int64 // bits per second, the slower direction
	Me     netip.Addr
	Net    netip.Prefix
	MAC    string // this PC's own
	Router netip.Addr
	RMAC   string // the router's, which is also how a network is recognised
	index  uint32
}

// NetIO is what the operating system does for us.
type NetIO interface {
	Link() (*NetLink, error)              // nil when there's no home-type connection
	Known() map[netip.Addr]string         // who Windows has heard from lately
	Arp(l *NetLink, ip netip.Addr) string // asks afresh who has this address, "" when nobody answers
	Ping(ip netip.Addr) float32           // ms, -1 when lost
	Clues(ctx context.Context, l *NetLink, ips []netip.Addr) map[netip.Addr]*Clue
	Gate(ctx context.Context, l *NetLink) (*Gate, error)
}

// Clue is what a device says about itself to anyone who asks.
type Clue struct {
	Names map[string]string `json:"names,omitempty"` // where it was heard, and the name
	Model string            `json:"model,omitempty"`
	Maker string            `json:"maker,omitempty"`
	Kind  string            `json:"kind,omitempty"`
	Does  []string          `json:"does,omitempty"` // services it offers, as announced
	T     int64             `json:"t,omitempty"`
}

// NetSlot is a quarter of an hour: slot number, checks, answered, average ms x10, worst ms.
type NetSlot [5]int32

const slotMs = 15 * 60_000

type NetDev struct {
	ID    string    `json:"id"`
	MAC   string    `json:"mac"`
	Old   []string  `json:"old,omitempty"` // private addresses it used before
	IP    string    `json:"ip"`
	More  []string  `json:"more,omitempty"` // it answers at these too
	Clue  Clue      `json:"clue"`
	Name  string    `json:"name,omitempty"` // what the user calls it
	Kind  string    `json:"kind,omitempty"` // what the user says it is
	First int64     `json:"first"`
	Seen  int64     `json:"seen"`
	Since int64     `json:"since"` // up or down since
	Up    bool      `json:"up"`
	Known bool      `json:"known,omitempty"`
	Tell  int       `json:"tell,omitempty"` // 1 warn when it drops, -1 don't, 0 decide from its habits
	Pings int       `json:"pings,omitempty"`
	Slots []NetSlot `json:"slots,omitempty"`
	Log   []int64   `json:"log,omitempty"` // times it came (positive) or went (negative)
	Flag  string    `json:"flag,omitempty"`
}

type NetHome struct {
	RMACs   []string           `json:"rmacs"`
	On      bool               `json:"on"`
	Learned int64              `json:"learned,omitempty"` // when the first full look finished
	Last    int64              `json:"last,omitempty"`
	Devs    map[string]*NetDev `json:"devs"`
	Ports   map[string]int64   `json:"ports,omitempty"` // openings in the router seen before
	PortsAt int64              `json:"portsAt,omitempty"`
}

type probe struct {
	t  int64
	ms float32 // -1 lost, -2 there but it doesn't answer pings
}

type devLive struct {
	rec    []probe
	miss   int
	deaf   int // checks in a row that were answered, but never a ping
	busy   bool
	next   int64
	warned bool
}

type HomeNet struct {
	h    *hub.Hub
	io   NetIO
	now  func() int64
	nap  func(time.Duration)
	wg   sync.WaitGroup
	slot chan struct{}

	mu     sync.Mutex
	link   *NetLink
	why    string // why there's nothing to look at
	linkAt int64
	homes  []*NetHome
	home   *NetHome
	live   map[string]*devLive
	page   int64 // when a page last asked
	busy   bool
	done   int
	total  int
	named  bool // the names are being asked for
	relay  bool // the router answers for every address
	gate   *Gate
	gateAt int64
	gating bool
	gateNo string
	dirty  bool
	saved  int64
	told   string
}

const (
	everyCheck = 60_000
	everyLook  = 5 * 60_000
	everyGate  = 60_000
	phoneGrace = 10 * 60_000
)

func NewHomeNet(h *hub.Hub, io NetIO) *HomeNet {
	n := &HomeNet{h: h, io: io, now: func() int64 { return time.Now().UnixMilli() }, nap: time.Sleep, live: map[string]*devLive{}, slot: make(chan struct{}, 6)}
	h.Store().LoadJSON("net.json", &n.homes)
	n.homes = slices.DeleteFunc(n.homes, func(o *NetHome) bool { return o == nil || len(o.RMACs) == 0 })
	for _, o := range n.homes {
		if o.Devs == nil {
			o.Devs = map[string]*NetDev{}
		}
		for k, d := range o.Devs {
			if d == nil || d.MAC == "" {
				delete(o.Devs, k)
			}
		}
	}
	return n
}

func (n *HomeNet) Run(stop <-chan struct{}) {
	if n.io == nil {
		return
	}
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for {
		n.step()
		select {
		case <-stop:
			n.Save()
			return
		case <-t.C:
		}
	}
}

// step does whatever is due. Nothing leaves the PC unless looking is switched
// on for the network it's on right now.
func (n *HomeNet) step() {
	now := n.now()
	if now-n.linkAt >= 15_000 || now < n.linkAt {
		n.readLink(now)
	}
	n.mu.Lock()
	if n.home == nil || !n.home.On {
		n.mu.Unlock()
		return
	}
	watched := now-n.page < 12_000
	var due []string
	for id, d := range n.home.Devs {
		l := n.liveOf(id)
		if l.busy || now < l.next {
			continue
		}
		every := int64(everyCheck)
		switch {
		case !d.Up && d.personal():
			every = everyLook // the full look finds it again
			if watched {
				every = 30_000
			}
			if now-d.Seen > 30*86400_000 {
				continue
			}
		case !d.Up && now-d.Seen > 86400_000:
			every = everyLook
		case l.miss > 0:
			every = 10_000
		case watched && d.Up:
			every = 4_000
		}
		l.busy, l.next = true, now+every
		due = append(due, id)
	}
	look := !n.busy && now-n.home.Last >= everyLook
	fast := n.home.Learned == 0 || watched
	gate := !n.gating && (now-n.gateAt >= everyGate || watched && n.gate != nil && now-n.gateAt >= 6_000)
	if gate {
		n.gating, n.gateAt = true, now
	}
	save := n.dirty && now-n.saved >= slotMs
	n.mu.Unlock()
	pings := 3
	if watched {
		pings = 1
	}
	for _, id := range due {
		n.wg.Add(1)
		go func() {
			defer n.wg.Done()
			n.slot <- struct{}{}
			defer func() { <-n.slot }()
			n.check(id, pings)
		}()
	}
	if look {
		n.wg.Add(1)
		go func() { defer n.wg.Done(); n.look(fast) }()
	}
	if gate {
		n.wg.Add(1)
		go func() { defer n.wg.Done(); n.readGate() }()
	}
	if save {
		n.Save()
	}
}

func (n *HomeNet) liveOf(id string) *devLive {
	l := n.live[id]
	if l == nil {
		l = &devLive{}
		n.live[id] = l
	}
	return l
}

func (n *HomeNet) Save() {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.save()
}

func (n *HomeNet) save() {
	n.dirty, n.saved = false, n.now()
	n.h.Store().SaveJSON("net.json", n.homes)
}

// readLink notices which network this PC is on. A network is recognised by
// its router's hardware address, so a café with the same numbers isn't home.
func (n *HomeNet) readLink(now int64) {
	l, err := n.io.Link()
	why := ""
	if err != nil {
		why = "Windows wouldn't say how this PC is connected: " + err.Error()
	} else if l == nil {
		why = "This PC isn't connected to a router right now."
	} else if l.RMAC == "" {
		why, l = "The router hasn't answered yet.", nil
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	old, before, was := n.link, n.linkAt, n.home
	n.link, n.linkAt, n.why = l, now, why
	if l == nil {
		n.home = nil
		return
	}
	n.home = nil
	for _, o := range n.homes {
		if slices.Contains(o.RMACs, l.RMAC) {
			n.home = o
			break
		}
	}
	if n.home == nil && was != nil && was.On && old != nil && old.RMAC != l.RMAC && old.index == l.index && old.Me == l.Me && old.Router == l.Router && now-before < 60_000 {
		// Same connection, same addresses, and a different box answering as the router.
		for id, d := range was.Devs {
			if d.MAC == old.RMAC {
				delete(was.Devs, id)
			}
		}
		was.RMACs = append(was.RMACs, l.RMAC)
		n.home, n.dirty = was, true
		n.flag(model.Flag{T: now, Sev: 2, Rule: "home-router", Title: "A different device is answering as your router",
			Why:    "While you were connected, the hardware address behind " + l.Router.String() + " changed from " + pretty(old.RMAC) + " to " + pretty(l.RMAC) + ". Something that pretends to be the router can read traffic that isn't encrypted.",
			Benign: "You swapped or restarted the router, or you have a mesh system whose units take over from each other.",
			Next:   "If you changed nothing, restart the router and see whether the old address comes back. If it doesn't, disconnect devices you don't recognise.",
			Detail: pretty(old.RMAC) + " became " + pretty(l.RMAC)})
	}
	if n.home != was {
		n.gate, n.gateAt, n.gateNo, n.relay = nil, 0, "", false
		if was != nil {
			n.live = map[string]*devLive{}
		}
	}
	if n.home == nil {
		return
	}
	id := model.HashID("dev|" + l.RMAC)
	if d := n.home.Devs[id]; d == nil {
		n.home.Devs[id] = &NetDev{ID: id, MAC: l.RMAC, IP: l.Router.String(), First: now, Seen: now, Since: now, Up: true, Known: true}
	} else {
		d.IP = l.Router.String()
	}
}

// ---------- is it there? ----------

// check asks one device. A ping it answers is proof enough. If it stays
// silent, its hardware address is asked for afresh, which even a device that
// ignores pings has to answer to stay on the network.
func (n *HomeNet) check(id string, pings int) {
	n.mu.Lock()
	h, l := n.home, n.link
	if h == nil || l == nil || h.Devs[id] == nil {
		n.mu.Unlock()
		return
	}
	d := *h.Devs[id]
	router := d.MAC == l.RMAC
	deaf := d.Pings == 0 && n.liveOf(id).deaf > 3 && n.liveOf(id).deaf%20 != 0
	n.mu.Unlock()

	ip, err := netip.ParseAddr(d.IP)
	var got []float32
	answered := false
	if err == nil && l.Net.Contains(ip) {
		for i := 0; i < pings && !deaf; i++ {
			if i > 0 {
				n.nap(150 * time.Millisecond)
			}
			v := n.io.Ping(ip)
			answered = answered || v >= 0
			got = append(got, v)
		}
	}
	owner := ""
	switch {
	case err != nil:
	case answered:
		if owner = n.io.Known()[ip]; owner == "" {
			owner = d.MAC
		}
	case router: // never touch the entry all traffic goes through
		owner = n.io.Known()[ip]
	case l.Net.Contains(ip):
		owner = n.io.Arp(l, ip)
	}
	reach, moved := true, netip.Addr{}
	if owner != d.MAC && !router {
		reach = n.io.Ping(l.Router) >= 0
		for a, m := range n.io.Known() { // it may just have been handed another address
			if m == d.MAC && a != ip && n.io.Arp(l, a) == m {
				moved = a
			}
		}
	}
	now := n.now()
	n.mu.Lock()
	defer n.mu.Unlock()
	lv := n.liveOf(id)
	lv.busy = false
	if n.home != h || h.Devs[id] == nil {
		return
	}
	p := h.Devs[id]
	if owner != p.MAC && !answered && !moved.IsValid() {
		r := h.byMAC(l.RMAC)
		if n.cutOff() || !reach && r != nil && r.Pings > 0 {
			return // this PC lost its own connection, so silence says nothing about the device
		}
	}
	before := p.Up
	if moved.IsValid() {
		p.IP, lv.next = moved.String(), 0
	} else if owner == p.MAC {
		n.here(p, now, got, answered)
	} else {
		n.silent(p, now, got)
		if owner != "" && owner != l.MAC {
			n.saw(now, ip, owner)
		}
	}
	if p.Up != before {
		n.tell()
	}
}

// cutOff reports whether this PC can't even reach its router at the moment.
func (n *HomeNet) cutOff() bool {
	lost, ok, ever := 0, 0, false
	n.h.Recent(func(r *store.Recent) {
		r.Base(func(t *model.Tick) {
			ever = ever || t.PG >= 0 // a router that never answers pings proves nothing
			if t.T <= r.Last.T-10_000 {
				return
			}
			if t.PG >= 0 {
				ok++
			} else if t.PG == -1 {
				lost++
			}
		})
	})
	return ever && lost > ok
}

func (n *HomeNet) here(d *NetDev, now int64, got []float32, pinged bool) {
	l := n.liveOf(d.ID)
	l.miss, l.warned = 0, false
	d.Seen = now
	if !d.Up {
		d.Up, d.Since = true, now
		n.note(d, now)
	}
	if pinged {
		d.Pings, l.deaf = min(d.Pings+1, 1000), 0
	} else {
		l.deaf++
		if l.deaf >= 50 && d.Pings > 0 { // it used to answer pings and has stopped for good
			d.Pings, l.rec = 0, nil
		}
	}
	if d.Pings == 0 {
		got = []float32{-2}
	}
	n.record(d, l, now, got)
}

func (n *HomeNet) silent(d *NetDev, now int64, got []float32) {
	l := n.liveOf(d.ID)
	l.miss++
	l.deaf = 0
	if len(got) == 0 {
		got = []float32{-1}
	}
	n.record(d, l, now, got)
	gone := l.miss >= 2
	if d.personal() {
		gone = now-d.Seen > phoneGrace
	}
	if d.Up && gone {
		d.Up, d.Since = false, d.Seen
		n.note(d, -d.Seen)
	}
}

func (n *HomeNet) note(d *NetDev, t int64) {
	n.dirty = true
	if d.personal() {
		return // no log of when people come and go
	}
	d.Log = append(d.Log, t)
	if len(d.Log) > 200 {
		d.Log = append([]int64(nil), d.Log[len(d.Log)-200:]...)
	}
}

func (n *HomeNet) record(d *NetDev, l *devLive, now int64, got []float32) {
	for _, v := range got {
		l.rec = append(l.rec, probe{now, v})
	}
	cut := now - 30*60_000
	i := 0
	for i < len(l.rec) && (l.rec[i].t < cut || len(l.rec)-i > 600) {
		i++
	}
	l.rec = l.rec[i:]
	if d.personal() {
		return
	}
	s := int32(now / slotMs)
	if k := len(d.Slots); k == 0 || d.Slots[k-1][0] != s {
		d.Slots = append(d.Slots, NetSlot{s})
		for len(d.Slots) > 0 && d.Slots[0][0] <= s-7*96 {
			d.Slots = d.Slots[1:]
		}
	}
	b := &d.Slots[len(d.Slots)-1]
	for _, v := range got {
		b[1]++
		if v == -1 {
			continue
		}
		b[2]++
		if v >= 0 {
			b[3] = int32((int64(b[3])*int64(b[2]-1) + int64(v*10)) / int64(b[2]))
			b[4] = max(b[4], int32(v+.5))
		}
	}
	n.dirty = true
}

// saw is called for every address that answered: an old acquaintance or someone new.
func (n *HomeNet) saw(now int64, ip netip.Addr, mac string) *NetDev {
	h := n.home
	if d := h.byMAC(mac); d != nil {
		if d.MAC != mac {
			d.Old = append(slices.DeleteFunc(d.Old, func(s string) bool { return s == mac }), d.MAC)
			d.MAC = mac
		}
		if d.IP != ip.String() && (!d.Up || now-d.Seen >= 3*everyCheck || n.liveOf(d.ID).miss > 0) {
			d.IP = ip.String()
		}
		if !d.Up {
			d.Up, d.Since = true, now
			n.note(d, now)
			n.liveOf(d.ID).next = 0
		}
		n.liveOf(d.ID).miss = 0
		d.Seen = now
		return d
	}
	if len(h.Devs) >= 500 {
		return nil
	}
	d := &NetDev{ID: model.HashID("dev|" + mac), MAC: mac, IP: ip.String(), First: now, Seen: now, Since: now, Up: true}
	if h.Learned == 0 {
		d.Known = true // what's there on the first look is the starting point
	}
	h.Devs[d.ID] = d
	n.dirty = true
	return d
}

func (h *NetHome) byMAC(mac string) *NetDev {
	if d := h.Devs[model.HashID("dev|"+mac)]; d != nil && d.MAC == mac {
		return d
	}
	for _, d := range h.Devs {
		if d.MAC == mac {
			return d
		}
	}
	for _, d := range h.Devs {
		if slices.Contains(d.Old, mac) {
			return d
		}
	}
	return nil
}

// ---------- the full look ----------

// spread lists the addresses worth asking: this PC's own network, and never
// more than about a thousand of them.
func spread(l *NetLink) []netip.Addr {
	p := l.Net.Masked()
	if p.Bits() < 22 {
		p, _ = l.Me.Prefix(24)
	}
	var out []netip.Addr
	if p.Bits() > 30 {
		return nil
	}
	for a := p.Addr().Next(); p.Contains(a); a = a.Next() {
		out = append(out, a)
	}
	out = out[:len(out)-1] // the last one means everybody
	return slices.DeleteFunc(out, func(a netip.Addr) bool { return a == l.Me || a == l.Router })
}

func (n *HomeNet) look(fast bool) {
	n.mu.Lock()
	h, l := n.home, n.link
	if n.busy || h == nil || l == nil || !h.On {
		n.mu.Unlock()
		return
	}
	first := h.Learned == 0
	list := spread(l)
	here := map[string]bool{}
	for _, d := range h.Devs {
		if d.Up && n.now()-d.Seen < 2*everyCheck {
			here[d.IP] = true // already checked every minute
		}
	}
	list = slices.DeleteFunc(list, func(a netip.Addr) bool { return here[a.String()] })
	n.busy, n.done, n.total, n.named = true, 0, len(list), false
	h.Last = n.now()
	n.mu.Unlock()
	defer func() { n.mu.Lock(); n.busy, n.named = false, false; n.mu.Unlock(); n.tell2() }()

	// In the background it goes gently, a few addresses at a time, so a game never notices.
	many := 6
	if fast {
		many = 48
	}
	work := make(chan netip.Addr)
	var wg sync.WaitGroup
	more := map[string][]string{}
	relayed := 0
	for i := 0; i < many; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			runtime.LockOSThread() // never unlocked: waiting for an answer takes a whole thread, and this way it ends with the look
			for ip := range work {
				mac := n.io.Arp(l, ip)
				n.mu.Lock()
				n.done++
				if n.home == h && h.On && mac != "" && mac != l.MAC {
					if mac == l.RMAC {
						relayed++
						more[mac] = append(more[mac], ip.String())
					} else if d := n.saw(n.now(), ip, mac); d != nil && d.IP != ip.String() {
						more[mac] = append(more[mac], ip.String())
					}
				}
				n.mu.Unlock()
			}
		}()
	}
	for _, ip := range list {
		n.mu.Lock()
		stop := n.home != h || !h.On
		n.mu.Unlock()
		if stop {
			break
		}
		work <- ip
	}
	close(work)
	wg.Wait()

	n.mu.Lock()
	if n.home != h || !h.On {
		n.mu.Unlock()
		return
	}
	n.relay = relayed > 20 && relayed*2 > len(list)
	now := n.now()
	var ask []netip.Addr
	fresh := map[string]bool{}
	for _, d := range h.Devs {
		if !d.Up {
			continue
		}
		d.More = more[d.MAC]
		if len(d.More) > 40 {
			d.More = nil
		}
		slices.Sort(d.More)
		if !d.Known && d.Flag == "" && d.First >= h.Learned {
			fresh[d.ID] = true
		}
		old := now-d.Clue.T > 86400_000 || len(d.Clue.Names) == 0 && now-d.Clue.T > 30*60_000
		if ip, err := netip.ParseAddr(d.IP); err == nil && old {
			ask = append(ask, ip)
		}
	}
	n.named = true
	n.mu.Unlock()
	n.tell2()

	if len(ask) > 0 {
		c, stop := context.WithTimeout(context.Background(), 25*time.Second)
		got := n.io.Clues(c, l, ask)
		stop()
		n.mu.Lock()
		if n.home != h {
			n.mu.Unlock()
			return
		}
		for _, d := range h.Devs {
			ip, _ := netip.ParseAddr(d.IP)
			if !d.Up || !slices.Contains(ask, ip) {
				continue
			}
			was := d.personal()
			if c := got[ip]; c != nil {
				d.Clue = c.over(d.Clue)
			}
			d.Clue.T = now
			if d.personal() && !was {
				d.Slots, d.Log = nil, nil
			}
		}
		n.mu.Unlock()
	}

	n.mu.Lock()
	defer n.mu.Unlock()
	if n.home != h {
		return
	}
	if first {
		n.carryOver()
	}
	for id := range fresh {
		d := h.Devs[id]
		if d == nil || n.sameAs(d) {
			continue
		}
		if h.Learned > 0 {
			n.newcomer(d)
		}
	}
	if first {
		h.Learned = n.now()
	}
	h.prune(n.now())
	n.save()
}

func (c *Clue) over(old Clue) Clue {
	o := *c
	if o.Names == nil {
		o.Names = map[string]string{}
	}
	for k, v := range old.Names {
		if o.Names[k] == "" {
			o.Names[k] = v
		}
	}
	for _, p := range [][2]*string{{&o.Model, &old.Model}, {&o.Maker, &old.Maker}, {&o.Kind, &old.Kind}} {
		if *p[0] == "" {
			*p[0] = *p[1]
		}
	}
	if len(o.Does) == 0 {
		o.Does = old.Does
	}
	return o
}

// sameAs recognises a phone that came back with a new private address, by a
// name that is its own. "iPhone" fits half the street and proves nothing.
func (n *HomeNet) sameAs(d *NetDev) bool {
	name := d.heard()
	if !private(d.MAC) || !ownName(name) {
		return false
	}
	for _, o := range n.home.Devs {
		if o == d || !private(o.MAC) || o.Seen >= d.First || !strings.EqualFold(o.heard(), name) || o.kind(n.link) != d.kind(n.link) {
			continue
		}
		o.Old = append(o.Old, o.MAC)
		if len(o.Old) > 12 {
			o.Old = o.Old[1:]
		}
		o.MAC, o.IP, o.Seen, o.Clue = d.MAC, d.IP, d.Seen, d.Clue
		if !o.Up {
			o.Up, o.Since = true, d.First
		}
		delete(n.home.Devs, d.ID)
		delete(n.live, d.ID)
		return true
	}
	return false
}

// carryOver brings names along when the router was replaced: the same devices
// behind a different router are still the same home.
func (n *HomeNet) carryOver() {
	for i, o := range n.homes {
		if o == n.home {
			continue
		}
		same := 0
		for _, d := range n.home.Devs {
			if old := o.byMAC(d.MAC); old != nil && !slices.Contains(o.RMACs, d.MAC) {
				same++
			}
		}
		if same < 3 {
			continue
		}
		for id, old := range o.Devs {
			if slices.Contains(o.RMACs, old.MAC) {
				continue
			}
			if d := n.home.byMAC(old.MAC); d != nil {
				old.IP, old.Up, old.Seen, old.Clue = d.IP, d.Up, d.Seen, d.Clue
				delete(n.home.Devs, d.ID)
				delete(n.live, d.ID)
			}
			n.home.Devs[id] = old
		}
		n.homes = slices.Delete(n.homes, i, i+1)
		return
	}
}

func (h *NetHome) prune(now int64) {
	for id, d := range h.Devs {
		days := int64(120)
		if d.Name != "" {
			continue
		}
		if private(d.MAC) {
			days = 45
		}
		if !d.Up && now-d.Seen > days*86400_000 {
			delete(h.Devs, id)
		}
	}
}

// ---------- things worth a warning ----------

func (n *HomeNet) flag(f model.Flag) string { return n.h.Flags().Home(f) }

func (n *HomeNet) newcomer(d *NetDev) {
	sev, k := 2, d.kind(n.link)
	if d.personal() {
		sev = 1
	}
	benign := "Something you just bought or plugged in, or a guest's device."
	if private(d.MAC) {
		benign = "A guest's phone, or one of yours that switched to a new private address, which phones do now and then."
	}
	what := ""
	if k != "" {
		what = " It looks like " + article(kindWord[k]) + "."
	}
	d.Flag = n.flag(model.Flag{T: d.First, Sev: sev, Rule: "home-new", Title: "New on your network: " + d.title(n.link),
		Why: "It answered at " + d.IP + " for the first time." + what + " " + cap1(d.makerNote()), Benign: benign,
		Next:   "If it's yours, mark it as known. If nobody in the house recognises it, change the Wi-Fi password, which disconnects everything until it has the new one.",
		Detail: d.IP + ", " + pretty(d.MAC)})
}

func cap1(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// Ports that let someone in rather than letting a game or a call through.
var doorPorts = map[int]string{22: "remote logins", 23: "remote logins without encryption", 445: "file sharing", 139: "file sharing", 3389: "Remote Desktop", 5900: "remote control of the screen", 5985: "remote management", 21: "file transfer"}

func (n *HomeNet) readGate() {
	n.mu.Lock()
	h, l := n.home, n.link
	n.mu.Unlock()
	if h == nil || l == nil {
		n.mu.Lock()
		n.gating = false
		n.mu.Unlock()
		return
	}
	c, stop := context.WithTimeout(context.Background(), 20*time.Second)
	defer stop()
	g, err := n.io.Gate(c, l)
	now := n.now()
	n.mu.Lock()
	defer n.mu.Unlock()
	n.gating = false
	if n.home != h {
		return
	}
	if err != nil || g == nil {
		if n.gate == nil || now-n.gate.T > 5*60_000 {
			n.gate, n.gateNo = nil, "none"
			n.gateAt = now + 9*60_000 // most routers that don't answer never will
		}
		return
	}
	g.T, n.gateNo = now, ""
	if o := n.gate; o != nil && g.Down >= o.Down && g.Up >= o.Up && o.Down+o.Up > 0 && now > o.T {
		s := float64(now-o.T) / 1000
		g.InRate, g.OutRate, g.Rated = float64(g.Down-o.Down)/s, float64(g.Up-o.Up)/s, true
	}
	n.gate = g
	if !g.PortsOK {
		return
	}
	if h.Ports == nil {
		h.Ports = map[string]int64{}
	}
	for _, p := range g.Ports {
		k := fmt.Sprint(p.Proto, " ", p.Out, " ", p.To, " ", p.In)
		if h.Ports[k] == 0 && h.PortsAt > 0 {
			who := n.whoIs(p.To)
			sev, why := 1, "Anyone on the internet can now reach that port on it."
			if d := doorPorts[p.In]; d != "" {
				sev, why = 3, "That port is for "+d+", so anyone on the internet can now try to get in."
			}
			n.flag(model.Flag{T: now, Sev: sev, Rule: "home-port", Title: who + " opened a port to the internet",
				Why:    fmt.Sprintf("Port %d (%s) now leads from the internet to %s, port %d%s. %s", p.Out, p.Proto, p.To, p.In, quoted(p.What), why),
				Benign: "Games, voice calls, consoles and torrent programs do this by themselves so that others can reach them.",
				Next:   "If you don't recognise the reason, switch off UPnP in the router. Games then may report a stricter connection.",
				Detail: k})
		}
		h.Ports[k] = now
	}
	for k, t := range h.Ports {
		if now-t > 30*86400_000 {
			delete(h.Ports, k)
		}
	}
	h.PortsAt = now
	n.dirty = true
}

func quoted(s string) string {
	if s == "" {
		return ""
	}
	return ", described as “" + s + "”"
}

func (n *HomeNet) whoIs(ip string) string {
	if n.link != nil && ip == n.link.Me.String() {
		return "This PC"
	}
	for _, d := range n.home.Devs {
		if d.IP == ip {
			return d.title(n.link)
		}
	}
	return "A device"
}

// tell lets an open page know that something changed. The caller holds the lock.
func (n *HomeNet) tell() {
	s := n.sum()
	k := fmt.Sprint(s)
	if k != n.told {
		n.told = k
		go n.h.Cast("net", s)
	}
}

func (n *HomeNet) tell2() {
	n.mu.Lock()
	s := n.sum()
	n.told = fmt.Sprint(s)
	n.mu.Unlock()
	n.h.Cast("net", s)
}

type NetSum struct {
	On    bool     `json:"on"`
	Can   bool     `json:"can"`
	Count int      `json:"count"`
	Look  int      `json:"look"`
	New   int      `json:"new"`
	Gone  []string `json:"gone,omitempty"`
}

func (n *HomeNet) sum() NetSum {
	s := NetSum{Can: n.link != nil}
	if n.home == nil || !n.home.On {
		return s
	}
	s.On = true
	now := n.now()
	rl := n.routerLoss()
	for _, d := range n.home.Devs {
		if n.link != nil && d.MAC == n.link.RMAC {
			continue
		}
		if d.Up {
			s.Count++
		}
		v := d.judge(now, n.live[d.ID], rl, n.link)
		if v.State == "look" || v.State == "gone" {
			s.Look++
		}
		if v.State == "gone" {
			s.Gone = append(s.Gone, d.title(n.link))
		}
		if d.newish(n.home) {
			s.New++
		}
	}
	sort.Strings(s.Gone)
	return s
}

func (n *HomeNet) Sum() NetSum { n.mu.Lock(); defer n.mu.Unlock(); return n.sum() }

func (d *NetDev) newish(h *NetHome) bool { return !d.Known && h.Learned > 0 }

// ---------- makers ----------

var makersGz = lookylook.Makers

var makerSeen sync.Map

// chipMaker looks up who a hardware address was issued to.
func chipMaker(mac string) string {
	if len(mac) != 12 || private(mac) {
		return ""
	}
	p := strings.ToUpper(mac[:6])
	if v, ok := makerSeen.Load(p); ok {
		return v.(string)
	}
	// Read through once per new device and forgotten again. Keeping the list
	// open would cost half a megabyte for something asked twenty times.
	out := ""
	if z, err := gzip.NewReader(bytes.NewReader(makersGz)); err == nil {
		sc := bufio.NewScanner(z)
		sc.Buffer(make([]byte, 0, 32<<10), 64<<10)
		for out == "" && sc.Scan() {
			name, list, _ := bytes.Cut(sc.Bytes(), []byte{'\t'})
			for i := 0; i+6 <= len(list); i += 6 {
				if string(list[i:i+6]) == p {
					out = string(name)
					break
				}
			}
		}
	}
	if out == "Private" || strings.HasPrefix(out, "IEEE") {
		out = ""
	}
	makerSeen.Store(p, out)
	return out
}

// private reports whether an address was made up by the device itself, as
// phones do so that they can't be followed from network to network.
func private(mac string) bool {
	if len(mac) != 12 {
		return false
	}
	c := strings.IndexByte("0123456789abcdef", mac[1])
	return c >= 0 && c&2 != 0
}

func pretty(mac string) string {
	if len(mac) != 12 {
		return mac
	}
	p := make([]string, 0, 6)
	for i := 0; i < 12; i += 2 {
		p = append(p, mac[i:i+2])
	}
	return strings.ToUpper(strings.Join(p, ":"))
}
