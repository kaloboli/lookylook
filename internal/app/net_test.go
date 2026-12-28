package app

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"lookylook/internal/flags"
	"lookylook/internal/hub"
	"lookylook/internal/model"
	"lookylook/internal/store"
)

type fakeDev struct {
	mac  string
	ping float32 // -1 ignores pings
	clue *Clue
}

type fakeNet struct {
	mu    sync.Mutex
	l     *NetLink
	devs  map[string]*fakeDev
	gate  *Gate
	arps  int
	asked map[string]int
}

func (f *fakeNet) Link() (*NetLink, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.l == nil {
		return nil, nil
	}
	c := *f.l
	return &c, nil
}
func (f *fakeNet) Known() map[netip.Addr]string {
	f.mu.Lock()
	defer f.mu.Unlock()
	m := map[netip.Addr]string{}
	for ip, d := range f.devs {
		m[netip.MustParseAddr(ip)] = d.mac
	}
	return m
}
func (f *fakeNet) Arp(_ *NetLink, ip netip.Addr) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.arps++
	f.asked[ip.String()]++
	if d := f.devs[ip.String()]; d != nil {
		return d.mac
	}
	return ""
}
func (f *fakeNet) Ping(ip netip.Addr) float32 {
	f.mu.Lock()
	defer f.mu.Unlock()
	if d := f.devs[ip.String()]; d != nil {
		return d.ping
	}
	return -1
}
func (f *fakeNet) Clues(_ context.Context, _ *NetLink, ips []netip.Addr) map[netip.Addr]*Clue {
	f.mu.Lock()
	defer f.mu.Unlock()
	m := map[netip.Addr]*Clue{}
	for _, ip := range ips {
		if d := f.devs[ip.String()]; d != nil && d.clue != nil {
			c := *d.clue
			m[ip] = &c
		}
	}
	return m
}
func (f *fakeNet) Gate(context.Context, *NetLink) (*Gate, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.gate == nil {
		return nil, fmt.Errorf("no")
	}
	c := *f.gate
	c.Ports = append([]Port{}, f.gate.Ports...)
	return &c, nil
}
func (f *fakeNet) set(ip string, d *fakeDev) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if d == nil {
		delete(f.devs, ip)
	} else {
		f.devs[ip] = d
	}
}

const (
	rmac = "c0c9e3000001"
	nmac = "001132000010" // Synology
	pmac = "4a11c2000050" // a private address
	emac = "18fe34000077" // Espressif
)

type netRig struct {
	*HomeNet
	f   *fakeNet
	h   *hub.Hub
	t   int64
	tst *testing.T
}

