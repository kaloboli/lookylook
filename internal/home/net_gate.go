package home

import (
	"bufio"
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"lookylook/internal/model"
)

// What routers and media devices tell anyone on the network through UPnP.
// LookyLook only reads. It never adds, changes or removes anything there.

type Port struct {
	Proto string `json:"proto"`
	Out   int    `json:"out"` // port on the internet side
	To    string `json:"to"`
	In    int    `json:"in"`
	What  string `json:"what,omitempty"`
}

type Gate struct {
	T       int64   `json:"t"`
	Model   string  `json:"model,omitempty"`
	Up      uint64  `json:"up"` // bytes since the router started
	Down    uint64  `json:"down"`
	Online  string  `json:"online,omitempty"` // yes, no
	Uptime  int64   `json:"uptime,omitempty"` // seconds the internet has been up
	MaxDown int64   `json:"maxDown,omitempty"`
	MaxUp   int64   `json:"maxUp,omitempty"`
	Behind  bool    `json:"behind,omitempty"` // another router, or the provider, sits in front of it
	Ports   []Port  `json:"ports"`
	PortsOK bool    `json:"portsOK"`
	Rated   bool    `json:"rated,omitempty"`
	InRate  float64 `json:"inRate,omitempty"`
	OutRate float64 `json:"outRate,omitempty"`
}

type msg struct {
	to netip.AddrPort
	b  []byte
}

// A sayer sends every message from one ordinary port and hands over whatever
// comes back until the wait is over.
type sayer func(l *NetLink, msgs []msg, wait time.Duration, got func(from netip.AddrPort, b []byte)) error

// webReader fetches the pages that devices point to. It goes to addresses on
// the home network only, follows no redirects and reads no more than it needs.
var webReader = &http.Client{Timeout: 4 * time.Second,
	Transport:     &http.Transport{Proxy: nil, DisableKeepAlives: true, DialContext: (&net.Dialer{Timeout: 2 * time.Second}).DialContext, ResponseHeaderTimeout: 3 * time.Second},
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

// near checks that an address a device gave really is that same device.
func near(raw string, from netip.Addr) (*url.URL, bool) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "http" || u.User != nil {
		return nil, false
	}
	ip, err := netip.ParseAddr(u.Hostname())
	return u, err == nil && ip == from
}

func fetch(c context.Context, u *url.URL, action, body string) ([]byte, error) {
	how, rd := "GET", io.Reader(nil)
	if action != "" {
		how, rd = "POST", strings.NewReader(body)
	}
	rq, err := http.NewRequestWithContext(c, how, u.String(), rd)
	if err != nil {
		return nil, err
	}
	rq.Header.Set("User-Agent", "LookyLook/"+model.Version+" UPnP/1.1")
	if action != "" {
		rq.Header.Set("Content-Type", `text/xml; charset="utf-8"`)
		rq.Header.Set("SOAPAction", `"`+action+`"`)
	}
	rs, err := webReader.Do(rq)
	if err != nil {
		return nil, err
	}
	defer rs.Body.Close()
	b, err := io.ReadAll(io.LimitReader(rs.Body, 256<<10))
	if rs.StatusCode != 200 && err == nil {
		err = errors.New(rs.Status)
	}
	return b, err
}

type upnpSvc struct {
	Type string `xml:"serviceType"`
	Ctl  string `xml:"controlURL"`
}
type upnpDev struct {
	Type  string    `xml:"deviceType"`
	Name  string    `xml:"friendlyName"`
	Maker string    `xml:"manufacturer"`
	Model string    `xml:"modelName"`
	Num   string    `xml:"modelNumber"`
	Svcs  []upnpSvc `xml:"serviceList>service"`
	Kids  []upnpDev `xml:"deviceList>device"`
}
type upnpRoot struct {
	Base string  `xml:"URLBase"`
	Dev  upnpDev `xml:"device"`
}

func readXML(b []byte, v any) error {
	d := xml.NewDecoder(bytes.NewReader(b))
	d.Strict = false
	d.CharsetReader = func(_ string, r io.Reader) (io.Reader, error) { return r, nil }
	return d.Decode(v)
}

func (d *upnpDev) all(depth int) []upnpSvc {
	out := slices.Clone(d.Svcs)
	if depth < 6 {
		for i := range d.Kids {
			out = append(out, d.Kids[i].all(depth+1)...)
		}
	}
	return out
}

const ssdpTo = "239.255.255.250:1900"

func ssdpAsk(st string) []byte {
	return []byte("M-SEARCH * HTTP/1.1\r\nHOST: " + ssdpTo + "\r\nMAN: \"ssdp:discover\"\r\nMX: 2\r\nST: " + st + "\r\n\r\n")
}

func ssdpLocation(b []byte) string {
	r, err := http.ReadResponse(bufio.NewReader(bytes.NewReader(append(bytes.TrimRight(b, "\r\n\x00"), "\r\n\r\n"...))), nil)
	if err != nil || r.StatusCode != 200 {
		return ""
	}
	r.Body.Close()
	return strings.TrimSpace(r.Header.Get("Location"))
}

