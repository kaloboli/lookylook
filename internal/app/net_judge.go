package app

import (
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"

	"lookylook/internal/detect"
	"lookylook/internal/model"
)

// What a device is, and how it's doing, in words.

var kindWord = map[string]string{
	"router": "router", "wifi": "network box", "pc": "computer", "laptop": "laptop", "phone": "phone", "tablet": "tablet", "watch": "watch",
	"tv": "TV or streaming box", "speaker": "speaker", "printer": "printer", "console": "games console", "camera": "camera", "nas": "network drive", "home": "smart home device",
}

func article(s string) string {
	if s != "" && strings.ContainsRune("aeiou", rune(strings.ToLower(s)[0])) {
		return "an " + s
	}
	return "a " + s
}

type tellRule struct {
	kind string
	re   *regexp.Regexp
}

func tells(p ...string) (out []tellRule) {
	for i := 0; i < len(p); i += 2 {
		out = append(out, tellRule{p[i], regexp.MustCompile(`(?i)` + p[i+1])})
	}
	return
}

// Names and models give a kind away. The first match wins, so the narrow ones come first.
var byName = tells(
	"watch", `\bwatch\b|apple-?watch|galaxy-?watch|^watch\d`,
	"tablet", `\bi-?pad\b|ipad|\btablet\b|galaxy-?tab|\bsm-[tx]\d`,
	"phone", `iphone|\bpixel[- ]?\d|galaxy-?[sazm]\d|\bsm-[agsnf]\d|oneplus|redmi|\bpoco\b|\bphone\b|xperia|nothing-?phone|^android[-_]`,
	"laptop", `mac-?book|laptop|notebook|thinkpad|ideapad|zenbook|\bxps\b|surface-?(pro|laptop|go|book)|chromebook`,
	"camera", `\bcam(era)?\b|ipcam|doorbell|reolink|hikvision|dahua|\bipc-|tapo[_ -]?c\d|\bring-`,
	"home", `\bplug\b|\bbulb\b|\blamp\b|\blight|lightstrip|\bhue\b|shelly|tasmota|wled|esp[-_]?(32|8266|home|\w{6})|sonoff|tuya|nanoleaf|yeelink|roborock|roomba|vacuum|dreame|thermostat|\btado\b|netatmo|dyson|homey|home-?assistant|smartthings|switchbot|tapo[_ -]?[pl]\d|\bhs1\d\d|\bkasa\b|zigbee|air-?purifier|washer|dryer|dishwasher|fridge|oven|melcloud|aircon`,
	"speaker", `homepod|audioaccessory|sonos|echo(-|\b)|\balexa\b|google-?home|nest-?(mini|audio|hub)|home-?mini|soundbar|soundtouch|bluesound|denon|marantz|\bbose\b|wiim|onkyo|yamaha`,
	"tv", `apple-?tv|appletv|\btv\b|bravia|webos|chromecast|google-?tv|fire-?tv|aft[a-z]{1,3}\b|roku|shield|vizio|tizen|\bmibox|set-?top|\bstb\b|kodi`,
	"console", `play-?station|\bps[345]\b|xbox|nintendo|\bswitch\b|steam-?deck`,
	"printer", `printer|laserjet|officejet|deskjet|envy|pixma|ecotank|workforce|\bmfc-|\bdcp-|\bhl-|\bepson|brother|\bnpi[0-9a-f]{6}|\bhp[0-9a-f]{6}`,
	"nas", `diskstation|synology|qnap|\bnas\b|truenas|unraid|my-?cloud|readynas`,
	"wifi", `extender|repeater|\bmesh\b|\bdeco\b|\borbi\b|\beero\b|unifi|\buap\b|\bu6\b|access-?point|powerline|\bswitch-?\d|velop|google-?wifi`,
	"laptop", `^mac\d*,`,
	"pc", `^desktop-|^win-|\bpc\b|imac|mac-?(mini|studio|pro)|workstation|\bserver\b|raspberry|\bnuc\b|proxmox`,
)

