package home

import (
	"encoding/binary"
	"errors"
	"net/netip"
	"strings"
	"unicode"
)

// The small languages devices use to say who they are: DNS, its multicast
// cousin (Bonjour), and the old Windows names. Everything in here reads bytes
// from strangers, so every length is checked.

var be = binary.BigEndian

const (
	dnsA   = 1
	dnsPTR = 12
	dnsTXT = 16
	dnsSRV = 33
)

type rec struct {
	name string
	typ  uint16
	text string   // PTR and SRV target
	txt  []string // TXT
	ip   netip.Addr
}

// dnsAsk writes a query for one or more names. The top bit of the class asks
// for a direct answer instead of one to the whole network.
func dnsAsk(id uint16, typ uint16, direct bool, names ...string) []byte {
	b := make([]byte, 12, 64)
	be.PutUint16(b, id)
	if id != 0 {
		b[2] = 1 // please look it up
	}
	be.PutUint16(b[4:], uint16(len(names)))
	for _, n := range names {
		for _, l := range strings.Split(strings.TrimSuffix(n, "."), ".") {
			if len(l) > 63 {
				l = l[:63]
			}
			b = append(append(b, byte(len(l))), l...)
		}
		b = append(b, 0)
		b = be.AppendUint16(b, typ)
		c := uint16(1)
		if direct {
			c |= 0x8000
		}
		b = be.AppendUint16(b, c)
	}
	return b
}

var errDNS = errors.New("not a DNS message")

// dnsName reads a name, following compression pointers but never forever.
func dnsName(b []byte, at int) (string, int, error) {
	var sb strings.Builder
	end, hops := -1, 0
	for {
		if at >= len(b) {
			return "", 0, errDNS
		}
		n := int(b[at])
		switch {
		case n == 0:
			if end < 0 {
				end = at + 1
			}
			return strings.TrimSuffix(sb.String(), "."), end, nil
		case n&0xc0 == 0xc0:
			if at+1 >= len(b) || hops > 20 {
				return "", 0, errDNS
			}
			if end < 0 {
				end = at + 2
			}
			at, hops = (n&0x3f)<<8|int(b[at+1]), hops+1
		case n&0xc0 != 0 || at+1+n > len(b) || sb.Len() > 300:
			return "", 0, errDNS
		default:
			// A dot inside a label ("Mr. Smith's TV") must not look like a separator.
			sb.WriteString(strings.ReplaceAll(string(b[at+1:at+1+n]), ".", "\x01"))
			sb.WriteByte('.')
			at += 1 + n
		}
	}
}

func dnsRead(b []byte) ([]rec, error) {
	if len(b) < 12 || b[2]&0x80 == 0 {
		return nil, errDNS
	}
	at := 12
	for i := 0; i < int(be.Uint16(b[4:])); i++ {
		_, e, err := dnsName(b, at)
		if err != nil || e+4 > len(b) {
			return nil, errDNS
		}
		at = e + 4
	}
	n := int(be.Uint16(b[6:])) + int(be.Uint16(b[8:])) + int(be.Uint16(b[10:]))
	var out []rec
	for i := 0; i < n && i < 500; i++ {
		name, e, err := dnsName(b, at)
		if err != nil || e+10 > len(b) {
			break
		}
		typ, size := be.Uint16(b[e:]), int(be.Uint16(b[e+8:]))
		at = e + 10
		if at+size > len(b) {
			break
		}
		d := b[at : at+size]
		r := rec{name: name, typ: typ}
		switch typ {
		case dnsA:
			if size == 4 {
				r.ip = netip.AddrFrom4([4]byte(d))
			}
		case dnsPTR:
			r.text, _, err = dnsName(b, at)
		case dnsSRV:
			if size > 6 {
				r.text, _, err = dnsName(b, at+6)
			}
		case dnsTXT:
			for len(d) > 0 && int(d[0]) < len(d) {
				if d[0] > 0 {
					r.txt = append(r.txt, string(d[1:1+int(d[0])]))
				}
				d = d[1+int(d[0]):]
			}
		}
		at += size
		if err == nil {
			out = append(out, r)
		}
	}
	return out, nil
}

func reverse(ip netip.Addr) string {
	a := ip.As4()
	n := func(b byte) string { return string(append([]byte(nil), itoa(b)...)) }
	return n(a[3]) + "." + n(a[2]) + "." + n(a[1]) + "." + n(a[0]) + ".in-addr.arpa"
}