var upnpKind = map[string]string{"InternetGatewayDevice": "wifi", "WLANAccessPointDevice": "wifi", "ZonePlayer": "speaker", "Printer": "printer", "MediaServer": "", "MediaRenderer": "", "dial": "tv", "DigitalSecurityCamera": "camera"}

// askAround puts the usual questions to the whole network once, and to each
// device by itself, and sorts the answers by who they're about.
func askAround(c context.Context, say sayer, l *NetLink, ips []netip.Addr) map[netip.Addr]*Clue {
	out := clues{}
	var mu sync.Mutex
	loc := map[string]netip.Addr{}
	mc := netip.MustParseAddrPort("224.0.0.251:5353")
	up := netip.MustParseAddrPort(ssdpTo)
	names := make([]string, len(askServices))
	for i, s := range askServices {
		names[i] = s + ".local"
	}
	half := len(names) / 2
	msgs := []msg{{mc, dnsAsk(0, dnsPTR, true, names[:half]...)}, {mc, dnsAsk(0, dnsPTR, true, names[half:]...)}, {up, ssdpAsk("upnp:rootdevice")}}
	for i, ip := range ips {
		msgs = append(msgs, msg{netip.AddrPortFrom(ip, 5353), dnsAsk(0, dnsPTR, true, reverse(ip))}, msg{netip.AddrPortFrom(ip, 137), netbiosAsk()}, msg{netip.AddrPortFrom(l.Router, 53), dnsAsk(uint16(i+1), dnsPTR, false, reverse(ip))})
	}
	msgs = append(msgs, msgs[:3]...) // once more, since nobody confirms a shout
	say(l, msgs, 4*time.Second, func(from netip.AddrPort, b []byte) {
		mu.Lock()
		defer mu.Unlock()
		ip := from.Addr().Unmap()
		if !l.Net.Contains(ip) {
			return
		}
		switch {
		case from.Port() == 5353:
			out.bonjour(ip, b)
		case from.Port() == 53 && ip == l.Router:
			out.routerNames(b)
		case from.Port() == 137:
			out.at(ip).call("netbios", netbiosName(b))
		case bytes.HasPrefix(b, []byte("HTTP/")):
			if s := ssdpLocation(b); s != "" && len(loc) < 80 {
				loc[s] = ip
			}
		}
	})
	var wg sync.WaitGroup
	gate := make(chan bool, 8)
	mu.Lock()
	for s, ip := range loc {
		u, ok := near(s, ip)
		if !ok {
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			gate <- true
			defer func() { <-gate }()
			b, err := fetch(c, u, "", "")
			var r upnpRoot
			if err != nil || readXML(b, &r) != nil {
				return
			}
			mu.Lock()
			defer mu.Unlock()
			d := out.at(ip)
			d.call("upnp", r.Dev.Name)
			if d.Maker == "" {
				d.Maker = tidyName(r.Dev.Maker, 34)
			}
			if d.Model == "" {
				d.Model = tidyName(r.Dev.Model, 48)
			}
			if p := strings.Split(r.Dev.Type, ":"); d.Kind == "" && len(p) > 3 {
				d.Kind = upnpKind[p[3]]
			}
		}()
	}
	mu.Unlock()
	wg.Wait()
	return out
}

// gateAt remembers where the router's status lives, so it isn't searched for each minute.
type gateFinder struct {
	mu     sync.Mutex
	router netip.Addr
	model  string
	wan    *url.URL
	wanT   string
	link   *url.URL
	linkT  string
}

func (g *gateFinder) find(c context.Context, say sayer, l *NetLink) error {
	var locs []string
	mc := netip.MustParseAddrPort(ssdpTo)
	q := []msg{{mc, ssdpAsk("urn:schemas-upnp-org:device:InternetGatewayDevice:1")}, {mc, ssdpAsk("urn:schemas-upnp-org:device:InternetGatewayDevice:2")}}
	q = append(q, msg{netip.AddrPortFrom(l.Router, 1900), q[0].b}, q[0])
	say(l, q, 3500*time.Millisecond, func(from netip.AddrPort, b []byte) {
		if s := ssdpLocation(b); s != "" && from.Addr().Unmap() == l.Router && !slices.Contains(locs, s) && len(locs) < 6 {
			locs = append(locs, s)
		}
	})
	for _, s := range locs {
		u, ok := near(s, l.Router)
		if !ok {
			continue
		}
		b, err := fetch(c, u, "", "")
		var r upnpRoot
		if err != nil || readXML(b, &r) != nil {
			continue
		}
		base := u
		if v, ok := near(strings.TrimSpace(r.Base), l.Router); ok {
			base = v
		}
		g.router, g.wan, g.link, g.model = l.Router, nil, nil, tidyName(strings.TrimSpace(r.Dev.Maker+" "+r.Dev.Model), 60)
		for _, v := range r.Dev.all(0) {
			t := v.Type
			x, err := base.Parse(strings.TrimSpace(v.Ctl))
			if err != nil {
				continue
			}
			if x, ok = near(x.String(), l.Router); !ok {
				continue
			}
			switch {
			case (strings.Contains(t, ":WANIPConnection:") || strings.Contains(t, ":WANPPPConnection:")) && g.wan == nil:
				g.wan, g.wanT = x, t
			case strings.Contains(t, ":WANCommonInterfaceConfig:") && g.link == nil:
				g.link, g.linkT = x, t
			}
		}
		if g.wan != nil || g.link != nil {
			return nil
		}
	}
	return errors.New("the router doesn't share its status")
}