// Makers that make one kind of thing only.
var byMaker = tells(
	"console", `^nintendo`,
	"home", `espressif|tuya|philips lighting|signify|shelly|allterco|broadlink|itead|meross|lifx|nanoleaf|netatmo|tado|philips hue|yeelink|irobot|roborock|dreame|smartthings|switchbot|woan|ecobee|dyson|homey|athom|silicon lab|telink|bouffalo|beken|midea|gree`,
	"speaker", `^sonos|^bose|denon|bluesound|lenbrook|libratone|harman`,
	"printer", `canon|epson|brother|kyocera|lexmark|xerox|ricoh`,
	"nas", `synology|qnap|western digital|asustor|terramaster`,
	"camera", `hikvision|dahua|reolink|axis|wyze|arlo|^ring|ezviz|amcrest|lorex`,
	"tv", `^roku|vizio|hisense|tcl|vestel|skyworth`,
	"wifi", `ubiquiti|netgear|^eero|ruckus|aruba|linksys|mikrotik|zyxel|^d-link|juniper|cambium|devolo|avm`,
)

var phoneMakers = regexp.MustCompile(`(?i)^(apple|samsung|huawei device|xiaomi|oppo|vivo|oneplus|motorola mobility|google|realme|honor|nothing|fairphone)`)

// Announced services that only one kind of thing offers.
var byService = map[string]string{
	"_ipp._tcp": "printer", "_ipps._tcp": "printer", "_printer._tcp": "printer", "_pdl-datastream._tcp": "printer", "_scanner._tcp": "printer", "_uscan._tcp": "printer",
	"_androidtvremote2._tcp": "tv", "_amzn-wplay._tcp": "tv", "_googlecast._tcp": "tv", "_mediaremotetv._tcp": "tv", "_roku._tcp": "tv", "_viziocast._tcp": "tv",
	"_sonos._tcp": "speaker", "_spotify-connect._tcp": "speaker", "_soundtouch._tcp": "speaker", "_amzn-alexa._tcp": "speaker",
	"_hap._tcp": "home", "_hue._tcp": "home", "_matter._tcp": "home", "_shelly._tcp": "home", "_esphomelib._tcp": "home", "_wled._tcp": "home", "_home-assistant._tcp": "home", "_miio._udp": "home",
	"_axis-video._tcp": "camera", "_rtsp._tcp": "camera", "_nvstream._tcp": "pc", "_rdlink._tcp": "", "_adisk._tcp": "nas", "_workstation._tcp": "pc",
}

func (d *NetDev) kind(l *NetLink) string {
	if d.Kind != "" {
		if d.Kind == "?" {
			return ""
		}
		return d.Kind
	}
	if l != nil && d.MAC == l.RMAC {
		return "router"
	}
	text := []string{d.Clue.Model}
	for _, k := range nameOrder {
		text = append(text, d.Clue.Names[k])
	}
	for _, t := range text {
		if t == "" {
			continue
		}
		for _, r := range byName {
			if r.re.MatchString(t) {
				return r.kind
			}
		}
	}
	if d.Clue.Kind != "" {
		return d.Clue.Kind
	}
	for _, s := range d.Clue.Does {
		if k := byService[s]; k != "" {
			return k
		}
	}
	for _, m := range []string{d.Clue.Maker, chipMaker(d.MAC)} {
		if m == "" {
			continue
		}
		for _, r := range byMaker {
			if r.re.MatchString(m) {
				return r.kind
			}
		}
	}
	return ""
}

// personal is true for what people carry around. LookyLook says whether such a
// device is there now, and keeps no record of when it came and went. Anything
// that might be a phone counts until something says otherwise.
func (d *NetDev) personal() bool {
	switch d.kind(nil) {
	case "phone", "tablet", "watch", "laptop":
		return true
	case "":
		return private(d.MAC) || phoneMakers.MatchString(chipMaker(d.MAC))
	}
	return false
}

// ---------- names ----------

var nameOrder = []string{"cast", "upnp", "airplay", "service", "mdns", "dns", "netbios"}
var nameFrom = map[string]string{"cast": "Its Google Cast name", "upnp": "The name it shares for media", "airplay": "Its AirPlay name", "service": "Announced as", "mdns": "Its own network name", "dns": "What your router calls it", "netbios": "Its Windows network name"}

func (d *NetDev) heard() string {
	for _, k := range nameOrder {
		if v := d.Clue.Names[k]; v != "" {
			return v
		}
	}
	return ""
}

var genericName = regexp.MustCompile(`(?i)^(iphone|ipad|android|phone|galaxy|pixel|macbook|laptop|desktop|unknown|localhost|device|host|esp|espressif|linux|windows|apple-?watch|watch|samsung|huawei|redmi|xiaomi|tablet|tv|apple-?tv)[- ]?\d{0,2}$`)

func ownName(s string) bool { return len([]rune(s)) >= 5 && !genericName.MatchString(s) }

