package app

import (
	"fmt"
	"strings"

	"lookylook/internal/model"
)

// Routers can't be read or changed without their login, and LookyLook never asks
// for it. So it says where the setting is, in the words of that maker's pages.

type routerGuide struct {
	brand string
	match []string // in the maker or the model, lower case
	at    string   // the address people know it by
	queue []string // giving this PC the right of way when the line is full
	limit string   // what to know about that maker's version of it
	wifi  string   // where the Wi-Fi settings are
	fair  string   // where Airtime Fairness is
	src   []Source
}

var routers = []*routerGuide{
	{brand: "TP-Link", match: []string{"tp-link", "tplink", "archer", "deco"}, at: "tplinkwifi.net",
		queue: []string{"Go to Advanced, QoS.", "Turn QoS on.", "Enter {up} for upload and {down} for download, then save. That is a little under what your line really does, which is the point.", "In the device list, turn on Priority for this PC{pc} and set the timing to Always."},
		limit: "It shares out the line but doesn't shorten the queue itself, and it only steps in once traffic passes the numbers you enter. That's why they have to be lower than your real speed.",
		wifi:  "Advanced, Wireless, Wireless Settings", fair: "Advanced, Wireless, Additional Settings",
		src: []Source{{"TP-Link: setting up QoS", "https://www.tp-link.com/support/faq/2693"}, {"ACM: why priorities alone don't empty the queue", "https://cacmb4.acm.org/magazines/2023/6/273224-buffer-bloated-router-how-to-prevent-it-and-improve-performance"}}},
	{brand: "ASUS", match: []string{"asus"}, at: "www.asusrouter.com",
		queue: []string{"Open Adaptive QoE (Adaptive QoS on older ones) in the menu on the left.", "Turn it on and choose Gaming.", "If it asks for the speed of your line, enter {up} for upload and {down} for download.", "Press Apply."},
		wifi:  "Wireless, Professional", src: []Source{{"ASUS: Adaptive QoE", "https://www.asus.com/support/faq/1055838/"}, {"ASUS: QoS", "https://www.asus.com/support/faq/1010935/"}}},
	{brand: "FRITZ!Box", match: []string{"avm", "fritz"}, at: "fritz.box",
		queue: []string{"Go to Internet, Filters, and open the Prioritization tab.", "Under Real-time applications, press New rule.", "Choose this PC{pc} and All applications, then OK."},
		limit: "It can only put uploads in order. Downloads follow indirectly.", wifi: "Wi-Fi, Radio channel",
		src: []Source{{"FRITZ!: prioritising a device", "https://service.avm.de/help/en/FRITZ-Box-7590/019p2/hilfe_internet_prio"}}},
	{brand: "OpenWrt", match: []string{"openwrt", "gl.inet", "gl-inet"}, at: "192.168.1.1",
		queue: []string{"Install the package luci-app-sqm if Network, SQM QoS isn't there.", "Go to Network, SQM QoS and choose the interface that goes to the internet.", "Enter {down} for download and {up} for upload.", "Under Queue Discipline choose cake and piece_of_cake.qos.", "Tick Enable, then Save and Apply."},
		wifi:  "Network, Wireless", src: []Source{{"OpenWrt: SQM", "https://openwrt.org/docs/guide-user/network/traffic-shaping/sqm"}}},
}

// anyRouter is for one whose pages LookyLook doesn't know. It says what to look
// for instead of guessing at a menu.
var anyRouter = &routerGuide{queue: []string{"Look for Smart Queue or SQM first, then for QoS, Traffic control or Bandwidth control. It's often under Advanced or Network.", "Turn it on, and enter {up} for upload and {down} for download if it asks.", "If it can put a device first, choose this PC{pc}."},
	limit: "The names differ from maker to maker, and some routers don't have it at all."}

func guideFor(maker, model string) *routerGuide {
	s := strings.ToLower(maker + " " + model)
	for _, g := range routers {
		for _, m := range g.match {
			if strings.Contains(s, m) {
				return g
			}
		}
	}
	return anyRouter
}

// RouterInfo is what LookyLook knows about the router, or was told.
type RouterInfo struct {
	Maker string `json:"maker"`
	Model string `json:"model"`
	IP    string `json:"ip,omitempty"`
	Told  bool   `json:"told,omitempty"`  // the user said so
	Known bool   `json:"known,omitempty"` // its menus are known
}

func (r RouterInfo) name() string {
	if r.Model == "" && r.Maker != "" {
		return "your " + r.Maker + " router"
	}
	if s := strings.TrimSpace(r.Maker + " " + strings.TrimSpace(strings.TrimPrefix(r.Model, r.Maker))); s != "" {
		return s
	}
	return "your router"
}

func mbit(bytesPerSec float64) string {
	v := bytesPerSec * 8 / 1e6
	switch {
	case v >= 100:
		return fmt.Sprintf("%.0f Mbps", float64(int(v/10))*10)
	case v >= 10:
		return fmt.Sprintf("%.0f Mbps", v)
	}
	return fmt.Sprintf("%.1f Mbps", v)
}

// steps opens the router's page first, then follows its maker's menus.
func (g *routerGuide) steps(r RouterInfo, l []string, down, up, pc string) []string {
	at := g.at
	if r.IP != "" {
		at = strings.TrimPrefix(at+" or "+r.IP, " or ")
	}
	out := []string{fmt.Sprintf("Open %s in your browser and sign in to the router there. LookyLook never needs that password.", model.FirstOf(at, "your router's page"))}
	if len(l) == 0 {
		return out
	}
	if pc != "" {
		pc = " (" + pc + ")"
	}
	return append(out, strings.Split(strings.NewReplacer("{down}", down, "{up}", up, "{pc}", pc).Replace(strings.Join(l, "\n")), "\n")...)
}