func itoa(b byte) string {
	if b >= 100 {
		return string([]byte{'0' + b/100, '0' + b/10%10, '0' + b%10})
	}
	if b >= 10 {
		return string([]byte{'0' + b/10, '0' + b%10})
	}
	return string([]byte{'0' + b})
}

// tidyName makes a name from the network safe and short enough to show.
func tidyName(s string, most int) string {
	s = strings.ToValidUTF8(strings.ReplaceAll(s, "\x01", "."), "")
	s = strings.Map(func(r rune) rune {
		if r < 32 || r == 127 || unicode.Is(unicode.Cf, r) || unicode.Is(unicode.Zl, r) || unicode.Is(unicode.Zp, r) {
			return ' '
		}
		return r
	}, s)
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > most {
		s = strings.TrimSpace(string(r[:most-1])) + "…"
	}
	return s
}

var bareIP = func(s string) bool { _, err := netip.ParseAddr(strings.ReplaceAll(s, "-", ".")); return err == nil }

func hostOf(s string) string {
	h, _, _ := strings.Cut(s, ".")
	h = tidyName(h, 48)
	if bareIP(h) || len(h) < 2 {
		return ""
	}
	return h
}

type clues map[netip.Addr]*Clue

func (c clues) at(ip netip.Addr) *Clue {
	o := c[ip]
	if o == nil {
		o = &Clue{Names: map[string]string{}}
		c[ip] = o
	}
	return o
}

func (c *Clue) call(from, name string) {
	if name = tidyName(name, 48); name != "" && c.Names[from] == "" {
		c.Names[from] = name
	}
}

// Bonjour: what each service calls the device it runs on.
var askServices = []string{
	"_airplay._tcp", "_raop._tcp", "_googlecast._tcp", "_androidtvremote2._tcp", "_companion-link._tcp", "_device-info._tcp", "_hap._tcp", "_matter._tcp",
	"_hue._tcp", "_sonos._tcp", "_spotify-connect._tcp", "_ipp._tcp", "_printer._tcp", "_pdl-datastream._tcp", "_smb._tcp", "_adisk._tcp", "_workstation._tcp", "_ssh._tcp",
	"_amzn-wplay._tcp", "_shelly._tcp", "_esphomelib._tcp", "_wled._tcp", "_home-assistant._tcp", "_nvstream._tcp", "_axis-video._tcp", "_rtsp._tcp", "_miio._udp", "_http._tcp",
}

// HomeKit accessories say what they are with a number.
var hapKind = map[string]string{"2": "home", "5": "home", "7": "home", "8": "home", "9": "home", "17": "camera", "18": "camera", "26": "speaker", "31": "tv", "32": "wifi", "33": "wifi"}

func (c clues) bonjour(from netip.Addr, b []byte) {
	rs, err := dnsRead(b)
	if err != nil {
		return
	}
	ips, host := map[string]netip.Addr{}, map[string]string{}
	for _, r := range rs {
		switch r.typ {
		case dnsA:
			if r.ip.IsPrivate() || r.ip.IsLoopback() {
				ips[strings.ToLower(r.name)] = r.ip
			}
		case dnsSRV:
			host[strings.ToLower(r.name)] = r.text
		}
	}
	// A box can answer on behalf of one that sleeps, so go by the address it names.
	who := func(inst string) netip.Addr {
		if h := host[strings.ToLower(inst)]; h != "" {
			if ip, ok := ips[strings.ToLower(h)]; ok {
				return ip
			}
		}
		return from
	}
	for _, r := range rs {
		inst, svc := splitInst(r.name)
		switch r.typ {
		case dnsPTR:
			if strings.HasSuffix(r.name, ".in-addr.arpa") {
				p := strings.Split(strings.TrimSuffix(r.name, ".in-addr.arpa"), ".")
				if len(p) == 4 {
					if ip, err := netip.ParseAddr(p[3] + "." + p[2] + "." + p[1] + "." + p[0]); err == nil {
						c.at(ip).call("mdns", hostOf(r.text))
					}
				}
				continue
			}
			i, s := splitInst(r.text)
			if s == "" {
				continue
			}
			d := c.at(who(r.text))
			if !contains(d.Does, s) && len(d.Does) < 24 {
				d.Does = append(d.Does, s)
			}
			switch s {
			case "_airplay._tcp":
				d.call("airplay", i)
			case "_raop._tcp":
				if _, n, ok := strings.Cut(i, "@"); ok {
					d.call("airplay", n)
				}
			case "_ipp._tcp", "_printer._tcp", "_pdl-datastream._tcp", "_hap._tcp", "_hue._tcp", "_home-assistant._tcp", "_companion-link._tcp", "_smb._tcp":
				d.call("service", i)
			}
		case dnsSRV:
			c.at(who(r.name)).call("mdns", hostOf(r.text))
		case dnsTXT:
			if svc == "" {
				continue
			}
			d := c.at(who(r.name))
			for _, kv := range r.txt {
				k, v, _ := strings.Cut(kv, "=")
				v = tidyName(v, 60)
				switch k = strings.ToLower(k); {
				case v == "":
				case svc == "_googlecast._tcp" && k == "fn":
					d.call("cast", v)
				case svc == "_googlecast._tcp" && k == "md":
					d.Model = v
				case (svc == "_airplay._tcp" || svc == "_device-info._tcp" || svc == "_raop._tcp" || svc == "_companion-link._tcp") && (k == "model" || k == "am" || k == "rpmd") && d.Model == "":
					d.Model = v
				case (k == "ty" || k == "md") && d.Model == "" && svc != "_device-info._tcp":
					d.Model = v
				case k == "ci" && svc == "_hap._tcp" && d.Kind == "":
					d.Kind = hapKind[v]
				case (k == "usb_mfg" || k == "manufacturer") && d.Maker == "":
					d.Maker = v
				}
			}
		}
		_ = inst
	}
}

