// Package browser keeps an eye on what browser extensions send out.
//
// From outside, a browser is one program: which extension sent something can't
// be seen, only worked out from the addresses in its code. With the add-on in
// addon/firefox, the browser itself says who it was.
package browser

import (
	"archive/zip"
	"bufio"
	"encoding/json"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"lookylook/internal/know"
)

// Ext is one extension, read from Firefox's own files.
type Ext struct {
	ID    string   `json:"id"`
	Name  string   `json:"name"`
	Ver   string   `json:"ver"`
	On    bool     `json:"on"`
	Reach string   `json:"reach"` // every, some or none: the sites it may read
	Hosts []string `json:"-"`     // domains written in its code
	Many  bool     `json:"many"`  // so many that they say nothing
	Shut  bool     `json:"shut"`  // its file couldn't be read
}

const (
	mostFile  = 12 << 20 // one script; the biggest extensions have a few MB in one file
	mostCode  = 60 << 20 // all of an extension's code
	mostHosts = 60
)

// profiles lists the folders Firefox keeps its profiles in.
func profiles(root string) []string {
	f, err := os.Open(filepath.Join(root, "profiles.ini"))
	if err != nil {
		return nil
	}
	defer f.Close()
	var out []string
	in, p, rel := false, "", true
	done := func() {
		if in && p != "" {
			d := filepath.FromSlash(strings.ReplaceAll(p, `\`, "/"))
			if rel {
				d = filepath.Join(root, d)
			}
			out = append(out, d)
		}
		p, rel = "", true
	}
	for s := bufio.NewScanner(f); s.Scan(); {
		l := strings.TrimSpace(s.Text())
		if strings.HasPrefix(l, "[") {
			done()
			in = strings.HasPrefix(l, "[Profile")
		} else if k, v, ok := strings.Cut(l, "="); ok {
			switch k {
			case "Path":
				p = v
			case "IsRelative":
				rel = v != "0"
			}
		}
	}
	done()
	return out
}

type reads struct {
	Origins []string `json:"origins"`
}

type addonFile struct {
	Addons []struct {
		ID       string `json:"id"`
		Type     string `json:"type"`
		Version  string `json:"version"`
		Active   bool   `json:"active"`
		Hidden   bool   `json:"hidden"`
		Location string `json:"location"`
		Path     string `json:"path"`
		Locale   struct {
			Name string `json:"name"`
		} `json:"defaultLocale"`
		User *reads `json:"userPermissions"`
	} `json:"addons"`
}

// extensions reads what is installed in one profile. had holds what is known
// already, by file and time, so that code is read once per version.
func extensions(profile string, had map[string]*Ext) (list []*Ext, err error) {
	b, err := os.ReadFile(filepath.Join(profile, "extensions.json"))
	if err != nil {
		return nil, err
	}
	var f addonFile
	if err := json.Unmarshal(b, &f); err != nil {
		return nil, err
	}
	for _, a := range f.Addons {
		if a.Type != "extension" || a.Hidden || strings.HasPrefix(a.Location, "app-builtin") || strings.HasPrefix(a.Location, "app-system") {
			continue
		}
		key := a.Path + "|" + a.Version
		if st, err := os.Stat(a.Path); err == nil {
			key += st.ModTime().String()
		}
		e := had[key]
		if e == nil {
			e = &Ext{ID: a.ID, Ver: a.Version}
			match, err := e.readCode(a.Path)
			e.Shut = err != nil
			if a.User != nil {
				match = append(match, a.User.Origins...)
			}
			e.Reach = reach(match)
			had[key] = e
		}
		c := *e
		c.On, c.Name = a.Active, a.Locale.Name
		if c.Name == "" {
			c.Name = a.ID
		}
		list = append(list, &c)
	}
	return list, nil
}

func reach(match []string) string {
	r := "none"
	for _, m := range match {
		if m == "<all_urls>" {
			return "every"
		}
		scheme, rest, ok := strings.Cut(m, "://")
		if !ok || strings.HasPrefix(scheme, "moz-") || scheme == "file" {
			continue
		}
		if h, _, _ := strings.Cut(rest, "/"); h == "*" {
			return "every"
		}
		r = "some"
	}
	return r
}

var urlRe = regexp.MustCompile(`(?:https?|wss?):(?:\\?/){2}([A-Za-z0-9][A-Za-z0-9.-]{2,120}\.[A-Za-z]{2,24})`)

// readCode finds the domains an extension's scripts name, and the pages its own
// scripts run in.
func (e *Ext) readCode(file string) (match []string, err error) {
	z, err := zip.OpenReader(file)
	if err != nil {
		return nil, err
	}
	defer z.Close()
	seen := map[string]bool{}
	left := int64(mostCode)
	for _, f := range z.File {
		name := strings.ToLower(f.Name)
		manifest := f.Name == "manifest.json"
		if x := path.Ext(name); !manifest && x != ".js" && x != ".mjs" && x != ".html" { // lists of sites to block are data, not where it calls
			continue
		}
		if f.UncompressedSize64 > mostFile || left <= 0 {
			continue
		}
		r, err := f.Open()
		if err != nil {
			continue
		}
		b, _ := io.ReadAll(io.LimitReader(r, mostFile))
		r.Close()
		left -= int64(len(b))
		if manifest {
			var m struct {
				Scripts []struct {
					Matches []string `json:"matches"`
				} `json:"content_scripts"`
			}
			json.Unmarshal(b, &m)
			for _, s := range m.Scripts {
				match = append(match, s.Matches...)
			}
			continue
		}
		for _, x := range urlRe.FindAllSubmatch(b, -1) {
			if d := strings.ToLower(string(x[1])); len(seen) < 4*mostHosts {
				seen[d] = true
			}
		}
	}
	for h := range seen {
		// Big services are named in everybody's code, and so say nothing.
		if s := know.SiteOf(h, ""); s != "" && strings.Contains(s, ".") && !common[s] && !slices.Contains(e.Hosts, s) {
			e.Hosts = append(e.Hosts, s)
		}
	}
	slices.Sort(e.Hosts)
	if len(e.Hosts) > mostHosts {
		e.Hosts, e.Many = nil, true
	}
	return match, nil
}

// Named in comments and licences, or never called.
var common = func() map[string]bool {
	m := map[string]bool{}
	for _, s := range strings.Fields("w3.org example.com example.org example.net schema.org json-schema.org jquery.com jquery.org reactjs.org react.dev vuejs.org angular.io lodash.com underscorejs.org npms.io npmjs.com unpkg.com jsdelivr.net opensource.org apache.org gnu.org creativecommons.org wikipedia.org stackoverflow.com stackexchange.com whatwg.org ietf.org rfc-editor.org ecma-international.org unicode.org gitlab.com bitbucket.org chromium.org bugs.chromium.org webkit.org caniuse.com feross.org openjsf.org fb.me mths.be git.io goo.gl bit.ly tc39.es momentjs.com sentry-cdn.com") {
		m[s] = true
	}
	return m
}()

var trr = regexp.MustCompile(`(?m)^user_pref\("(network\.trr\.mode|doh-rollout\.mode)", (\d+)\);`)

// private says whether Firefox looks names up by itself, encrypted, so that
// Windows and LookyLook never hear them.
func private(profile string) bool {
	f, err := os.Open(filepath.Join(profile, "prefs.js"))
	if err != nil {
		return false
	}
	defer f.Close()
	b, _ := io.ReadAll(io.LimitReader(f, 8<<20))
	mode := map[string]string{}
	for _, m := range trr.FindAllSubmatch(b, -1) {
		mode[string(m[1])] = string(m[2])
	}
	v := mode["network.trr.mode"]
	if v == "" || v == "0" {
		v = mode["doh-rollout.mode"]
	}
	return v == "2" || v == "3"
}