// title is what the device is called everywhere: the user's own name for it
// first, then the name it gives itself, then a plain description.
func (d *NetDev) title(l *NetLink) string {
	if d.Name != "" {
		return d.Name
	}
	if v := d.heard(); v != "" {
		return v
	}
	if d.Clue.Model != "" && !strings.Contains(d.Clue.Model, ",") {
		return d.Clue.Model
	}
	k := kindWord[d.kind(l)]
	m := d.Clue.Maker
	if m == "" {
		m = chipMaker(d.MAC)
	}
	switch {
	case k == "router":
		return "Router"
	case m != "" && k != "":
		return m + " " + k
	case m != "":
		return m + " device"
	case k != "":
		return cap1(k)
	case private(d.MAC):
		return "Unnamed device, probably a phone"
	}
	return "Unnamed device"
}

func (d *NetDev) makerNote() string {
	if m := chipMaker(d.MAC); m != "" {
		return "Its network chip is registered to " + m + "."
	}
	if private(d.MAC) {
		return "It uses a private address, so the maker can't be read from it."
	}
	return "Its maker isn't in the public register."
}

// ---------- how it's doing ----------

type Verdict struct {
	State string `json:"state"` // ok, quiet, look, gone, away
	Say   string `json:"say"`
	Why   string `json:"why,omitempty"`
	Todo  string `json:"todo,omitempty"`
}

type health struct {
	asked, lost  int
	mid, worst   float32
	times        []float32
	drops, spanH int
}

func (d *NetDev) recent(now int64, l *devLive) (h health) {
	if l != nil {
		for _, p := range l.rec {
			if p.t < now-30*60_000 || p.ms == -2 {
				continue
			}
			h.asked++
			if p.ms < 0 {
				h.lost++
				continue
			}
			h.times = append(h.times, p.ms)
			h.worst = max(h.worst, p.ms)
		}
	}
	h.mid = mid(h.times)
	for _, t := range d.Log {
		if t < 0 && -t > now-86400_000 {
			h.drops++
		}
	}
	return
}

func mid(v []float32) float32 {
	if len(v) == 0 {
		return 0
	}
	s := slices.Clone(v)
	slices.Sort(s)
	return s[len(s)/2]
}

// usual is its typical answer time over the past week, once there's a day to go by.
func (d *NetDev) usual() float32 {
	var v []float32
	for _, s := range d.Slots {
		if s[3] > 0 {
			v = append(v, float32(s[3])/10)
		}
	}
	if len(v) < 48 {
		return 0
	}
	return mid(v)
}

// always is true for things that are never switched off, judged by their own record.
func (d *NetDev) always() bool {
	if d.Tell != 0 {
		return d.Tell > 0
	}
	if d.personal() {
		return false
	}
	asked, got := 0, 0
	for _, s := range d.Slots {
		asked, got = asked+int(s[1]), got+int(s[2])
	}
	return len(d.Slots) >= 3*80 && float64(got) >= .97*float64(asked)
}

var restarts = map[string]string{
	"printer": "Printers sleep and drop off. If it won't print, switch it off and on.",
	"tv":      "Usually it's just switched off.", "console": "Usually it's just switched off.", "speaker": "Check that it still has power.",
	"nas": "Check that it still has power and that its cable is in.", "camera": "Check its power first, then how strong the Wi-Fi is where it hangs.", "home": "Check that it still has power. If others like it are gone too, look at the hub or the Wi-Fi.",
}

// routerLoss is the share of pings to the router that were lost in the last
// minutes. When the way to the router is bad, no device behind it can look good.
func (n *HomeNet) routerLoss() float64 {
	n.h.mu.RLock()
	defer n.h.mu.RUnlock()
	lost, all := 0, 0
	from := n.h.ring.Last.T - 600_000
	n.h.ring.Base(func(t *model.Tick) {
		if t.T <= from || t.PG == -2 {
			return
		}
		all++
		if t.PG == -1 {
			lost++
		}
	})
	if all < 30 || lost == all { // a router that never answers pings
		return 0
	}
	return float64(lost) / float64(all)
}

