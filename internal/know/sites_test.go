package know

import (
	"strings"
	"testing"

	"lookylook"
)

// Every name SiteOf can give from its lists has a line in ui/names.js.
func TestNamesExplained(t *testing.T) {
	b, err := lookylook.UI.ReadFile("ui/names.js")
	if err != nil {
		t.Fatal(err)
	}
	said := map[string]bool{}
	for _, l := range strings.Split(string(b), "\n") {
		if name, what, ok := strings.Cut(strings.TrimSpace(l), "|"); ok && !strings.HasPrefix(l, "`") {
			if said[name] || what == "" || len(what) > 75 {
				t.Errorf("%s: said twice, empty or too long (%d)", name, len(what))
			}
			said[name] = true
		}
	}
	want := append([]string{Unnamed, SiteOf("", "192.168.1.1")}, owners().names...)
	for _, s := range serviceOf {
		want = append(want, s)
	}
	for _, s := range want {
		if !said[s] {
			t.Errorf("%s has no explanation in ui/names.js", s)
			said[s] = true
		}
	}
}

func TestSites(t *testing.T) {
	for _, c := range [][3]string{
		{"rr3---sn-5hne6nsr.googlevideo.com", "", "YouTube"}, {"i.ytimg.com", "", "YouTube"}, {"www.google.com.mt", "", "Google"}, {"fonts.gstatic.com", "", "Google"},
		{"eu.actual.battle.net", "", "Battle.net"}, {"teams.microsoft.com", "", "Teams"}, {"login.microsoftonline.com", "", "Microsoft"}, {"shop.example.com.mt", "", "example.com.mt"},
		{"", "142.250.179.142", "Google"}, {"", "104.16.132.229", "Cloudflare"}, {"", "162.159.135.232", "Cloudflare"}, {"", "151.101.1.140", "Fastly"}, {"", "2606:4700::6810:84e5", "Cloudflare"},
		{"", "192.168.1.1", "Your own network"}, {"", "157.240.20.35", "Meta"}, {"", "203.0.113.7", Unnamed}, {"", "52.94.236.248", "Amazon cloud"}, {"", "1.1.1.1", "Cloudflare"}, {"", "1.0.0.1", "Cloudflare"}, {"", "9.9.9.9", "Quad9"}, {"", "2620:fe::fe", "Quad9"},
		{"", "208.67.222.222", "OpenDNS"}, {"", "2620:119:35::35", "OpenDNS"}, {"", "94.140.15.15", "AdGuard"}, {"", "2a10:50c0::ad1:ff", "AdGuard"}, {"", "45.90.30.1", "NextDNS"}, {"", "2a07:a8c1::1", "NextDNS"}, {"", "160.79.104.10", "Claude"}, {"", "143.55.64.1", "GitHub"}, {"", "13.107.42.14", "Microsoft"},
	} {
		if g := SiteOf(c[0], c[1]); g != c[2] {
			t.Errorf("%s%s: %q, want %q", c[0], c[1], g, c[2])
		}
	}
}

func BenchmarkOwner(b *testing.B) {
	for i := 0; i < b.N; i++ {
		siteCache.Delete("203.0.113.7")
		SiteOf("", "203.0.113.7")
	}
}
