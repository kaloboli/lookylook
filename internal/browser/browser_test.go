package browser

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"lookylook/internal/hub"
	"lookylook/internal/model"
)

func xpi(t *testing.T, p string, files map[string]string) string {
	t.Helper()
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(f)
	for n, s := range files {
		w, _ := z.Create(n)
		w.Write([]byte(s))
	}
	z.Close()
	f.Close()
	return p
}

// fox makes a Firefox folder the way Firefox writes it.
func fox(t *testing.T) string {
	root := t.TempDir()
	prof := filepath.Join(root, "Profiles", "ab12.default-release")
	os.MkdirAll(prof, 0o755)
	os.WriteFile(filepath.Join(root, "profiles.ini"), []byte("[Install308]\r\nDefault=Profiles/ab12.default-release\r\n\r\n[Profile0]\r\nName=default\r\nIsRelative=1\r\nPath=Profiles/ab12.default-release\r\n\r\n[Profile1]\r\nIsRelative=1\r\nPath=Profiles/gone\r\n"), 0o644)
	shop := xpi(t, filepath.Join(prof, "shop.xpi"), map[string]string{
		"manifest.json": `{"content_scripts":[{"matches":["<all_urls>"]}]}`,
		"bg.js":         `fetch("https://api.leaky-shop.com/log");const g="https:\/\/www.googleapis.com/x",s="https://shared.io/a"; // see https://www.w3.org/TR`,
		"lists/x.json":  `["https://tracker-in-a-list.com"]`,
	})
	calm := xpi(t, filepath.Join(prof, "calm.xpi"), map[string]string{"manifest.json": `{}`, "a.js": `"wss://sync.calm.dev/x https://shared.io"`})
	add := func(id, name, typ, loc, path string, origins ...string) map[string]any {
		return map[string]any{"id": id, "type": typ, "version": "1.0", "active": true, "location": loc, "path": path, "defaultLocale": map[string]any{"name": name}, "userPermissions": map[string]any{"permissions": []string{"tabs"}, "origins": origins}}
	}
	b, _ := json.Marshal(map[string]any{"schemaVersion": 37, "addons": []any{
		add("shop@x", "Leaky shop", "extension", "app-profile", shop), add("calm@x", "Calm", "extension", "app-profile", calm, "https://calm.dev/*"),
		add("dark@x", "Dark", "theme", "app-profile", ""), add("webcompat@mozilla.org", "Web Compat", "extension", "app-builtin-addons", "", "<all_urls>"),
		add("lost@x", "Lost file", "extension", "app-profile", filepath.Join(prof, "none.xpi")),
	}})
	os.WriteFile(filepath.Join(prof, "extensions.json"), b, 0o644)
	os.WriteFile(filepath.Join(prof, "prefs.js"), []byte("user_pref(\"doh-rollout.mode\", 2);\nuser_pref(\"network.trr.mode\", 5);\n"), 0o644)
	return root
}

func TestReadsFirefox(t *testing.T) {
	root := fox(t)
	p := profiles(root)
	if len(p) != 2 {
		t.Fatalf("profiles: %q", p)
	}
	l, err := extensions(p[0], map[string]*Ext{})
	if err != nil || len(l) != 3 {
		t.Fatalf("%d extensions, %v", len(l), err)
	}
	if e := l[0]; e.Name != "Leaky shop" || e.Reach != "every" || !slices.Equal(e.Hosts, []string{"leaky-shop.com", "shared.io"}) {
		t.Errorf("%+v", e)
	}
	if e := l[1]; e.Reach != "some" || !slices.Equal(e.Hosts, []string{"calm.dev", "shared.io"}) {
		t.Errorf("%+v", e)
	}
	if !l[2].Shut {
		t.Error("a missing file should say so")
	}
	if private(p[0]) {
		t.Error("mode 5 means turned off by the person, whatever the rollout says")
	}
	os.WriteFile(filepath.Join(p[0], "prefs.js"), []byte("user_pref(\"doh-rollout.mode\", 2);\n"), 0o644)
	if !private(p[0]) {
		t.Error("lookups are private here")
	}
	for in, want := range map[string]string{"*://*/*": "every", "https://*/*": "every", "https://*.a.com/*": "some", "file:///*": "none"} {
		if got := reach([]string{in}); got != want {
			t.Errorf("%s reaches %s, want %s", in, got, want)
		}
	}
}

