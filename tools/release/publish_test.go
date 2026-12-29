package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// hub stands in for GitHub: one release that starts as a draft.
type hub struct {
	d       draft
	files   map[int64][]byte
	body    string
	latest  bool
	next    int64
	private int // requests without a sign-in to places that need one
}

func (g *hub) add(name string, b []byte) {
	g.next++
	h := sha256.Sum256(b)
	g.files[g.next] = b
	g.d.Assets = append(g.d.Assets, asset{g.next, name, "sha256:" + hex.EncodeToString(h[:])})
}

func (g *hub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	const api, pub = "/repos/me/it/releases", "/me/it/releases/latest/download/"
	if name, ok := strings.CutPrefix(r.URL.Path, pub); ok {
		for _, a := range g.d.Assets {
			if a.Name == name && !g.d.Draft && g.latest {
				w.Write(g.files[a.ID])
				return
			}
		}
		http.Error(w, "{}", 404)
		return
	}
	if r.Header.Get("Authorization") != "Bearer tok" {
		g.private++
		http.Error(w, "{}", 401)
		return
	}
	id, _ := strconv.ParseInt(filepath.Base(r.URL.Path), 10, 64)
	switch {
	case r.Method == "GET" && r.URL.Path == api:
		json.NewEncoder(w).Encode([]draft{{ID: 1, Tag: "v0.1.0"}, g.d})
	case r.Method == "GET" && g.files[id] != nil:
		w.Write(g.files[id])
	case r.Method == "DELETE" && g.files[id] != nil:
		for i, a := range g.d.Assets {
			if a.ID == id {
				g.d.Assets = append(g.d.Assets[:i:i], g.d.Assets[i+1:]...)
				break
			}
		}
		w.WriteHeader(204)
	case r.Method == "POST" && r.URL.Path == "/up":
		b, _ := io.ReadAll(r.Body)
		g.add(r.URL.Query().Get("name"), b)
		fmt.Fprint(w, "{}")
	case r.Method == "PATCH" && id == g.d.ID:
		var b struct {
			Draft  bool   `json:"draft"`
			Pre    bool   `json:"prerelease"`
			Latest string `json:"make_latest"`
			Body   string `json:"body"`
		}
		json.NewDecoder(r.Body).Decode(&b)
		g.d.Draft, g.body, g.latest = b.Draft, b.Body, b.Latest == "true" && !b.Pre
		fmt.Fprint(w, "{}")
	default:
		http.Error(w, `{"message":"Not Found"}`, 404)
	}
}

func setUp(t *testing.T) (*hub, *shop, ed25519.PublicKey, string) {
	pub, key, _ := ed25519.GenerateKey(rand.Reader)
	k := keyFile{Public: pub, Salt: make([]byte, 16), Rounds: 1000, Nonce: make([]byte, 12)}
	c, _ := lock("a long passphrase", &k)
	k.Box = c.Seal(nil, k.Nonce, key.Seed(), pub)
	text, _ := json.Marshal(k)
	root := t.TempDir()
	put := func(name, s string) {
		p := filepath.Join(root, filepath.FromSlash(name))
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(s), 0o644)
	}
	put("internal/update/update.go", `updateKeys = "`+base64.StdEncoding.EncodeToString(pub)+`"`)
	put("docs/changes/0.2.0.md", "- Faster.\r\n- Smaller.\r\n\r\n**More**\r\n- Not in the short list\r\n")
	exe := []byte("a program")
	h := sha256.Sum256(exe)
	g := &hub{files: map[int64][]byte{}, next: 100}
	srv := httptest.NewServer(g)
	t.Cleanup(srv.Close)
	g.d = draft{ID: 2, Tag: "v0.2.0", Draft: true, Commit: "abc", Upload: srv.URL + "/up{?name,label}"}
	g.add("LookyLook.exe", exe)
	return g, &shop{api: srv.URL, site: srv.URL, repo: "me/it", token: "tok", key: string(text), pass: "a long passphrase\n", root: root, commit: "abc", out: io.Discard}, pub, hex.EncodeToString(h[:])
}

func TestPublish(t *testing.T) {
	g, s, pub, sum := setUp(t)
	g.add("update.json", []byte("left over"))
	if err := s.publish("v0.2.0", sum); err != nil {
		t.Fatal(err)
	}
	if g.d.Draft || !g.latest || len(g.d.Assets) != 3 || g.private != 0 {
		t.Fatalf("%+v", g)
	}
	dir := t.TempDir()
	for _, a := range g.d.Assets {
		os.WriteFile(filepath.Join(dir, a.Name), g.files[a.ID], 0o644)
	}
	if err := check(base64.StdEncoding.EncodeToString(pub), dir); err != nil {
		t.Fatal(err)
	}
	var r release
	b, _ := os.ReadFile(filepath.Join(dir, "update.json"))
	json.Unmarshal(b, &r)
	if r.Version != "0.2.0" || len(r.Notes) != 2 || r.Notes[1] != "Smaller." || !strings.Contains(g.body, "**More**") {
		t.Fatalf("%+v %q", r, g.body)
	}
	if err := s.publish("v0.2.0", sum); err == nil || !strings.Contains(err.Error(), "out already") {
		t.Fatal(err)
	}
}

func TestNothingIsPublishedWhenSomethingIsWrong(t *testing.T) {
	for name, spoil := range map[string]func(*hub, *shop){
		"another program in the draft": func(g *hub, s *shop) { g.files[101] = []byte("a bad program") },
		"another commit":               func(g *hub, s *shop) { g.d.Commit = "def" },
		"wrong passphrase":             func(g *hub, s *shop) { s.pass = "something else" },
		"no key":                       func(g *hub, s *shop) { s.key = "" },
		"a key nobody trusts":          func(g *hub, s *shop) { os.WriteFile(filepath.Join(s.root, "internal/update/update.go"), nil, 0o644) },
		"no text":                      func(g *hub, s *shop) { os.Remove(filepath.Join(s.root, "docs/changes/0.2.0.md")) },
		"text without a list": func(g *hub, s *shop) {
			os.WriteFile(filepath.Join(s.root, "docs/changes/0.2.0.md"), []byte("Hello"), 0o644)
		},
		"no draft": func(g *hub, s *shop) { g.d.Tag = "v0.3.0" },
	} {
		g, s, _, sum := setUp(t)
		spoil(g, s)
		err := s.publish("v0.2.0", sum)
		if err == nil || !g.d.Draft || len(g.d.Assets) != 1 {
			t.Errorf("%s: %v, %+v", name, err, g.d)
		}
		if err != nil && strings.Contains(err.Error(), "something else") {
			t.Errorf("%s: the passphrase is in the message", name)
		}
	}
}