func newRig(t *testing.T) *netRig {
	h, err := hub.New(t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(h.Close)
	me := netip.MustParseAddr("192.168.1.5")
	f := &fakeNet{asked: map[string]int{}, l: &NetLink{Name: "Ethernet", Speed: 1e9, Me: me, Net: netip.PrefixFrom(me, 24), MAC: "047c16000005", Router: netip.MustParseAddr("192.168.1.1"), RMAC: rmac, index: 3},
		devs: map[string]*fakeDev{"192.168.1.1": {rmac, 1, nil},
			"192.168.1.10": {nmac, .8, &Clue{Names: names("mdns", "DiskStation"), Does: []string{"_adisk._tcp"}}},
			"192.168.1.50": {pmac, 40, &Clue{Names: names("mdns", "Marias-iPhone")}}}}
	r := &netRig{HomeNet: NewHomeNet(h, f), f: f, h: h, t: time.Now().UnixMilli(), tst: t}
	r.now = func() int64 { return r.t }
	r.nap = func(time.Duration) {}
	return r
}

// run lets the given time pass, second by second.
func (r *netRig) run(d time.Duration) {
	for end := r.t + d.Milliseconds(); r.t < end; r.t += 1000 {
		r.step()
		r.wg.Wait()
	}
}
func (r *netRig) dev(mac string) *NetDev {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.home == nil {
		return nil
	}
	return r.home.byMAC(mac)
}
func (r *netRig) say(mac string) Verdict {
	d := r.dev(mac)
	if d == nil {
		r.tst.Fatalf("%s isn't known", mac)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return d.judge(r.t, r.live[d.ID], r.routerLoss(), r.link)
}
func (r *netRig) flags(rule string) (out []*model.Flag) {
	for _, f := range r.h.Flags().List() {
		if f.Rule == rule {
			out = append(out, f)
		}
	}
	return
}

func TestNothingIsAskedBeforeYes(t *testing.T) {
	r := newRig(t)
	r.run(20 * time.Minute)
	if r.f.arps != 0 || len(r.homes) != 0 {
		t.Fatalf("asked %d addresses without being told to", r.f.arps)
	}
	if v := r.View(true); v.Sum.On || v.Link == nil || len(v.Devs) != 0 {
		t.Fatalf("%+v", v)
	}
}

func TestFindsAndForgetsNobody(t *testing.T) {
	r := newRig(t)
	r.run(time.Second)
	if err := r.Do("on", "", "", 0); err != nil {
		t.Fatal(err)
	}
	r.run(2 * time.Minute)
	v := r.View(false)
	if len(v.Devs) != 2 || v.Sum.Count != 2 || v.Router == nil || v.Sum.New != 0 {
		t.Fatalf("%+v", v.Sum)
	}
	if r.f.asked["192.168.1.0"]+r.f.asked["192.168.1.255"]+r.f.asked["192.168.1.5"]+r.f.asked["192.168.1.1"] != 0 {
		t.Fatal("asked the router's, its own or an address that means everybody")
	}
	if n := len(r.flags("home-new")); n != 0 {
		t.Fatalf("%d warnings on the first look", n)
	}
	nas := r.dev(nmac)
	if nas.kind(nil) != "nas" || nas.personal() || nas.title(nil) != "DiskStation" {
		t.Fatalf("%q %q", nas.kind(nil), nas.title(nil))
	}
	if p := r.dev(pmac); p.kind(nil) != "phone" || !p.personal() {
		t.Fatalf("%q", p.kind(nil))
	}
	if s := r.say(nmac); s.State != "ok" || s.Say != "Fine" {
		t.Fatalf("%+v", s)
	}
	// Somebody new turns up.
	r.f.set("192.168.1.77", &fakeDev{emac, 20, nil})
	r.run(7 * time.Minute)
	fl := r.flags("home-new")
	if len(fl) != 1 || fl[0].Sev != 2 || !strings.Contains(fl[0].Title, "Espressif") {
		t.Fatalf("%+v", fl)
	}
	d := r.dev(emac)
	if s := r.Sum(); s.New != 1 {
		t.Fatalf("%+v", s)
	}
	if err := r.Do("known", d.ID, "", 1); err != nil {
		t.Fatal(err)
	}
	if s := r.Sum(); s.New != 0 || !r.flags("home-new")[0].Known {
		t.Fatal("marking it as known didn't settle the warning")
	}
	r.FlagKnown(d.Flag, false)
	if r.Sum().New != 1 {
		t.Fatal("the Flags page and the device disagree")
	}
	r.FlagKnown(d.Flag, true)
	r.run(11 * time.Minute)
	if n := len(r.flags("home-new")); n != 1 {
		t.Fatalf("warned %d times about one device", n)
	}
	// And it's all still there after a restart.
	if err := r.Do("name", d.ID, "  Desk\x00 lamp ", 0); err != nil {
		t.Fatal(err)
	}
	n := NewHomeNet(r.h, r.f)
	n.readLink(r.t)
	if n.home == nil || !n.home.On || n.home.Devs[d.ID].Name != "Desk lamp" {
		t.Fatal("names were lost")
	}
}

func TestGoneMeansGone(t *testing.T) {
	r := newRig(t)
	r.run(time.Second)
	r.Do("on", "", "", 0)
	r.run(3 * time.Minute)
	nas := r.dev(nmac)
	r.Do("tell", nas.ID, "", 1)

	// It stops answering pings but is still there: not gone, and not healthy.
	r.f.set("192.168.1.10", &fakeDev{nmac, -1, nil})
	r.run(12 * time.Minute)
	if d := r.dev(nmac); !d.Up {
		t.Fatal("called gone while its hardware address still answered")
	}
	if s := r.say(nmac); s.State != "look" {
		t.Fatalf("%+v", s)
	}
	r.f.set("192.168.1.10", &fakeDev{nmac, .8, nil})
	r.run(40 * time.Minute)
	if s := r.say(nmac); s.State != "ok" {
		t.Fatalf("%+v", s)
	}
	// Now it's really off.
	left := r.t
	r.f.set("192.168.1.10", nil)
	r.run(3 * time.Minute)
	s := r.say(nmac)
	if s.State != "gone" || r.Sum().Look != 1 {
		t.Fatalf("%+v", s)
	}
	if d := r.dev(nmac); left-d.Since > 61_000 || d.Since > left {
		t.Fatalf("down since is off by %d s", (left-d.Since)/1000)
	}
	r.f.set("192.168.1.10", &fakeDev{nmac, .8, nil})
	r.run(2 * time.Minute)
	d := r.dev(nmac)
	if !d.Up || len(d.Log) != 2 || d.Log[0] >= 0 || d.Log[1] <= 0 {
		t.Fatalf("up %v log %v", d.Up, d.Log)
	}
}

func TestSilentPCsAreStillThere(t *testing.T) {
	r := newRig(t)
	r.f.set("192.168.1.60", &fakeDev{"3cecef000060", -1, &Clue{Names: names("netbios", "DESKTOP-AB12")}})
	r.run(time.Second)
	r.Do("on", "", "", 0)
	r.run(40 * time.Minute)
	s, d := r.say("3cecef000060"), r.dev("3cecef000060")
	if s.State != "ok" || s.Say != "Answering" || !d.Up || d.kind(nil) != "pc" {
		t.Fatalf("%+v %+v", s, d)
	}
}

func TestPhonesKeepNoDiary(t *testing.T) {
	r := newRig(t)
	r.run(time.Second)
	r.Do("on", "", "", 0)
	r.run(5 * time.Minute)
	r.f.set("192.168.1.50", nil)
	r.run(4 * time.Minute)
	if d, s := r.dev(pmac), r.say(pmac); !d.Up || s.State != "quiet" {
		t.Fatalf("a napping phone: up %v, %+v", d.Up, s)
	}
	r.run(9 * time.Minute)
	d := r.dev(pmac)
	if s := r.say(pmac); d.Up || s.State != "away" || r.Sum().Look != 0 {
		t.Fatalf("up %v %+v", d.Up, s)
	}
	r.f.set("192.168.1.50", &fakeDev{pmac, 40, nil})
	r.run(7 * time.Minute)
	if !d.Up || len(d.Log) != 0 || len(d.Slots) != 0 {
		t.Fatalf("up %v, kept %d comings and goings, %d readings", d.Up, len(d.Log), len(d.Slots))
	}
	if r.Do("tell", d.ID, "", 1) == nil {
		t.Fatal("offered to report on a person's phone")
	}
	for _, x := range r.View(false).Devs {
		if x.Personal && (x.Day != nil || x.Week != nil || x.Drops != nil) {
			t.Fatal("the page gets a phone's history")
		}
	}
	if s := r.Text("all"); strings.Contains(s, "Maria") || strings.Contains(s, "192.168") || strings.Contains(s, "DiskStation") || !strings.Contains(s, "1 phone") {
		t.Fatalf("Claude would read:\n%s", s)
	}
}

func TestOwnOutageBlamesNobody(t *testing.T) {
	r := newRig(t)
	r.run(time.Second)
	r.Do("on", "", "", 0)
	r.run(5 * time.Minute)
	for i := 0; i < 60; i++ {
		r.h.Recent(func(q *store.Recent) { q.Push(&model.Tick{T: r.t - int64(80-i)*1000, PG: 1}) })
	}
	for i := 0; i < 20; i++ {
		r.h.Recent(func(q *store.Recent) { q.Push(&model.Tick{T: r.t - int64(20-i)*1000, PG: -1}) })
	}
	r.f.set("192.168.1.10", nil)
	r.run(5 * time.Minute)
	if d := r.dev(nmac); !d.Up {
		t.Fatal("blamed a device for this PC's own lost connection")
	}
}

func TestSamePhoneNewAddress(t *testing.T) {
	r := newRig(t)
	r.run(time.Second)
	r.Do("on", "", "", 0)
	r.run(5 * time.Minute)
	id := r.dev(pmac).ID
	r.Do("name", id, "Maria", 0)
	r.f.set("192.168.1.50", nil)
	r.f.set("192.168.1.61", &fakeDev{"da0101000061", 40, &Clue{Names: names("mdns", "Marias-iPhone")}})
	r.run(12 * time.Minute)
	d := r.dev("da0101000061")
	if d == nil || d.ID != id || d.Name != "Maria" || d.IP != "192.168.1.61" || len(r.flags("home-new")) != 0 {
		t.Fatalf("%+v, %d warnings", d, len(r.flags("home-new")))
	}
	// A name that fits any phone proves nothing.
	r.f.set("192.168.1.62", &fakeDev{"da0101000062", 40, &Clue{Names: names("dns", "iPhone")}})
	r.run(7 * time.Minute)
	r.f.set("192.168.1.62", nil)
	r.f.set("192.168.1.63", &fakeDev{"da0101000063", 40, &Clue{Names: names("dns", "iPhone")}})
	r.run(12 * time.Minute)
	if n := len(r.flags("home-new")); n != 2 {
		t.Fatalf("%d warnings for two strangers called iPhone", n)
	}
}

func TestOtherNetworksAreLeftAlone(t *testing.T) {
	r := newRig(t)
	r.run(time.Second)
	r.Do("on", "", "", 0)
	r.run(3 * time.Minute)
	// The cable comes out, then the PC is in a café with the same addresses.
	home := *r.f.l
	r.f.l = nil
	r.run(time.Minute)
	cafe := home
	cafe.RMAC, cafe.index = "aabbcc000001", 9
	r.f.l = &cafe
	before := r.f.arps
	r.run(20 * time.Minute)
	if r.f.arps != before || r.Sum().On {
		t.Fatal("looked around on somebody else's network")
	}
	if len(r.flags("home-router")) != 0 {
		t.Fatal("another network is not a changed router")
	}
	r.f.l = &home
	r.run(time.Minute)
	if !r.Sum().On {
		t.Fatal("didn't pick up again at home")
	}
	// Same connection, same addresses, different box: that is worth a warning.
	spoof := home
	spoof.RMAC = "020202000009"
	r.f.l = &spoof
	r.run(time.Minute)
	if fl := r.flags("home-router"); len(fl) != 1 || !r.Sum().On {
		t.Fatalf("%d warnings", len(fl))
	}
	r.f.l = &home
	r.run(time.Minute)
	r.f.l = &spoof
	r.run(time.Minute)
	if fl := r.flags("home-router"); len(fl) != 1 {
		t.Fatal("a mesh that takes turns should be mentioned once")
	}
}

func TestNewRouterKeepsNames(t *testing.T) {
	r := newRig(t)
	r.f.set("192.168.1.20", &fakeDev{"f0f6c1000020", 3, nil})
	r.run(time.Second)
	r.Do("on", "", "", 0)
	r.run(3 * time.Minute)
	r.Do("name", r.dev("f0f6c1000020").ID, "Kitchen", 0)
	r.f.l = nil
	r.run(time.Minute)
	n := NetLink{Name: "Ethernet", Me: netip.MustParseAddr("192.168.1.5"), Net: netip.MustParsePrefix("192.168.1.5/24"), MAC: "047c16000005", Router: netip.MustParseAddr("192.168.1.1"), RMAC: "c0c9e3999999", index: 3}
	r.f.l = &n
	r.f.set("192.168.1.1", &fakeDev{"c0c9e3999999", 1, nil})
	r.run(time.Minute)
	if err := r.Do("on", "", "", 0); err != nil {
		t.Fatal(err)
	}
	r.run(3 * time.Minute)
	if d := r.dev("f0f6c1000020"); d == nil || d.Name != "Kitchen" || len(r.homes) != 1 {
		t.Fatalf("%+v, %d networks", d, len(r.homes))
	}
	if len(r.flags("home-new")) != 0 {
		t.Fatal("called old friends new")
	}
}

func TestDoorsInTheRouter(t *testing.T) {
	r := newRig(t)
	r.f.gate = &Gate{Online: "yes", PortsOK: true, Down: 1e9, Up: 1e8, Ports: []Port{{"UDP", 9308, "192.168.1.10", 9308, "game"}}}
	r.run(time.Second)
	r.Do("on", "", "", 0)
	r.run(3 * time.Minute)
	if len(r.flags("home-port")) != 0 {
		t.Fatal("warned about what was already there")
	}
	r.f.mu.Lock()
	r.f.gate.Ports = append(r.f.gate.Ports, Port{"TCP", 3389, "192.168.1.10", 3389, "x"}, Port{"TCP", 51000, "192.168.1.5", 51000, "BitTorrent"})
	r.f.gate.Down += 6e7
	r.f.mu.Unlock()
	r.run(2 * time.Minute)
	fl := r.flags("home-port")
	if len(fl) != 2 {
		t.Fatalf("%d warnings", len(fl))
	}
	for _, f := range fl {
		if strings.Contains(f.Detail, "3389") != (f.Sev == 3) {
			t.Fatalf("%+v", f)
		}
		if strings.Contains(f.Detail, "51000") && !strings.HasPrefix(f.Title, "This PC") {
			t.Fatal(f.Title)
		}
	}
}

func TestRelayingRouter(t *testing.T) {
	r := newRig(t)
	for i := 2; i < 255; i++ {
		if ip := fmt.Sprintf("192.168.1.%d", i); r.f.devs[ip] == nil && i != 5 {
			r.f.devs[ip] = &fakeDev{rmac, 1, nil}
		}
	}
	r.run(time.Second)
	r.Do("on", "", "", 0)
	r.run(2 * time.Minute)
	if v := r.View(false); !v.Relay || len(v.Devs) != 2 {
		t.Fatalf("relay %v, %d devices", v.Relay, len(v.Devs))
	}
}

func TestSpread(t *testing.T) {
	for p, want := range map[string]int{"192.168.1.5/24": 252, "10.0.0.5/8": 252, "192.168.4.5/22": 1020, "192.168.1.5/30": 1, "10.1.1.5/31": 0} {
		pf := netip.MustParsePrefix(p)
		got := spread(&NetLink{Me: pf.Addr(), Net: pf, Router: pf.Masked().Addr().Next()})
		if p == "192.168.1.5/30" {
			got = spread(&NetLink{Me: pf.Addr(), Net: pf, Router: netip.MustParseAddr("192.168.1.6")})
			want = 0
		}
		if len(got) != want {
			t.Errorf("%s: %d addresses, want %d", p, len(got), want)
		}
	}
}

// ---------- the languages ----------

func putName(b []byte, s string) []byte {
	for _, l := range strings.Split(s, ".") {
		l = strings.ReplaceAll(l, "\x01", ".")
		b = append(append(b, byte(len(l))), l...)
	}
	return append(b, 0)
}

func reply(rs ...rec) []byte {
	b := make([]byte, 12)
	b[2] = 0x84
	be.PutUint16(b[6:], uint16(len(rs)))
	for _, r := range rs {
		b = putName(b, r.name)
		b = be.AppendUint16(b, r.typ)
		b = append(b, 0x80, 1, 0, 0, 0, 120)
		var d []byte
		switch r.typ {
		case dnsA:
			a := r.ip.As4()
			d = a[:]
		case dnsPTR:
			d = putName(nil, r.text)
		case dnsSRV:
			d = putName(make([]byte, 6), r.text)
		case dnsTXT:
			for _, t := range r.txt {
				d = append(append(d, byte(len(t))), t...)
			}
		}
		b = append(be.AppendUint16(b, uint16(len(d))), d...)
	}
	return b
}

func TestBonjour(t *testing.T) {
	tv, mac := netip.MustParseAddr("192.168.1.23"), netip.MustParseAddr("192.168.1.24")
	c := clues{}
	c.bonjour(tv, reply(
		rec{name: "_airplay._tcp.local", typ: dnsPTR, text: "Mr\x01 Smith's TV._airplay._tcp.local"},
		rec{name: "Mr\x01 Smith's TV._airplay._tcp.local", typ: dnsTXT, txt: []string{"model=AppleTV14,1", "deviceid=AA"}},
		rec{name: "_smb._tcp.local", typ: dnsPTR, text: "Sleepy Mac._smb._tcp.local"},
		rec{name: "Sleepy Mac._smb._tcp.local", typ: dnsSRV, text: "Sleepy-Mac.local"},
		rec{name: "Sleepy-Mac.local", typ: dnsA, ip: mac},
	))
	if d := c[tv]; d == nil || d.Names["airplay"] != "Mr. Smith's TV" || d.Model != "AppleTV14,1" {
		t.Fatalf("%+v", d)
	}
	if d := (&NetDev{MAC: "3c22fb000001", Clue: *c[tv]}); d.kind(nil) != "tv" {
		t.Fatalf("%q", d.kind(nil))
	}
	if d := c[mac]; d == nil || d.Names["mdns"] != "Sleepy-Mac" || d.Names["service"] != "Sleepy Mac" {
		t.Fatalf("a box answering for a sleeping one: %+v", d)
	}
	r := clues{}
	r.routerNames(reply(rec{name: reverse(tv), typ: dnsPTR, text: "living-room.lan"}, rec{name: reverse(mac), typ: dnsPTR, text: "192-168-1-24.home"}))
	if r[tv].Names["dns"] != "living-room" || r[mac] != nil && len(r[mac].Names) != 0 {
		t.Fatalf("%+v", r)
	}
	q := dnsAsk(7, dnsPTR, false, reverse(tv))
	if n, _, err := dnsName(q, 12); err != nil || n != "23.1.168.192.in-addr.arpa" {
		t.Fatal(n, err)
	}
}

func TestNetbios(t *testing.T) {
	b := make([]byte, 12)
	b[2], b[7] = 0x84, 1
	b = append(b, netbiosAsk()[12:46]...)
	b = append(b, 0, 0x21, 0, 1, 0, 0, 0, 0, 0, 60, 2)
	b = append(b, "WORKGROUP      \x00\x84\x00"...)
	b = append(b, "DESKTOP-AB12   \x00\x04\x00"...)
	if n := netbiosName(b); n != "DESKTOP-AB12" {
		t.Fatalf("%q", n)
	}
	for i := range b {
		netbiosName(b[:i])
	}
}

func FuzzStrangers(f *testing.F) {
	ip := netip.MustParseAddr("192.168.1.9")
	f.Add(reply(rec{name: "_airplay._tcp.local", typ: dnsPTR, text: "A._airplay._tcp.local"}, rec{name: "A._airplay._tcp.local", typ: dnsTXT, txt: []string{"model=x"}}))
	f.Add([]byte("\x00\x00\x84\x00\x00\x00\x00\x01\x00\x00\x00\x00\xc0\x0c\x00\x0c\x00\x01\x00\x00\x00\x00\x00\x02\xc0\x0c"))
	f.Add([]byte("HTTP/1.1 200 OK\r\nLOCATION: http://192.168.1.9/x\r\n\r\n"))
	f.Fuzz(func(t *testing.T, b []byte) {
		c := clues{}
		c.bonjour(ip, b)
		c.routerNames(b)
		netbiosName(b)
		ssdpLocation(append([]byte(nil), b...))
		var r upnpRoot
		readXML(b, &r)
		for _, d := range c {
			for _, n := range d.Names {
				if len([]rune(n)) > 48 || strings.ContainsAny(n, "\n\r\x00") {
					t.Fatalf("%q", n)
				}
			}
		}
	})
}

func TestNear(t *testing.T) {
	ip := netip.MustParseAddr("192.168.1.9")
	for s, want := range map[string]bool{"http://192.168.1.9:80/d.xml": true, "http://192.168.1.1/d.xml": false, "https://192.168.1.9/": false, "http://evil.example/": false, "file:///c:/x": false, "http://a:b@192.168.1.9/": false, "http://127.0.0.1:47811/": false} {
		if _, ok := near(s, ip); ok != want {
			t.Errorf("%s: %v", s, ok)
		}
	}
}

// A whole pretend network on this machine: one address that plays router, TV and Bonjour at once.
func TestAskAroundForReal(t *testing.T) {
	me := netip.MustParseAddr("127.0.0.1")
	asked := []string{}
	var mu sync.Mutex
	mux := http.NewServeMux()
	mux.HandleFunc("/desc.xml", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `<?xml version="1.0"?><root xmlns="urn:schemas-upnp-org:device-1-0"><device><deviceType>urn:schemas-upnp-org:device:InternetGatewayDevice:1</deviceType><friendlyName>My router</friendlyName><manufacturer>Maker</manufacturer><modelName>AX1</modelName>
<deviceList><device><deviceType>urn:schemas-upnp-org:device:WANDevice:1</deviceType><serviceList><service><serviceType>urn:schemas-upnp-org:service:WANCommonInterfaceConfig:1</serviceType><controlURL>/ctl/c</controlURL></service></serviceList>
<deviceList><device><serviceList><service><serviceType>urn:schemas-upnp-org:service:WANIPConnection:1</serviceType><controlURL>/ctl/ip</controlURL></service></serviceList></device></deviceList></device></deviceList></device></root>`)
	})
	mux.HandleFunc("/ctl/", func(w http.ResponseWriter, r *http.Request) {
		b := make([]byte, 4096)
		n, _ := r.Body.Read(b)
		_, act, _ := strings.Cut(strings.Trim(r.Header.Get("SOAPAction"), `"`), "#")
		mu.Lock()
		asked = append(asked, act)
		mu.Unlock()
		x := func(s string) {
			fmt.Fprintf(w, `<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body><u:%sResponse xmlns:u="x">%s</u:%sResponse></s:Body></s:Envelope>`, act, s, act)
		}
		switch act {
		case "GetStatusInfo":
			x("<NewConnectionStatus>Connected</NewConnectionStatus><NewUptime>3600</NewUptime>")
		case "GetExternalIPAddress":
			x("<NewExternalIPAddress>100.72.1.2</NewExternalIPAddress>")
		case "GetGenericPortMappingEntry":
			if !strings.Contains(string(b[:n]), "Index>0<") {
				w.WriteHeader(500)
				return
			}
			x("<NewProtocol>UDP</NewProtocol><NewExternalPort>9308</NewExternalPort><NewInternalClient>192.168.1.22</NewInternalClient><NewInternalPort>9308</NewInternalPort><NewEnabled>1</NewEnabled><NewPortMappingDescription>Remote &lt;play&gt;</NewPortMappingDescription>")
		case "GetCommonLinkProperties":
			x("<NewLayer1DownstreamMaxBitRate>500000000</NewLayer1DownstreamMaxBitRate><NewLayer1UpstreamMaxBitRate>50000000</NewLayer1UpstreamMaxBitRate><NewPhysicalLinkStatus>Up</NewPhysicalLinkStatus>")
		case "GetTotalBytesReceived":
			x("<NewTotalBytesReceived>123456</NewTotalBytesReceived>")
		case "GetTotalBytesSent":
			x("<NewTotalBytesSent>654</NewTotalBytesSent>")
		default:
			w.WriteHeader(500)
		}
	})
	web := httptest.NewServer(mux)
	defer web.Close()
	u, _ := url.Parse(web.URL)
	say := func(_ *NetLink, msgs []msg, _ time.Duration, got func(netip.AddrPort, []byte)) error {
		for _, m := range msgs {
			switch m.to.Port() {
			case 1900:
				got(netip.AddrPortFrom(me, 49000), []byte("HTTP/1.1 200 OK\r\nCACHE-CONTROL: max-age=1800\r\nLOCATION: http://"+net.JoinHostPort("127.0.0.1", u.Port())+"/desc.xml\r\nST: upnp:rootdevice\r\n\r\n"))
				got(netip.AddrPortFrom(netip.MustParseAddr("8.8.8.8"), 1900), []byte("HTTP/1.1 200 OK\r\nLOCATION: http://8.8.8.8/x\r\n\r\n"))
			case 5353:
				got(netip.AddrPortFrom(me, 5353), reply(rec{name: "x._googlecast._tcp.local", typ: dnsTXT, txt: []string{"fn=Kitchen display", "md=Google Nest Hub"}}))
			}
		}
		return nil
	}
	l := &NetLink{Me: me, Net: netip.MustParsePrefix("127.0.0.0/8"), Router: me, RMAC: rmac}
	got := askAround(context.Background(), say, l, []netip.Addr{me})
	if d := got[me]; d == nil || d.Names["upnp"] != "My router" || d.Names["cast"] != "Kitchen display" || d.Model != "Google Nest Hub" || len(got) != 1 {
		t.Fatalf("%+v", got)
	}
	g := &gateFinder{}
	for i := 0; i < 2; i++ {
		v, err := g.read(context.Background(), say, l)
		if err != nil {
			t.Fatal(err)
		}
		if v.Online != "yes" || v.Uptime != 3600 || !v.Behind || v.MaxDown != 5e8 || v.Down != 123456 || !v.PortsOK || len(v.Ports) != 1 || v.Ports[0].What != "Remote <play>" || v.Model != "Maker AX1" {
			t.Fatalf("%+v", v)
		}
	}
	for _, a := range asked {
		if !strings.HasPrefix(a, "Get") {
			t.Fatalf("asked the router to %s", a)
		}
	}
}

