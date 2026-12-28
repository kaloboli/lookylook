package know

import (
	"strings"

	"lookylook"
	"lookylook/internal/model"
)

// What programs are, in plain words. Names like "nvcontainer" tell most people
// nothing, so everything common is in a hand-written list, and the rest is
// worked out from the file itself and said with less certainty.

var programsTxt = lookylook.Programs

type knownApp struct {
	path string // must appear in the path, when the file name alone is too common
	tag  string
	Need string
	What string
}

var KnownApps = func() map[string]knownApp {
	m := map[string]knownApp{}
	for _, l := range strings.Split(programsTxt, "\n") {
		if l = strings.TrimSpace(l); l == "" || l[0] == '#' {
			continue
		}
		f := strings.Split(l, "|")
		if len(f) != 4 {
			continue
		}
		svc := strings.HasPrefix(f[0], "svc:")
		for _, n := range strings.Split(strings.TrimPrefix(f[0], "svc:"), ",") {
			n, path, _ := strings.Cut(strings.ToLower(strings.TrimSpace(n)), "@")
			if svc {
				n = "svc:" + n
			}
			m[n] = knownApp{path, strings.TrimSpace(f[1]), strings.TrimSpace(f[2]), strings.TrimSpace(f[3])}
		}
	}
	return m
}()

// Describe fills in what a program is, what kind it is and whether it is needed.
func Describe(a *model.AppInfo) {
	exe, path := strings.ToLower(a.Exe), strings.ToLower(a.Path)
	if a.Svc != "" {
		list := strings.Split(strings.ToLower(a.Svc), ", ")
		var what []string
		for _, s := range list {
			if k, ok := KnownApps["svc:"+s]; ok {
				if a.Tag == "" || len(what) == 0 {
					a.Tag, a.Need = k.tag, k.Need
				}
				what = append(what, k.What)
			}
		}
		switch {
		case len(what) == 1 && len(list) == 1:
			a.What = what[0]
		case len(what) > 0:
			a.What = what[0]
			if len(list) > 1 {
				a.What += ". Shares its process with " + model.Plural(len(list)-1, "other service", "other services")
			}
		default:
			a.What, a.Tag, a.Need = "A Windows service", "windows", "k"
		}
		return
	}
	if k, ok := KnownApps[exe]; ok && (k.path == "" || strings.Contains(path, k.path)) {
		// A Windows name outside the Windows folder is not that Windows program.
		if !(k.Need == "k" && k.tag == "windows" && a.Kind == "app" && path != "" && !strings.Contains(path, `\windowsapps\`)) {
			a.What, a.Tag, a.Need = k.What, k.tag, k.Need
			return
		}
	}
	has := func(v ...string) bool {
		for _, s := range v {
			if strings.Contains(exe, s) {
				return true
			}
		}
		return false
	}
	of := model.FirstNonEmpty(a.Prod, a.Co)
	if of == "" || strings.EqualFold(of, a.Name) {
		of = a.Co
	}
	by := func(s string) string {
		if of != "" && !strings.EqualFold(of, a.Name) {
			return s + " for " + of
		}
		return s
	}
	game := a.Tag == "game" || strings.Contains(path, `\steamapps\common\`) || strings.Contains(path, `\epic games\`) && !strings.Contains(path, `\launcher\`) || strings.Contains(path, `\xboxgames\`) || strings.Contains(path, `\gog games\`)
	a.Tag, a.Need, a.What = "", "", ""
	switch {
	case a.Kind == "windows" || a.Kind == "service":
		a.Tag, a.Need, a.What = "windows", "k", "Part of Windows"
	case has("crash", "report", "errorhandler"):
		a.Tag, a.Need, a.What = "update", "h", by("Looks like it reports crashes")
	case has("update", "updater", "patcher"):
		a.Tag, a.Need, a.What = "update", "h", by("Looks like it checks for updates")
	case has("uninstall", "unins", "setup", "install"):
		a.Tag, a.Need, a.What = "update", "h", by("Looks like an installer")
	case has("overlay"):
		a.Tag, a.Need, a.What = "launcher", "s", by("Looks like an overlay drawn over games")
	case game:
		a.Tag, a.Need, a.What = "game", "y", "A game"
		if of != "" && !strings.EqualFold(of, a.Name) {
			a.What = "A game by " + of
		}
	case strings.Contains(path, `\driverstore\`) || strings.Contains(path, `\system32\drivers\`):
		a.Tag, a.Need, a.What = "hardware", "h", by("Came with a device driver")
	case has("service", "svc", "agent", "daemon", "helper", "host", "tray", "notif", "background", "broker", "launcher"):
		a.Need, a.What = "h", by("Looks like a background helper")
	case strings.Contains(path, `\windowsapps\`):
		a.Need, a.What = "y", by("An app from the Microsoft Store")
	case strings.Contains(path, `\temp\`) || strings.Contains(path, `\downloads\`):
		a.Need, a.What = "y", "Runs from a folder for downloads or temporary files"
	case of != "":
		a.Need, a.What = "y", "A program from "+of
	default:
		a.Need, a.What = "y", "Says nothing about itself. Its folder may tell you more"
	}
	if a.Tag == "" {
		a.Tag = "other"
	}
}