func (d *NetDev) judge(now int64, l *devLive, routerLoss float64, link *NetLink) Verdict {
	gone := longAgo(now - d.Seen)
	if d.personal() {
		if !d.Up {
			return Verdict{State: "away", Say: "Not connected", Why: "Last seen " + gone + " ago."}
		}
		if l != nil && l.miss >= 2 {
			return Verdict{State: "quiet", Say: "Connected, not answering just now", Why: "Phones and laptops go to sleep between messages. If it stays silent for ten minutes, it counts as gone."}
		}
		return Verdict{State: "ok", Say: "Connected"}
	}
	k := d.kind(link)
	h := d.recent(now, l)
	if !d.Up {
		v := Verdict{State: "away", Say: "Last answered " + gone + " ago", Why: restarts[k]}
		if d.always() {
			v.State, v.Todo = "gone", restarts[k]
			v.Why = "It normally answers around the clock."
			if d.Tell > 0 {
				v.Why = "You asked to be told when it drops."
			}
			if v.Todo == "" {
				v.Todo = "Check that it still has power, then its cable or Wi-Fi."
			}
			if now-d.Seen > 3*86400_000 {
				v.Todo = "If you got rid of it, choose Forget."
			}
		} else if v.Why == "" {
			v.Why = "Switched off, or out of reach."
		}
		return v
	}
	shared := routerLoss >= detect.BadShare
	if h.asked >= 20 && h.lost >= 4 && float64(h.lost)/float64(h.asked) >= .1 {
		v := Verdict{State: "look", Say: fmt.Sprintf("Missed %d of its last %d checks", h.lost, h.asked)}
		if shared {
			v.State, v.Why, v.Todo = "quiet", "The way from this PC to the router is losing checks too, so the fault probably isn't this device's.", ""
			return v
		}
		v.Why = "The router answered fine meanwhile, so it's between the router and this device."
		v.Todo = "Weak Wi-Fi where it stands is the usual reason. Move it or the router closer, or use a cable."
		return v
	}
	if h.drops >= 3 {
		return Verdict{State: "look", Say: fmt.Sprintf("Dropped off %d times in the last day", h.drops), Why: "It comes back by itself each time.", Todo: "Weak Wi-Fi or a loose power plug is the usual reason. Restart it, then check how strong the signal is there."}
	}
	u := d.usual()
	if h.asked >= 10 && !shared && u > 0 && h.mid > 60 && h.mid > 5*u {
		return Verdict{State: "look", Say: fmt.Sprintf("Slow to answer: %s, usually %s", msText(h.mid), msText(u)), Why: "The router answered as fast as ever meanwhile.", Todo: "It may be busy, or its Wi-Fi is crowded. Restart it if it stays this way."}
	}
	if d.Pings == 0 || h.asked < 3 || len(h.times) == 0 {
		return Verdict{State: "ok", Say: "Answering"}
	}
	v := Verdict{State: "ok", Say: "Fine"}
	if h.lost > 0 && h.asked >= 20 {
		v.Why = fmt.Sprintf("Missed %d of its last %d checks, which is normal on Wi-Fi.", h.lost, h.asked)
	}
	return v
}

func msText(v float32) string {
	if v >= 10 {
		return fmt.Sprintf("%.0f ms", v)
	}
	if v < 1 {
		return "under 1 ms"
	}
	return fmt.Sprintf("%.1f ms", v)
}

func longAgo(ms int64) string {
	m := ms / 60_000
	n := func(v int64, w string) string {
		if v == 1 {
			return "1 " + w
		}
		return fmt.Sprint(v, " ", w, "s")
	}
	switch {
	case m < 1:
		return "under a minute"
	case m < 120:
		return n(m, "minute")
	case m < 48*60:
		return n(m/60, "hour")
	}
	return n(m/1440, "day")
}

// ---------- the page's view ----------

type DevView struct {
	ID       string      `json:"id"`
	Name     string      `json:"name"`
	Mine     bool        `json:"mine,omitempty"` // the user named it
	Kind     string      `json:"kind"`
	Chosen   bool        `json:"chosen,omitempty"`
	Maker    string      `json:"maker"`
	IP       string      `json:"ip"`
	More     []string    `json:"more,omitempty"`
	MAC      string      `json:"mac"`
	Private  bool        `json:"private,omitempty"`
	Personal bool        `json:"personal,omitempty"`
	Up       bool        `json:"up"`
	New      bool        `json:"new,omitempty"`
	Always   bool        `json:"always,omitempty"`
	Tell     int         `json:"tell,omitempty"`
	Young    bool        `json:"young,omitempty"` // too little history to know its habits
	First    int64       `json:"first"`
	Seen     int64       `json:"seen"`
	Since    int64       `json:"since"`
	Pings    bool        `json:"pings"`
	V        Verdict     `json:"v"`
	Mid      float32     `json:"mid,omitempty"`
	Worst    float32     `json:"worst,omitempty"`
	Usual    float32     `json:"usual,omitempty"`
	Asked    int         `json:"asked"`
	Lost     int         `json:"lost"`
	Rec      []float32   `json:"rec,omitempty"`  // the last checks, oldest first
	Day      []float32   `json:"day,omitempty"`  // 96 quarter hours: ms, -1 nothing recorded, -2 no answer, 0 there without a time
	Week     []int8      `json:"week,omitempty"` // 168 hours: % of checks answered, -1 nothing recorded
	Drops    []int64     `json:"drops,omitempty"`
	Heard    [][2]string `json:"heard,omitempty"`
	Model    string      `json:"model,omitempty"`
	Ports    []Port      `json:"ports,omitempty"`
}

