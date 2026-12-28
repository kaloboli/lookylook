package app

import (
	"context"
	"hash/fnv"
	"math"
	"net/netip"
	"sync"
	"time"

	"lookylook/internal/decode"
	"lookylook/internal/hub"
	"lookylook/internal/model"
)

// demoNet is an invented home, so the page can be tried without a network.
// It answers the same questions a real one would.
type demoNet struct {
	mu    sync.Mutex
	start time.Time
	down  float64
	up    float64
	last  time.Time
}

type demoDev struct {
	ip    string
	mac   string
	clue  Clue
	ms    float64                // typical answer time, 0 when it ignores pings
	lose  float64                // share of pings it misses
	off   func(age float64) bool // away, by seconds since the demo began
	added bool                   // turns up only after the first look
}

func names(p ...string) map[string]string {
	m := map[string]string{}
	for i := 0; i+1 < len(p); i += 2 {
		m[p[i]] = p[i+1]
	}
	return m
}

var demoFound = true

const demoRouter = "9c05d6112233"

func demoDevs() []demoDev {
	gone := func(float64) bool { return true }
	return []demoDev{
		{"192.168.1.1", demoRouter, Clue{Names: names("upnp", "Demo router"), Model: "Demo AX6000"}, 1.1, 0, nil, false},
		{"192.168.1.10", "001132aa0110", Clue{Names: names("mdns", "DiskStation"), Model: "DS923+", Does: []string{"_smb._tcp", "_adisk._tcp"}}, .7, 0, gone, false},
		{"192.168.1.20", "f0f6c1aa0120", Clue{Names: names("upnp", "Living room Sonos"), Model: "Sonos Era 300", Kind: "speaker"}, 3.1, .005, nil, false},
		{"192.168.1.21", "a438ccaa0121", Clue{Names: names("dns", "Nintendo-Switch")}, 9, 0, func(a float64) bool { return true }, false},
		{"192.168.1.22", "a8e3eeaa0122", Clue{Names: names("dns", "PS5-Living")}, 2.2, 0, nil, false},
		{"192.168.1.23", "ccf411aa0123", Clue{Names: names("cast", "Bedroom TV"), Model: "Chromecast with Google TV", Does: []string{"_googlecast._tcp"}}, 14, .17, nil, false},
		{"192.168.1.30", "ecb5faaa0130", Clue{Names: names("service", "Hue Bridge"), Model: "Hue Bridge", Kind: "home"}, 1.4, 0, nil, false},
		{"192.168.1.31", "b8d61aaa0131", Clue{Names: names("dns", "shellyplug-kitchen")}, 38, .01, nil, false},
		{"192.168.1.32", "ec71dbaa0132", Clue{Names: names("dns", "Hallway-camera"), Model: "E1 Pro"}, 210, .01, nil, false},
		{"192.168.1.40", "b42200aa0140", Clue{Names: names("service", "Brother HL-L2350DW"), Model: "Brother HL-L2350DW", Does: []string{"_ipp._tcp"}}, 6, 0, nil, false},
		{"192.168.1.50", "4a11c2aa0150", Clue{Names: names("mdns", "Demos-iPhone"), Model: "iPhone17,1"}, 55, .2, nil, false},
		{"192.168.1.51", "d6720baa0151", Clue{Names: names("mdns", "Demos-iPad")}, 60, .2, gone, false},
		{"192.168.1.52", "3c22fbaa0152", Clue{Names: names("mdns", "MacBook-Air"), Model: "Mac15,12"}, 7, .02, nil, false},
		{"192.168.1.77", "18fe34aa0177", Clue{}, 61, .01, nil, true},
	}
}

func (n *demoNet) at(ip netip.Addr) *demoDev {
	for _, d := range demoDevs() {
		age := time.Since(n.start).Seconds()
		if d.ip == ip.String() && (d.off == nil || !d.off(age)) && (!d.added || age > 1) {
			return &d
		}
	}
	return nil
}

func (n *demoNet) Link() (*NetLink, error) {
	me := netip.MustParseAddr("192.168.1.5")
	return &NetLink{Name: "Ethernet", Speed: 2_500_000_000, Me: me, Net: netip.PrefixFrom(me, 24), MAC: "047c16aa0105", Router: netip.MustParseAddr("192.168.1.1"), RMAC: demoRouter, index: 1}, nil
}

func (n *demoNet) Known() map[netip.Addr]string {
	out := map[netip.Addr]string{}
	for _, d := range demoDevs() {
		ip := netip.MustParseAddr(d.ip)
		if n.at(ip) != nil {
			out[ip] = d.mac
		}
	}
	return out
}

func (n *demoNet) Arp(_ *NetLink, ip netip.Addr) string {
	time.Sleep(12 * time.Millisecond)
	if d := n.at(ip); d != nil {
		return d.mac
	}
	return ""
}