func contains(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

// splitInst takes "Living room._airplay._tcp.local" apart.
func splitInst(s string) (inst, svc string) {
	s = strings.TrimSuffix(s, ".local")
	p := strings.Split(s, ".")
	if n := len(p); n >= 3 && (p[n-1] == "_tcp" || p[n-1] == "_udp") && strings.HasPrefix(p[n-2], "_") {
		return strings.ReplaceAll(strings.Join(p[:n-2], "."), "\x01", "."), strings.ToLower(p[n-2] + "." + p[n-1])
	}
	return "", ""
}

// The router's own list of names, asked like any other name lookup.
func (c clues) routerNames(b []byte) {
	rs, err := dnsRead(b)
	if err != nil {
		return
	}
	for _, r := range rs {
		if r.typ != dnsPTR || !strings.HasSuffix(r.name, ".in-addr.arpa") {
			continue
		}
		p := strings.Split(strings.TrimSuffix(r.name, ".in-addr.arpa"), ".")
		if len(p) != 4 {
			continue
		}
		if ip, err := netip.ParseAddr(p[3] + "." + p[2] + "." + p[1] + "." + p[0]); err == nil {
			c.at(ip).call("dns", hostOf(r.text))
		}
	}
}

// netbiosAsk is the question behind "nbtstat -A": which names do you have?
func netbiosAsk() []byte {
	b := make([]byte, 12, 50)
	be.PutUint16(b, 0x4242)
	b[5] = 1
	b = append(b, 32, 'C', 'K')
	for i := 0; i < 30; i++ {
		b = append(b, 'A')
	}
	return append(b, 0, 0, 0x21, 0, 1)
}

func netbiosName(b []byte) string {
	if len(b) < 57 || b[2]&0x80 == 0 || be.Uint16(b[6:]) == 0 {
		return ""
	}
	_, e, err := dnsName(b, 12)
	if err != nil || e+11 > len(b) || be.Uint16(b[e:]) != 0x21 {
		return ""
	}
	at := e + 11
	for i := 0; i < int(b[e+10]) && at+18 <= len(b); i, at = i+1, at+18 {
		if group := b[at+16]&0x80 != 0; b[at+15] == 0 && !group {
			return tidyName(strings.TrimRight(string(b[at:at+15]), " \x00"), 20)
		}
	}
	return ""
}

// RouterInfo is what LookyLook knows about the router, or was told.
type RouterInfo struct {
	Maker string `json:"maker"`
	Model string `json:"model"`
	IP    string `json:"ip,omitempty"`
	Told  bool   `json:"told,omitempty"`  // the user said so
	Known bool   `json:"known,omitempty"` // its menus are known
}

func (r RouterInfo) Name() string {
	if r.Model == "" && r.Maker != "" {
		return "your " + r.Maker + " router"
	}
	if s := strings.TrimSpace(r.Maker + " " + strings.TrimSpace(strings.TrimPrefix(r.Model, r.Maker))); s != "" {
		return s
	}
	return "your router"
}