type NetView struct {
	Sum    NetSum    `json:"sum"`
	Why    string    `json:"why,omitempty"`
	Link   *LinkView `json:"link,omitempty"`
	Busy   bool      `json:"busy"`
	Naming bool      `json:"naming"`
	Done   int       `json:"done"`
	Total  int       `json:"total"`
	Last   int64     `json:"last"`
	Since  int64     `json:"since"` // finding was switched on, first look done
	Relay  bool      `json:"relay,omitempty"`
	Before bool      `json:"before,omitempty"` // devices of this network are remembered though looking is off
	Router *DevView  `json:"router,omitempty"`
	Devs   []DevView `json:"devs"`
	Gate   *Gate     `json:"gate,omitempty"`
	NoGate bool      `json:"noGate,omitempty"`
	Way    Way       `json:"way"`
}

// Way is how the last five minutes looked on both halves of the way out,
// judged by the same rule as the lag verdicts.
type Way struct {
	Router WayPart `json:"router"`
	Inet   WayPart `json:"inet"`
}

type WayPart struct {
	detect.LinkStat
	Bad bool `json:"bad"`
}

func (n *HomeNet) way() (w Way) {
	n.h.mu.RLock()
	defer n.h.mu.RUnlock()
	var r, i detect.Tally
	from := n.h.ring.Last.T - 300_000
	n.h.ring.Base(func(t *model.Tick) {
		if t.T <= from {
			return
		}
		if t.PG != -2 {
			r.Add(t.PG)
		}
		if t.PN != -2 {
			i.Add(t.Inet())
		}
	})
	w.Router = WayPart{LinkStat: r.Stat()}
	w.Router.Bad = w.Router.AtFault() && w.Router.Lost < w.Router.N // one that never answers proves nothing
	w.Inet = WayPart{LinkStat: i.Stat()}
	w.Inet.Bad = w.Inet.Lossy()
	return
}

type LinkView struct {
	Name   string `json:"name"`
	Wifi   bool   `json:"wifi"`
	Speed  int64  `json:"speed"`
	Me     string `json:"me"`
	Router string `json:"router"`
	Range  string `json:"range"`
	Narrow bool   `json:"narrow,omitempty"`
}

func (n *HomeNet) dev(d *NetDev, now int64, rl float64, full bool) DevView {
	l := n.live[d.ID]
	h := d.recent(now, l)
	v := DevView{ID: d.ID, Name: d.title(n.link), Mine: d.Name != "", Kind: d.kind(n.link), Chosen: d.Kind != "", IP: d.IP, More: d.More, MAC: pretty(d.MAC), Private: private(d.MAC), Personal: d.personal(),
		Up: d.Up, New: d.newish(n.home), Always: d.always(), Tell: d.Tell, Young: len(d.Slots) < 3*80, First: d.First, Seen: d.Seen, Since: d.Since, Pings: d.Pings > 0, V: d.judge(now, l, rl, n.link),
		Mid: h.mid, Worst: h.worst, Usual: d.usual(), Asked: h.asked, Lost: h.lost, Model: d.Clue.Model}
	v.Maker = chipMaker(d.MAC)
	if v.Maker == "" {
		v.Maker = d.Clue.Maker
	}
	if l != nil {
		r := l.rec
		if len(r) > 120 {
			r = r[len(r)-120:]
		}
		for _, p := range r {
			v.Rec = append(v.Rec, p.ms)
		}
	}
	if !v.Personal {
		s := int32(now / slotMs)
		v.Day = make([]float32, 96)
		week := make([][2]int, 168)
		for i := range v.Day {
			v.Day[i] = -1
		}
		h0 := now/3600_000 - 167
		for _, b := range d.Slots {
			if i := 95 - int(s-b[0]); i >= 0 && i < 96 {
				switch {
				case b[2] == 0 || b[2]*2 < b[1]:
					v.Day[i] = -2
				default:
					v.Day[i] = float32(b[3]) / 10
				}
			}
			if i := int(int64(b[0])*slotMs/3600_000 - h0); i >= 0 && i < 168 {
				week[i][0] += int(b[1])
				week[i][1] += int(b[2])
			}
		}
		for _, w := range week {
			p := int8(-1)
			if w[0] > 0 {
				p = int8(w[1] * 100 / w[0])
			}
			v.Week = append(v.Week, p)
		}
		for i := len(d.Log) - 1; i >= 0 && len(v.Drops) < 12; i-- {
			v.Drops = append(v.Drops, d.Log[i])
		}
	}
	seen := map[string]bool{}
	for _, k := range nameOrder {
		if s := d.Clue.Names[k]; s != "" && !seen[s] {
			seen[s] = true
			v.Heard = append(v.Heard, [2]string{nameFrom[k], s})
		}
	}
	if n.gate != nil {
		for _, p := range n.gate.Ports {
			if p.To == d.IP {
				v.Ports = append(v.Ports, p)
			}
		}
	}
	return v
}

