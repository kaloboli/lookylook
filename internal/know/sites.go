package know

import (
	"cmp"
	"encoding/binary"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"lookylook"
)

// One program can talk to hundreds of addresses. What a person wants to know is
// which service that is, so every address is filed under one name.

var ownersTxt = lookylook.Owners

// Address ranges, sorted, in eight or sixteen bytes each. As a map of prefixes
// the same list took a megabyte.
type ownerList struct {
	names []string
	v4    []uint64 // address, length, name
	v6    []owner6
}

type owner6 struct {
	hi   uint64
	bits uint8
	n    uint16
}

var owners = sync.OnceValue(func() *ownerList {
	o := &ownerList{}
	for _, l := range strings.Split(ownersTxt, "\n") {
		name, list, ok := strings.Cut(l, "\t")
		if !ok {
			continue
		}
		n := len(o.names)
		o.names = append(o.names, name)
		for _, c := range strings.Fields(list) {
			p, err := netip.ParsePrefix(c)
			if err != nil {
				continue
			}
			if p = p.Masked(); p.Addr().Is4() {
				a := p.Addr().As4()
				o.v4 = append(o.v4, uint64(binary.BigEndian.Uint32(a[:]))<<32|uint64(p.Bits())<<16|uint64(n))
			} else { // the few ranges narrower than half an address count as that half
				a := p.Addr().As16()
				o.v6 = append(o.v6, owner6{binary.BigEndian.Uint64(a[:]), uint8(min(p.Bits(), 64)), uint16(n)})
			}
		}
	}
	slices.Sort(o.v4)
	slices.SortFunc(o.v6, func(a, b owner6) int {
		return cmp.Or(cmp.Compare(a.hi, b.hi), cmp.Compare(a.bits, b.bits), cmp.Compare(b.n, a.n))
	})
	o.v4, o.v6 = slices.Clip(slices.Clone(o.v4)), slices.Clip(slices.Clone(o.v6))
	return o
})

// ownerOf finds the narrowest range that holds an address.
func ownerOf(a netip.Addr) string {
	o := owners()
	a = a.Unmap()
	if a.Is4() {
		b := a.As4()
		v := binary.BigEndian.Uint32(b[:])
		for n := 32; n >= 7; n-- {
			k := uint64(v&^(1<<(32-n)-1))<<32 | uint64(n)<<16
			// a range listed twice belongs to whoever is listed last
			if i, _ := slices.BinarySearch(o.v4, k|0xffff); i > 0 && o.v4[i-1]&^0xffff == k {
				return o.names[o.v4[i-1]&0xffff]
			}
		}
		return ""
	}
	b := a.As16()
	v := binary.BigEndian.Uint64(b[:])
	for n := 64; n >= 7; n-- {
		k := owner6{hi: v &^ (1<<(64-n) - 1), bits: uint8(n)}
		i, ok := slices.BinarySearchFunc(o.v6, k, func(x, y owner6) int { return cmp.Or(cmp.Compare(x.hi, y.hi), cmp.Compare(x.bits, y.bits)) })
		if ok {
			return o.names[o.v6[i].n]
		}
	}
	return ""
}

