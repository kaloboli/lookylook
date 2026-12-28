package know

import "testing"

func TestSites(t *testing.T) {
	for _, c := range [][3]string{
		{"rr3---sn-5hne6nsr.googlevideo.com", "", "YouTube"}, {"i.ytimg.com", "", "YouTube"}, {"www.google.com.mt", "", "Google"}, {"fonts.gstatic.com", "", "Google"},
		{"eu.actual.battle.net", "", "Battle.net"}, {"teams.microsoft.com", "", "Teams"}, {"login.microsoftonline.com", "", "Microsoft"}, {"shop.example.com.mt", "", "example.com.mt"},
		{"", "142.250.179.142", "Google"}, {"", "104.16.132.229", "Cloudflare"}, {"", "162.159.135.232", "Cloudflare"}, {"", "151.101.1.140", "Fastly"}, {"", "2606:4700::6810:84e5", "Cloudflare"},
		{"", "192.168.1.1", "Your own network"}, {"", "157.240.20.35", "Meta"}, {"", "203.0.113.7", unnamed}, {"", "52.94.236.248", "Amazon cloud"}, {"", "13.107.42.14", "Microsoft"},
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