var kindRank = map[string]int{"wifi": 0, "nas": 1, "pc": 2, "laptop": 3, "phone": 4, "tablet": 5, "watch": 6, "tv": 7, "console": 8, "speaker": 9, "printer": 10, "camera": 11, "home": 12, "": 13}

// View is everything the page shows. Asking for it with watch set also makes
// the checks come every few seconds for as long as the page stays open.
func (n *HomeNet) View(watch bool) *NetView {
	n.mu.Lock()
	defer n.mu.Unlock()
	now := n.now()
	if watch {
		if now-n.page > 60_000 && n.home != nil && n.home.On && now-n.home.Last > 60_000 {
			n.home.Last = 0 // opening the page starts a fresh look
		}
		n.page = now
	}
	v := &NetView{Sum: n.sum(), Why: n.why, Busy: n.busy, Naming: n.named, Done: n.done, Total: n.total, Relay: n.relay, Gate: n.gate, NoGate: n.gateNo != "", Devs: []DevView{}, Way: n.way()}
	if l := n.link; l != nil {
		v.Link = &LinkView{Name: l.Name, Wifi: l.Wifi, Speed: l.Speed, Me: l.Me.String(), Router: l.Router.String(), Range: l.Net.Masked().String(), Narrow: l.Net.Bits() < 22}
	}
	if n.home == nil || !n.home.On {
		v.Before = n.home != nil && len(n.home.Devs) > 1
		return v
	}
	v.Last, v.Since = n.home.Last, n.home.Learned
	rl := n.routerLoss()
	for _, d := range n.home.Devs {
		x := n.dev(d, now, rl, true)
		if n.link != nil && d.MAC == n.link.RMAC {
			v.Router = &x
			continue
		}
		v.Devs = append(v.Devs, x)
	}
	rank := func(x *DevView) int {
		switch {
		case x.V.State == "gone":
			return 0
		case x.V.State == "look":
			return 1
		case x.New:
			return 2
		case x.Up:
			return 3
		}
		return 4
	}
	sort.Slice(v.Devs, func(i, j int) bool {
		a, b := &v.Devs[i], &v.Devs[j]
		if x, y := rank(a), rank(b); x != y {
			return x < y
		}
		if !a.Up && !b.Up && a.Seen/60_000 != b.Seen/60_000 {
			return a.Seen > b.Seen
		}
		if a.Kind != b.Kind {
			return kindRank[a.Kind] < kindRank[b.Kind]
		}
		return strings.ToLower(a.Name) < strings.ToLower(b.Name)
	})
	return v
}

// RouterInfo names the router from what it says about itself, or else from the
// maker of its network chip.
func (n *HomeNet) RouterInfo() (r RouterInfo) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.link == nil {
		return
	}
	r.IP = n.link.Router.String()
	if n.home != nil {
		for _, d := range n.home.Devs {
			if d.MAC == n.link.RMAC {
				r.Maker, r.Model = d.Clue.Maker, d.Clue.Model
			}
		}
	}
	if n.gate != nil && r.Model == "" {
		r.Model = n.gate.Model
	}
	if r.Maker == "" && n.link.RMAC != "" {
		r.Maker = chipMaker(n.link.RMAC)
	}
	return
}