var serviceOf = func() map[string]string {
	m := map[string]string{}
	for name, list := range map[string]string{
		"YouTube":                 "youtube.com youtu.be googlevideo.com ytimg.com youtube-nocookie.com",
		"Google":                  "google.com googleapis.com gstatic.com googleusercontent.com ggpht.com gvt1.com gvt2.com gvt3.com 1e100.net google.dev withgoogle.com goog recaptcha.net",
		"Google ads and tracking": "doubleclick.net googlesyndication.com googleadservices.com google-analytics.com googletagmanager.com googletagservices.com app-measurement.com",
		"Ads and tracking":        "adnxs.com criteo.com criteo.net taboola.com outbrain.com scorecardresearch.com hotjar.com segment.io segment.com amplitude.com mixpanel.com rubiconproject.com pubmatic.com casalemedia.com openx.net adsrvr.org demdex.net quantserve.com moatads.com amazon-adsystem.com bluekai.com smartadserver.com id5-sync.com 3lift.com sharethrough.com",
		"Microsoft":               "microsoft.com windows.com windows.net msn.com live.com live.net office.com office.net office365.com outlook.com microsoftonline.com msftauth.net msauth.net windowsupdate.com bing.com azureedge.net azure.com msftconnecttest.com msftncsi.com skype.com sharepoint.com onedrive.com visualstudio.com vsassets.io msedge.net s-microsoft.com akadns.net trafficmanager.net xboxlive.com xbox.com cloud.microsoft",
		"Teams":                   "teams.microsoft.com",
		"Steam":                   "steampowered.com steamcontent.com steamcommunity.com steamstatic.com steamserver.net steamusercontent.com",
		"Battle.net":              "battle.net blizzard.com blzstatic.com worldofwarcraft.com blizzard.cn battlenet.com",
		"Wowhead":                 "wowhead.com zamimg.com",
		"CurseForge":              "curseforge.com forgecdn.net overwolf.com",
		"Discord":                 "discord.com discord.gg discordapp.com discordapp.net discord.media discordcdn.com",
		"Twitch":                  "twitch.tv ttvnw.net jtvnw.net twitchcdn.net",
		"Netflix":                 "netflix.com nflxvideo.net nflximg.net nflxext.com nflxso.net",
		"Spotify":                 "spotify.com scdn.co spotifycdn.com spotify.map.fastly.net",
		"Reddit":                  "reddit.com redd.it redditstatic.com redditmedia.com",
		"Meta":                    "facebook.com fbcdn.net facebook.net instagram.com cdninstagram.com meta.com threads.net",
		"WhatsApp":                "whatsapp.com whatsapp.net",
		"X":                       "x.com twitter.com twimg.com t.co",
		"TikTok":                  "tiktok.com tiktokcdn.com tiktokv.com byteoversea.com ibytedtos.com",
		"LinkedIn":                "linkedin.com licdn.com",
		"GitHub":                  "github.com githubusercontent.com githubassets.com github.io ghcr.io githubcopilot.com",
		"Claude":                  "claude.ai anthropic.com claudeusercontent.com claude.com",
		"ChatGPT":                 "openai.com chatgpt.com oaistatic.com oaiusercontent.com",
		"Slack":                   "slack.com slack-edge.com slack-msgs.com",
		"Notion":                  "notion.so notion.com notion-static.com",
		"Atlassian":               "atlassian.com atlassian.net jira.com atl-paas.net",
		"Figma":                   "figma.com",
		"Zoom":                    "zoom.us zoom.com",
		"Telegram":                "telegram.org t.me telegram.me",
		"NVIDIA":                  "nvidia.com geforce.com nvidiagrid.net",
		"Logitech":                "logitech.com logi.com logitech.io",
		"Apple":                   "apple.com icloud.com mzstatic.com cdn-apple.com aaplimg.com",
		"Mozilla":                 "mozilla.org mozilla.net firefox.com mozilla.com",
		"Epic Games":              "epicgames.com unrealengine.com epicgames.dev fortnite.com",
		"EA":                      "ea.com origin.com",
		"Riot Games":              "riotgames.com riotcdn.net leagueoflegends.com",
		"Ubisoft":                 "ubisoft.com ubi.com ubisoftconnect.com",
		"Adobe":                   "adobe.com adobe.io typekit.net adobedtm.com",
		"Dropbox":                 "dropbox.com dropboxapi.com dropboxstatic.com dropboxusercontent.com",
		"Amazon":                  "amazon.com amazon.co.uk amazon.de amazon.nl amazon.it amazon.es amazon.fr media-amazon.com ssl-images-amazon.com primevideo.com",
		"Amazon cloud":            "amazonaws.com cloudfront.net awsstatic.com awsglobalaccelerator.com",
		"Akamai":                  "akamai.net akamaized.net akamaiedge.net akamaihd.net edgekey.net edgesuite.net akamaitechnologies.com",
		"Cloudflare":              "cloudflare.com cloudflare.net cloudflareinsights.com cloudflare-dns.com cloudflarestorage.com one.one.one.one",
		"Fastly":                  "fastly.net fastlylb.net",
		"Quad9":                   "quad9.net",
		"OpenDNS":                 "opendns.com umbrella.com",
		"AdGuard":                 "adguard.com adguard-dns.com adguard-dns.io",
		"NextDNS":                 "nextdns.io",
		"LM Studio":               "lmstudio.ai",
		"Hugging Face":            "huggingface.co hf.co",
		"Certificate checks":      "digicert.com lencr.org letsencrypt.org sectigo.com usertrust.com globalsign.com globalsign.net pki.goog identrust.com entrust.net ssl.com amazontrust.com certum.pl",
	} {
		for _, d := range strings.Fields(list) {
			m[d] = name
		}
	}
	return m
}()

var twoPart = func() map[string]bool {
	m := map[string]bool{}
	for _, s := range strings.Fields("co.uk org.uk ac.uk gov.uk me.uk com.au net.au org.au co.nz co.za com.br com.mx com.ar com.tr com.gr gov.gr edu.gr com.mt org.mt gov.mt com.cy com.pl co.il co.in co.jp ne.jp or.jp co.kr com.cn com.hk com.tw com.sg com.my co.id com.ua com.es com.pt github.io netlify.app vercel.app web.app pages.dev workers.dev herokuapp.com blogspot.com") {
		m[s] = true
	}
	return m
}()

// domain cuts a full host name down to the part somebody registered.
func domain(host string) string {
	p := strings.Split(strings.Trim(strings.ToLower(host), "."), ".")
	if len(p) <= 2 {
		return strings.Join(p, ".")
	}
	n := 2
	if twoPart[strings.Join(p[len(p)-2:], ".")] {
		n = 3
	}
	return strings.Join(p[len(p)-n:], ".")
}

// Unnamed is where an address goes that nothing is known about.
const Unnamed = "Addresses without a name"

var siteCache sync.Map
var siteCount atomic.Int32

// SiteOf names the service behind a connection. When the PC never looked up a
// name (browsers often keep that to themselves), the owner of the address is
// the next best answer.
func SiteOf(host, ip string) string {
	k := host
	if k == "" {
		k = ip
	}
	if v, ok := siteCache.Load(k); ok {
		return v.(string)
	}
	s := ""
	if host != "" {
		h := strings.ToLower(strings.Trim(host, "."))
		for d := h; d != "" && s == ""; {
			s = serviceOf[d]
			_, d, _ = strings.Cut(d, ".")
		}
		if s == "" && (strings.HasPrefix(h, "www.google.") || strings.HasPrefix(domain(h), "google.")) {
			s = "Google"
		}
		if s == "" {
			s = domain(h)
		}
	} else if a, err := netip.ParseAddr(ip); err == nil {
		switch {
		case a.IsPrivate() || a.IsLinkLocalUnicast() || a.IsMulticast() || a.IsLinkLocalMulticast() || ip == "255.255.255.255":
			s = "Your own network"
		default:
			if s = ownerOf(a); s == "" {
				s = Unnamed
			}
		}
	}
	if siteCount.Add(1) > 5000 { // weeks of browsing would otherwise pile up here
		siteCache.Clear()
		siteCount.Store(0)
	}
	siteCache.Store(k, s)
	return s
}