func TestMakers(t *testing.T) {
	for m, want := range map[string]string{nmac: "Synology", emac: "Espressif", rmac: "TP-Link", pmac: "", "ffff": ""} {
		if got := chipMaker(m); !strings.EqualFold(got, want) {
			t.Errorf("%s: %q, want %q", m, got, want)
		}
	}
}

func TestKinds(t *testing.T) {
	for _, x := range []struct{ name, model, mac, want string }{
		{"Annas-iPhone", "", pmac, "phone"}, {"Galaxy-S24", "", pmac, "phone"}, {"SM-X710", "", pmac, "tablet"}, {"Apple-Watch", "", pmac, "watch"}, {"", "AppleTV14,1", "", "tv"}, {"", "AudioAccessory6,1", "", "speaker"},
		{"", "Mac14,2", "", "laptop"}, {"DESKTOP-8F2KQ", "", "", "pc"}, {"ESP-3F2A1C", "", "", "home"}, {"HPB1C2D3", "", "", "printer"}, {"Bravia-4K", "", "", "tv"}, {"XboxOne", "", "", "console"}, {"", "", "d83add000001", ""},
		{"Roborock-S8", "", "", "home"}, {"Deco-X50", "", "", "wifi"}, {"", "Tapo P110", "", "home"}, {"", "Tapo C200", "", "camera"}, {"", "", "3c22fb000001", ""}, {"android-9f31", "", pmac, "phone"}, {"", "", "001788000001", "home"}, {"Nest-Audio", "", "", "speaker"},
	} {
		d := &NetDev{MAC: x.mac, Clue: Clue{Names: names("dns", x.name), Model: x.model}}
		if got := d.kind(nil); got != x.want {
			t.Errorf("%q %q %s: %q, want %q", x.name, x.model, x.mac, got, x.want)
		}
	}
	if d := (&NetDev{MAC: "3c22fb000001"}); !d.personal() {
		t.Error("an unnamed Apple device could be a phone, so it counts as personal")
	}
}

