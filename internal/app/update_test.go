package app

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"lookylook/internal/model"
)

func TestNewer(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{{"1.5.4", "1.5.3", true}, {"1.5.3", "1.5.3", false}, {"1.5.10", "1.5.9", true}, {"1.6", "1.5.9", true}, {"1.5", "1.5.0", false}, {"1.5.2", "1.5.3", false}} {
		if newer(c.a, c.b) != c.want {
			t.Errorf("newer(%s, %s) is %v", c.a, c.b, !c.want)
		}
	}
}

// shop is a stand-in for the releases page. Each test spoils one thing.
type shop struct {
	pub  ed25519.PublicKey
	key  ed25519.PrivateKey
	exe  []byte
	rel  release
	cut  bool   // break off halfway through the file
	sent []byte // what is served as the file, if not exe
	mark string
	asks []string
}

func newShop(v string) *shop {
	pub, key, _ := ed25519.GenerateKey(nil)
	exe := []byte(strings.Repeat("a new LookyLook ", 5000))
	sum := sha256.Sum256(exe)
	return &shop{pub: pub, key: key, exe: exe, mark: updateMark, rel: release{App: "lookylook", Version: v, Notes: []string{"Faster."},
		Files: map[string]relFile{runtime.GOOS + "-" + runtime.GOARCH: {Name: "LookyLook.exe", Size: int64(len(exe)), Sum: hex.EncodeToString(sum[:])}}}}
}

func (s *shop) open(t *testing.T) *Updater {
	text, _ := json.Marshal(s.rel)
	sig := base64.StdEncoding.EncodeToString(ed25519.Sign(s.key, append([]byte(s.mark), text...)))
	m := http.NewServeMux()
	m.HandleFunc("/r/releases/latest/download/update.json", func(w http.ResponseWriter, r *http.Request) {
		s.asks = append(s.asks, r.Header.Get("User-Agent"))
		w.Write(text)
	})
	m.HandleFunc("/r/releases/latest/download/update.json.sig", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(sig + "\n")) })
	m.HandleFunc("/r/releases/download/v"+s.rel.Version+"/LookyLook.exe", func(w http.ResponseWriter, r *http.Request) {
		b := s.exe
		if s.sent != nil {
			b = s.sent
		}
		if s.cut {
			w.Header().Set("Content-Length", "75000")
			w.Write(b[:len(b)/2])
			panic(http.ErrAbortHandler)
		}
		w.Write(b)
	})
	sv := httptest.NewServer(m)
	t.Cleanup(sv.Close)
	d := t.TempDir()
	u := NewUpdater(nil)
	u.from, u.keys, u.st.Can = sv.URL+"/r", []ed25519.PublicKey{s.pub}, true
	u.dir = func() (string, error) { return d, nil }
	return u
}

func TestUpdateIsFetchedAndHandedOver(t *testing.T) {
	s := newShop("99.0")
	u := s.open(t)
	var got []byte
	u.apply = func(f, v string) error {
		got, _ = os.ReadFile(f)
		if v != "99.0" {
			t.Errorf("version %s", v)
		}
		return nil
	}
	if err := u.Install(); err == nil {
		t.Fatal("installed before anything was found")
	}
	if err := u.Check(); err != nil {
		t.Fatal(err)
	}
	if st := u.State(); st.Version != "99.0" || len(st.Notes) != 1 || st.Checked == 0 || st.Stage != "idle" {
		t.Fatalf("%+v", st)
	}
	if err := u.Install(); err != nil || string(got) != string(s.exe) {
		t.Fatalf("%v, %d bytes", err, len(got))
	}
	if u.State().Stage != "switching" || u.Install() == nil {
		t.Fatal("a second update started during the first")
	}
	if s.asks[0] != "LookyLook" {
		t.Fatalf("GitHub was told %q", s.asks[0])
	}
}

func TestUpdateRefusesWhatIsNotRight(t *testing.T) {
	file := func(s *shop, f func(*relFile)) {
		k := runtime.GOOS + "-" + runtime.GOARCH
		x := s.rel.Files[k]
		f(&x)
		s.rel.Files[k] = x
	}
	for name, c := range map[string]struct {
		v     string
		spoil func(*shop)
		check bool // whether checking alone already says no
	}{
		"another key":               {"99.0", func(s *shop) { _, s.key, _ = ed25519.GenerateKey(nil) }, true},
		"signed for something else": {"99.0", func(s *shop) { s.mark = "something else\n" }, true},
		"another program":           {"99.0", func(s *shop) { s.rel.App = "other" }, true},
		"odd version":               {"99.0", func(s *shop) { s.rel.Version = "99/../1" }, true},
		"a path for a name":         {"99.0", func(s *shop) { file(s, func(f *relFile) { f.Name = `..\evil.exe` }) }, true},
		"far too big":               {"99.0", func(s *shop) { file(s, func(f *relFile) { f.Size = 1 << 40 }) }, true},
		"another file":              {"99.0", func(s *shop) { s.sent = []byte(strings.Repeat("b", len(s.exe))) }, false},
		"a longer file":             {"99.0", func(s *shop) { s.sent = append(append([]byte{}, s.exe...), 'x') }, false},
		"a broken download":         {"99.0", func(s *shop) { s.cut = true }, false},
	} {
		s := newShop(c.v)
		c.spoil(s)
		u := s.open(t)
		u.apply = func(string, string) error { t.Errorf("%s: was handed over", name); return nil }
		err := u.Check()
		if c.check != (err != nil) {
			t.Errorf("%s: check said %v", name, err)
			continue
		}
		if err == nil {
			err = u.Install()
		}
		st := u.State()
		if err == nil || st.Err == "" || st.Stage != "idle" {
			t.Errorf("%s: %v, %+v", name, err, st)
		}
		d, _ := u.dir()
		if l, _ := filepath.Glob(filepath.Join(d, "*")); len(l) > 0 {
			t.Errorf("%s: left %v behind", name, l)
		}
	}
}

func TestOlderOrSameVersionIsNotOffered(t *testing.T) {
	for _, v := range []string{model.Version, "0.5.5"} {
		u := newShop(v).open(t)
		if err := u.Check(); err != nil || u.State().Version != "" || u.Install() == nil {
			t.Errorf("%s: %v %+v", v, err, u.State())
		}
	}
}

func TestSpareKeyWorks(t *testing.T) {
	s := newShop("99.0")
	u := s.open(t)
	first, _, _ := ed25519.GenerateKey(nil)
	u.keys = []ed25519.PublicKey{first, s.pub}
	if err := u.Check(); err != nil || u.State().Version != "99.0" {
		t.Fatal(err, u.State())
	}
}

func TestWithoutKeysNothingIsAsked(t *testing.T) {
	u := NewUpdater(nil)
	if updateFrom == "" && (u.State().Can || u.Check() == nil) {
		t.Fatal("asked without knowing whom to trust")
	}
}