func wobble(s string, i int64) float64 {
	h := fnv.New64a()
	h.Write([]byte(s))
	var b [8]byte
	decode.Le.PutUint64(b[:], uint64(i))
	h.Write(b[:])
	x := h.Sum64()
	x ^= x >> 31
	return float64(x*0x9E3779B97F4A7C15>>11) / (1 << 53)
}

func (n *demoNet) Ping(ip netip.Addr) float32 {
	d := n.at(ip)
	t := time.Now().UnixNano()
	if d == nil || d.ms == 0 || wobble(d.mac, t) < d.lose {
		return -1
	}
	return float32(d.ms * (.7 + math.Pow(wobble(d.ip, t), 4)*3))
}

func (n *demoNet) Clues(_ context.Context, _ *NetLink, ips []netip.Addr) map[netip.Addr]*Clue {
	time.Sleep(time.Second)
	out := map[netip.Addr]*Clue{}
	for _, ip := range ips {
		if d := n.at(ip); d != nil {
			c := d.clue
			out[ip] = &c
		}
	}
	return out
}

func (n *demoNet) Gate(context.Context, *NetLink) (*Gate, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	now := time.Now()
	if n.last.IsZero() {
		n.last, n.down, n.up = now, 8.1e11, 6.2e10
	}
	s := now.Sub(n.last).Seconds()
	n.last = now
	n.down += s * (6.4e6 + 2e6*wobble("d", now.Unix()))
	n.up += s * (3e5 + 1e5*wobble("u", now.Unix()))
	return &Gate{Model: "Demo AX6000", Online: "yes", Uptime: 12*86400 + 5*3600, MaxDown: 1e9, MaxUp: 1e8, Down: uint64(n.down), Up: uint64(n.up), PortsOK: true,
		Ports: []Port{{"UDP", 9308, "192.168.1.22", 9308, "PS5 remote play"}, {"TCP", 5001, "192.168.1.10", 5001, "NAS web page"}}}, nil
}

// demoHome fills in a week of memories.
func demoHome(h *hub.Hub, on bool) *HomeNet {
	io := &demoNet{start: time.Now()}
	n := NewHomeNet(h, io)
	if !on || len(n.homes) > 0 {
		return n
	}
	now := time.Now().UnixMilli()
	home := &NetHome{RMACs: []string{demoRouter}, On: true, Learned: now - 9*86400_000, Last: now - 200_000, Devs: map[string]*NetDev{}, Ports: map[string]int64{}, PortsAt: now - 3600_000}
	for i, d := range demoDevs() {
		if d.added {
			continue
		}
		v := &NetDev{ID: model.HashID("dev|" + d.mac), MAC: d.mac, IP: d.ip, Clue: d.clue, First: now - 9*86400_000, Seen: now - 30_000, Since: now - int64(3+i)*86400_000, Up: true, Known: true, Pings: 900}
		v.Clue.T = now - 3600_000
		if d.off != nil {
			v.Up, v.Seen = false, now-int64(d.off2(i))
			v.Since = v.Seen
		}
		if !v.personal() {
			slot := int32(now / slotMs)
			for s := slot - 671; s <= slot; s++ {
				t := int64(s) * slotMs
				hr := time.UnixMilli(t).Hour()
				if hr < 7 && d.ip != "192.168.1.99" { // the PC itself was off
					continue
				}
				b := NetSlot{s, 45, 0, 0, 0}
				switch {
				case t > v.Seen:
				case d.ip == "192.168.1.22" && (hr < 18 || wobble("ps5", t/86400_000) < .3):
				case d.ip == "192.168.1.21" && hr < 19:
				default:
					b[2] = 45 - int32(45*d.lose*2*wobble(d.mac, t))
					ms := d.ms * (.85 + .5*wobble(d.ip, t))
					if d.ip == "192.168.1.32" && t < now-5*3600_000 {
						ms = 11 * (.85 + .5*wobble(d.ip, t))
					}
					b[3], b[4] = int32(ms*10), int32(ms*(2+3*wobble(d.ip, t+1)))
				}
				v.Slots = append(v.Slots, b)
			}
			l := n.liveOf(v.ID)
			for k := 0; k < 90 && v.Up; k++ {
				ms := float32(d.ms * (.7 + math.Pow(wobble(d.ip, int64(k)), 4)*3))
				if wobble(d.mac, int64(k)) < d.lose {
					ms = -1
				}
				l.rec = append(l.rec, probe{now - int64(90-k)*20_000, ms})
			}
			if d.ip == "192.168.1.10" {
				v.Log = []int64{-(now - 6*86400_000), now - 6*86400_000 + 540_000, -v.Seen}
			}
		}
		home.Devs[v.ID] = v
	}
	home.Ports["TCP 5001 192.168.1.10 5001"] = now
	n.homes = []*NetHome{home}
	return n
}

func (d *demoDev) off2(i int) int64 {
	switch d.ip {
	case "192.168.1.10":
		return 23 * 60_000
	case "192.168.1.21":
		return 15 * 3600_000
	}
	return 3 * 3600_000
}