func TestSlowComparedToItself(t *testing.T) {
	now := time.Now().UnixMilli()
	d := &NetDev{MAC: "ec71db000032", Up: true, Seen: now, Pings: 5, Known: true, Clue: Clue{Names: names("dns", "Hallway-camera")}}
	for i := 0; i < 300; i++ {
		d.Slots = append(d.Slots, NetSlot{int32(now/slotMs) - 300 + int32(i), 45, 45, 110, 40})
	}
	l := &devLive{}
	for i := 0; i < 60; i++ {
		l.rec = append(l.rec, probe{now - int64(i)*1000, 210})
	}
	if v := d.judge(now, l, 0, nil); v.State != "look" || v.Say != "Slow to answer: 210 ms, usually 11 ms" {
		t.Fatalf("%+v", v)
	}
	if v := d.judge(now, l, .2, nil); v.State != "ok" {
		t.Fatalf("blamed the camera while the router was struggling: %+v", v)
	}
}

func TestDoesNotAccuseItself(t *testing.T) {
	f := flags.NewFlagger()
	f.Online(1, &model.AppInfo{ID: "a", Name: "LookyLook", Path: flags.OwnPath, Signed: 2}, "")
	if len(f.List()) != 0 {
		t.Fatal("LookyLook warned about its own look around")
	}
	f.Online(1, &model.AppInfo{ID: "b", Name: "LookyLook", Path: `C:\Users\me\Downloads\LookyLook.exe`, Signed: 2}, "")
	if len(f.List()) != 1 {
		t.Fatal("a stranger using its name got a free pass")
	}
}