func newWatch(t *testing.T) (*Watch, *hub.Hub) {
	h, err := hub.New(t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(h.Close)
	h.PutApp(model.AppInfo{ID: "f0f0f0f0f0f0", Name: "Firefox", Exe: "firefox.exe", Kind: "app"})
	return New(h, fox(t)), h
}

func TestGuessesWithoutTheAddon(t *testing.T) {
	w, h := newWatch(t)
	now := time.Now().UnixMilli() / 1000 * 1000
	for i := int64(130); i > 0; i-- {
		h.Push(&model.Tick{T: now - i*1000, Apps: []model.AppS{{K: "f0f0f0f0f0f0", O: 60000}}, Conns: []model.ConnS{
			{K: "f0f0f0f0f0f0", H: "api.leaky-shop.com", A: "203.0.113.5", P: 443, I: 500, O: 50000},
			{K: "f0f0f0f0f0f0", H: "shared.io", A: "203.0.113.6", P: 443, O: 9000},
		}})
	}
	w.look(now)
	var got []*model.Flag
	for _, f := range h.Flags().List() {
		if f.Rule == "browser-ext" {
			got = append(got, f)
		}
	}
	if len(got) != 1 || !strings.Contains(got[0].Title, "Leaky shop has probably sent") || !strings.Contains(got[0].Title, "leaky-shop.com") {
		t.Fatalf("flags: %+v", got)
	}
	for _, e := range w.View(now).Exts {
		if e.Name == "Calm" && len(e.Guess) > 0 {
			t.Error("two extensions name shared.io, so nobody can be blamed for it")
		}
	}
}

func TestAddonHasToBeAllowed(t *testing.T) {
	w, h := newWatch(t)
	now := time.Now().UnixMilli()
	key := strings.Repeat("ab12", 8)
	rep := func(known bool) Report {
		return Report{Key: key, V: "0.1.0", Rows: []*Row{{X: "shop@x", Name: "Leaky shop", To: "leaky-shop.com", What: "pages", Sev: 1, Title: "made up", Sites: 9, Open: 10, Size: 40000, Up: 9e5, Known: known}, {X: "calm@x", Name: "Calm", To: "calm.dev", What: "nonsense", Sev: 3}, nil}}
	}
	if _, err := w.Hear(rep(false), now); !errors.Is(err, ErrWait) {
		t.Fatal("it wasn't allowed yet: ", err)
	}
	if v := w.View(now); v.Addon.State != "waiting" || v.Addon.Code != "AB12" || len(v.Exts[0].Rows) > 0 {
		t.Fatalf("%+v", v.Addon)
	}
	if _, err := w.Hear(Report{Key: strings.Repeat("ffff", 8)}, now+1000); !errors.Is(err, ErrWait) || w.wait.code != "AB12" {
		t.Error("a second one took the place of the first")
	}
	if w.Do("allow", "FFFF", true, now) == nil {
		t.Error("allowed the wrong code")
	}
	if err := w.Do("allow", "AB12", true, now); err != nil {
		t.Fatal(err)
	}
	if a, err := w.Hear(Report{Key: key}, now); err != nil || !a.Again {
		t.Error("it should ask for the whole list: ", a, err)
	}
	if _, err := w.Hear(rep(false), now); err != nil {
		t.Fatal(err)
	}
	v := w.View(now)
	r := v.Exts[0].Rows[0]
	if v.Exts[0].Name != "Leaky shop" || r.Sev != 3 || r.Title == "made up" || r.Flag == "" {
		t.Fatalf("%+v", r)
	}
	n := func() (n int) {
		for _, f := range h.Flags().List() {
			if f.Rule == "browser-ext" && !f.Known {
				n++
			}
		}
		return
	}
	if n() != 1 {
		t.Fatalf("%d flags, want the one", n())
	}
	h.Flags().SetKnown(r.Flag, true)
	w.FlagKnown(r.Flag, true)
	if a, _ := w.Hear(rep(false), now); !a.Known["shop@x leaky-shop.com"] {
		t.Error("the add-on wasn't told")
	}
	w.Hear(rep(true), now)
	if n() != 0 || !w.View(now).Exts[0].Rows[0].Known && !w.View(now).Exts[1].Rows[0].Known {
		t.Error("it should stay known")
	}
	w.save()
	if x := New(h, ""); len(x.k.Rows) != 2 || x.k.Key == key {
		t.Error("kept wrongly")
	}
	w.Do("forget", "", false, now)
	if _, err := w.Hear(rep(false), now); !errors.Is(err, ErrWait) {
		t.Error("disconnected means disconnected")
	}
}