// call runs one of the router's read-only questions and returns the answers by name.
func call(c context.Context, u *url.URL, svc, action, args string) (map[string]string, error) {
	body := `<?xml version="1.0"?><s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/" s:encodingStyle="http://schemas.xmlsoap.org/soap/encoding/"><s:Body><u:` + action + ` xmlns:u="` + svc + `">` + args + `</u:` + action + `></s:Body></s:Envelope>`
	b, err := fetch(c, u, svc+"#"+action, body)
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	d := xml.NewDecoder(bytes.NewReader(b))
	d.Strict = false
	d.CharsetReader = func(_ string, r io.Reader) (io.Reader, error) { return r, nil }
	name := ""
	for len(out) < 40 {
		t, err := d.Token()
		if err != nil {
			break
		}
		switch t := t.(type) {
		case xml.StartElement:
			name = t.Name.Local
		case xml.CharData:
			if name != "" {
				out[name] = strings.TrimSpace(out[name] + string(t))
			}
		case xml.EndElement:
			name = ""
		}
	}
	return out, nil
}

func (g *gateFinder) read(c context.Context, say sayer, l *NetLink) (*Gate, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.router != l.Router || g.wan == nil && g.link == nil {
		if err := g.find(c, say, l); err != nil {
			return nil, err
		}
	}
	o := &Gate{Model: g.model, Ports: []Port{}}
	num := func(s string) int64 { v, _ := strconv.ParseInt(s, 10, 64); return max(v, 0) }
	heard := false
	if g.wan != nil {
		if v, err := call(c, g.wan, g.wanT, "GetStatusInfo", ""); err == nil && v["NewConnectionStatus"] != "" {
			heard = true
			o.Online = "no"
			if v["NewConnectionStatus"] == "Connected" {
				o.Online, o.Uptime = "yes", num(v["NewUptime"])
				if o.Uptime > 20*365*86400 {
					o.Uptime = 0
				}
			}
		}
		if v, err := call(c, g.wan, g.wanT, "GetExternalIPAddress", ""); err == nil {
			if ip, err := netip.ParseAddr(v["NewExternalIPAddress"]); err == nil { // looked at, never kept
				o.Behind = ip.IsPrivate() || netip.MustParsePrefix("100.64.0.0/10").Contains(ip)
			}
		}
		for i := 0; i < 64; i++ {
			v, err := call(c, g.wan, g.wanT, "GetGenericPortMappingEntry", "<NewPortMappingIndex>"+strconv.Itoa(i)+"</NewPortMappingIndex>")
			if err != nil || v["NewInternalClient"] == "" {
				// Running past the end is how the list ends. Anything else means it isn't shared.
				o.PortsOK = heard && (i > 0 || err != nil && strings.HasPrefix(err.Error(), "500") || err == nil)
				break
			}
			if v["NewEnabled"] != "0" {
				o.Ports = append(o.Ports, Port{tidyName(v["NewProtocol"], 6), int(num(v["NewExternalPort"])), tidyName(v["NewInternalClient"], 40), int(num(v["NewInternalPort"])), tidyName(v["NewPortMappingDescription"], 60)})
			}
			o.PortsOK = true
		}
	}
	if g.link != nil {
		if v, err := call(c, g.link, g.linkT, "GetCommonLinkProperties", ""); err == nil {
			heard = true
			o.MaxDown, o.MaxUp = num(v["NewLayer1DownstreamMaxBitRate"]), num(v["NewLayer1UpstreamMaxBitRate"])
			if o.Online == "" {
				o.Online = map[string]string{"Up": "yes", "Down": "no"}[v["NewPhysicalLinkStatus"]]
			}
		}
		if v, err := call(c, g.link, g.linkT, "GetTotalBytesReceived", ""); err == nil {
			o.Down = uint64(num(v["NewTotalBytesReceived"]))
		}
		if v, err := call(c, g.link, g.linkT, "GetTotalBytesSent", ""); err == nil {
			o.Up = uint64(num(v["NewTotalBytesSent"]))
		}
	}
	if !heard {
		g.router = netip.Addr{}
		return nil, errors.New("the router doesn't share its status")
	}
	return o, nil
}