func TestMovedIsNotGone(t *testing.T) {
	r := newRig(t)
	r.run(time.Second)
	r.Do("on", "", "", 0)
	r.run(3 * time.Minute)
	r.f.set("192.168.1.10", nil)
	r.f.set("192.168.1.90", &fakeDev{nmac, .8, nil})
	r.run(2 * time.Minute)
	if d := r.dev(nmac); !d.Up || d.IP != "192.168.1.90" || len(d.Log) != 0 {
		t.Fatalf("up %v at %s, log %v", d.Up, d.IP, d.Log)
	}
}

func TestCutOffWithoutPingReadings(t *testing.T) {
	r := newRig(t)
	r.run(time.Second)
	r.Do("on", "", "", 0)
	r.run(3 * time.Minute)
	r.f.set("192.168.1.1", nil)
	r.f.set("192.168.1.10", nil)
	r.run(5 * time.Minute)
	if d := r.dev(nmac); !d.Up {
		t.Fatal("blamed a device while the router was out of reach as well")
	}
	// The router is back and the device isn't: now it's the device.
	r.f.set("192.168.1.1", &fakeDev{rmac, 1, nil})
	r.run(3 * time.Minute)
	if d := r.dev(nmac); d.Up {
		t.Fatal("never noticed it was gone")
	}
}
