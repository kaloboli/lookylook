package devices

import (
	"context"
	"html"
	"net/url"
	"regexp"
	"strings"
	"unicode"
)

// What a newer driver changes, in a few lines, taken from its maker's own notes.

const (
	logLines = 4
	logRunes = 130
)

var reTag = regexp.MustCompile(`<[^>]*>`)
var reItem = regexp.MustCompile(`(?is)<li[^>]*>(.*?)</li>`)
var reHead = regexp.MustCompile(`(?is)<b>(.*?)</b>`)
var reBugID = regexp.MustCompile(`\s*\[[\d,\s/]+\]\s*$`)
var reTR = regexp.MustCompile(`(?is)<tr[^>]*>(.*?)</tr>`)
var reTD = regexp.MustCompile(`(?is)<t[dh][^>]*>(.*?)</t[dh]>`)
var reAMDNotes = regexp.MustCompile(`href="(https://www\.amd\.com/en/resources/support-articles/release-notes/[\w.-]+)"`)
var reLaptop = regexp.MustCompile(`(?i)\b(notebook|laptop)s?\b`)

// words is the text of a piece of HTML on one line, cut at a word when long.
func words(s string) string {
	s = html.UnescapeString(reTag.ReplaceAllString(s, " "))
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		if unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, s)
	s = strings.Join(strings.Fields(s), " ")
	r := []rune(s)
	if len(r) <= logRunes {
		return s
	}
	s = string(r[:logRunes])
	if i := strings.LastIndexByte(s, ' '); i > 0 {
		s = s[:i]
	}
	return strings.TrimRight(s, " ,.;:") + "…"
}

// nvidiaLog shortens the notes that come with NVIDIA's answer: the games it is
// made for, then what it fixes. Fixes for laptops are left out for a desktop card.
func nvidiaLog(notes, card string) []string {
	if s, err := url.PathUnescape(notes); err == nil {
		notes = s
	}
	var l, fixes []string
	at := reHead.FindAllStringSubmatchIndex(notes, -1)
	for i, m := range at {
		end := len(notes)
		if i+1 < len(at) {
			end = at[i+1][0]
		}
		head := words(notes[m[2]:m[3]])
		if g, ok := strings.CutPrefix(head, "Game Ready for "); ok && g != "" {
			l = append(l, "Made ready for "+g)
		}
		if !strings.HasPrefix(head, "Fixed") {
			continue
		}
		for _, x := range reItem.FindAllStringSubmatch(notes[m[1]:end], -1) {
			t := reBugID.ReplaceAllString(words(reBugID.ReplaceAllString(strings.TrimSpace(x[1]), "")), "")
			if t != "" && (reLaptop.MatchString(card) || !reLaptop.MatchString(t)) {
				fixes = append(fixes, "Fixed: "+t)
			}
		}
	}
	return append(l, fixes...)[:min(len(l)+len(fixes), logLines)]
}

// the parts of AMD's chipset package that a desktop uses, in plain words
var amdParts = []struct{ match, name string }{
	{"power plan", "power plans"},
	{"ppm provisioning", "processor power settings"},
	{"3d v-cache", "3D V-Cache"},
	{"psp", "security processor"},
	{"i2c", "I2C devices"},
	{"gpio", "GPIO"},
	{"usb", "USB"},
	{"interface driver", "links between chips"},
	{"pci device", "PCI"},
	{"smbus", "SMBus"},
	{"application compatibility", "program compatibility"},
}

// The rest are for laptops (PMF, SFH, the wireless button) and servers (HSMP).
var reNotDesktop = regexp.MustCompile(`(?i)\b(PMF|SFH|HSMP|Wireless Button)`)

// amdLog shortens AMD's release notes: its highlights if they say anything,
// then which parts a desktop uses were changed.
func amdLog(page string) []string {
	var l []string
	if _, t, ok := strings.Cut(page, "Release Highlights</h2>"); ok {
		t, _, _ = strings.Cut(t, "<h2")
		for _, x := range reItem.FindAllStringSubmatch(t, -1) {
			if s := words(x[1]); s != "" && !strings.HasPrefix(strings.ToLower(s), "bug fixes") {
				l = append(l, s)
			}
		}
	}
	l = l[:min(len(l), logLines-1)]
	_, t, ok := strings.Cut(page, "Change Details")
	if !ok {
		return l
	}
	t, _, _ = strings.Cut(t, "</table>")
	rows, other := 0, false
	var kinds []string
	parts := map[string][]string{}
	for _, r := range reTR.FindAllStringSubmatch(t, -1) {
		c := reTD.FindAllStringSubmatch(r[1], -1)
		if len(c) != 4 {
			continue
		}
		rows++
		name, change := words(c[0][1]), words(c[3][1])
		if change == "" || strings.EqualFold(change, "No change") {
			continue
		}
		if reNotDesktop.MatchString(name) {
			other = true
			continue
		}
		for _, p := range amdParts {
			if strings.Contains(strings.ToLower(name), p.match) {
				name = p.name
				break
			}
		}
		if parts[change] == nil {
			kinds = append(kinds, change)
		}
		parts[change] = append(parts[change], name)
	}
	for _, k := range kinds {
		if len(l) == logLines {
			break
		}
		l = append(l, k+": "+strings.Join(parts[k], ", "))
	}
	if len(l) == 0 && rows > 0 && other {
		l = append(l, "Changes only for laptops and servers")
	}
	return l
}

// amdNotes follows the link to the release notes that stands beside the
// version. The version counts without them, so nothing here is an error.
func (c *Devices) amdNotes(ctx context.Context, u *Update, details string) {
	m := reAMDNotes.FindStringSubmatch(details)
	if m == nil {
		return
	}
	u.Notes = m[1]
	if b, err := c.fetch(ctx, amdSite(u.Notes), 4<<20); err == nil {
		u.Log = amdLog(string(b))
	}
}

// amdSite is where a page of AMD's is read from. Tests put their own server here.
var amdSite = func(u string) string { return u }
