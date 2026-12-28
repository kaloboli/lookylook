package app

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"

	"lookylook/internal/model"
)

// Finding, fetching and checking a new version. Putting it in place is up to
// each system, see win_update.go.
//
// A release carries update.json, which names the version and the fingerprint of
// each file, and update.json.sig, its signature. The private key is not kept on
// GitHub, so getting into the GitHub account isn't enough to reach anyone's PC.

var (
	updateFrom = "https://github.com/kaloboli/lookylook"                                                     // the repository's address, such as https://github.com/someone/lookylook
	updateKeys = "63fZ/bww4q5SXKPgfQdKVcjI2/ue52REOAhml2G/+2k=,0xeaGCtb+babGv1Z6/PfImHR/HTnMTkoXTGscyfPVpM=" // public keys that may sign, base64, separated by commas: the one in use and a spare
)

const (
	updateMark = "lookylook update v1\n" // signed along with the text, so a signature fits nothing else
	updateMost = 200 << 20
)

type release struct {
	App     string             `json:"app"`
	Version string             `json:"version"`
	Notes   []string           `json:"notes"`
	Files   map[string]relFile `json:"files"` // by system, such as windows-amd64
}

type relFile struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
	Sum  string `json:"sha256"`
}

type updateState struct {
	Can     bool     `json:"can"` // this copy knows where to look and whom to trust
	Stage   string   `json:"stage"`
	Version string   `json:"version,omitempty"` // the newer one, when there is one
	Notes   []string `json:"notes,omitempty"`
	Checked int64    `json:"checked,omitempty"`
	Err     string   `json:"err,omitempty"`
}

type Updater struct {
	mu     sync.Mutex
	st     updateState
	rel    *release
	from   string
	keys   []ed25519.PublicKey
	http   *http.Client
	dir    func() (string, error)     // an empty folder that only administrators can change
	apply  func(file, v string) error // puts the checked file in place; nil where that can't be done
	failed func() string              // why the last switch didn't work, told once
	tell   func(updateState)
}

func NewUpdater(tell func(updateState)) *Updater {
	u := &Updater{from: strings.TrimRight(updateFrom, "/"), http: &http.Client{}, tell: tell}
	for _, k := range strings.Split(updateKeys, ",") {
		if b, err := base64.StdEncoding.DecodeString(strings.TrimSpace(k)); err == nil && len(b) == ed25519.PublicKeySize {
			u.keys = append(u.keys, b)
		}
	}
	u.st = updateState{Can: u.from != "" && len(u.keys) > 0, Stage: "idle"}
	return u
}

func (u *Updater) State() updateState {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.st
}

func (u *Updater) set(f func(*updateState)) {
	u.mu.Lock()
	f(&u.st)
	s := u.st
	u.mu.Unlock()
	if u.tell != nil {
		u.tell(s)
	}
}

// begin claims the updater for one job at a time.
func (u *Updater) begin(stage string) error {
	u.mu.Lock()
	if !u.st.Can {
		u.mu.Unlock()
		return errors.New("This copy of LookyLook can't look for updates")
	}
	if u.st.Stage != "idle" {
		u.mu.Unlock()
		return errors.New("Already busy with that")
	}
	u.st.Stage, u.st.Err = stage, ""
	s := u.st
	u.mu.Unlock()
	if u.tell != nil {
		u.tell(s)
	}
	return nil
}

// Run looks for a new version shortly after the start and once a day, as long as the person wants that.
func (u *Updater) Run(on func() bool, stop <-chan struct{}) {
	if !u.State().Can {
		return
	}
	t := time.NewTimer(2 * time.Minute)
	defer t.Stop()
	for {
		select {
		case <-stop:
			return
		case <-t.C:
			next := 24 * time.Hour
			if !on() {
				next = 5 * time.Minute // ask again soon, in case it gets switched on
			} else if err := u.Check(); err != nil {
				log.Printf("update check: %v", err)
				next = time.Hour
			}
			t.Reset(next)
		}
	}
}

var (
	relVersion = regexp.MustCompile(`^\d{1,4}(\.\d{1,4}){1,3}$`)
	relName    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,80}$`)
)

func (u *Updater) get(ctx context.Context, url string) (io.ReadCloser, error) {
	r, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, err
	}
	r.Header.Set("User-Agent", "LookyLook")
	a, err := u.http.Do(r)
	if err != nil {
		return nil, errors.New("Couldn't reach GitHub")
	}
	if a.StatusCode != 200 {
		a.Body.Close()
		if a.StatusCode == 404 {
			return nil, errors.New("No release was found")
		}
		return nil, fmt.Errorf("GitHub answered with an error (%d)", a.StatusCode)
	}
	return a.Body, nil
}

func (u *Updater) small(ctx context.Context, url string) ([]byte, error) {
	b, err := u.get(ctx, url)
	if err != nil {
		return nil, err
	}
	defer b.Close()
	return io.ReadAll(io.LimitReader(b, 64<<10))
}

// readRelease accepts a release only if one of the keys signed exactly this text.
func readRelease(text, sig []byte, keys []ed25519.PublicKey) (*release, error) {
	bad := errors.New("The release isn't signed by LookyLook's maker, so it was refused")
	s, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(sig)))
	if err != nil {
		return nil, bad
	}
	ok := false
	for _, k := range keys {
		ok = ok || ed25519.Verify(k, append([]byte(updateMark), text...), s)
	}
	if !ok {
		return nil, bad
	}
	var r release
	if err := json.Unmarshal(text, &r); err != nil || r.App != "lookylook" || !relVersion.MatchString(r.Version) {
		return nil, errors.New("The release can't be read")
	}
	for _, f := range r.Files {
		if b, err := hex.DecodeString(f.Sum); err != nil || len(b) != sha256.Size || !relName.MatchString(f.Name) || f.Size <= 0 || f.Size > updateMost {
			return nil, errors.New("The release can't be read")
		}
	}
	return &r, nil
}

// Check asks GitHub which version is the latest.
func (u *Updater) Check() error {
	if err := u.begin("checking"); err != nil {
		return err
	}
	r, err := u.latest()
	u.set(func(s *updateState) {
		s.Stage = "idle"
		if err != nil {
			s.Err = err.Error()
			return
		}
		s.Checked, s.Version, s.Notes = time.Now().UnixMilli(), "", nil
		if r != nil {
			s.Version, s.Notes = r.Version, r.Notes
		}
		u.rel = r
	})
	return err
}

// latest is the newest release, or nil when this copy is up to date.
func (u *Updater) latest() (*release, error) {
	ctx, done := context.WithTimeout(context.Background(), 30*time.Second)
	defer done()
	at := u.from + "/releases/latest/download/update.json"
	text, err := u.small(ctx, at)
	if err != nil {
		return nil, err
	}
	sig, err := u.small(ctx, at+".sig")
	if err != nil {
		return nil, err
	}
	r, err := readRelease(text, sig, u.keys)
	if err != nil {
		return nil, err
	}
	if _, ok := r.Files[runtime.GOOS+"-"+runtime.GOARCH]; !ok || !newer(r.Version, model.Version) {
		return nil, nil
	}
	return r, nil
}

// Install fetches the release found before, checks it and hands it over.
func (u *Updater) Install() error {
	u.mu.Lock()
	r := u.rel
	u.mu.Unlock()
	if r == nil {
		return errors.New("There is no newer version")
	}
	if u.apply == nil {
		return errors.New("This copy can't replace itself. Get the new version from GitHub")
	}
	if err := u.begin("fetching"); err != nil {
		return err
	}
	file, err := u.fetch(r)
	if err == nil {
		u.set(func(s *updateState) { s.Stage = "switching" })
		err = u.apply(file, r.Version)
	}
	if err != nil {
		if file != "" {
			os.Remove(file)
		}
		log.Printf("update to %s: %v", r.Version, err)
		u.set(func(s *updateState) { s.Stage, s.Err = "idle", err.Error() })
		return err
	}
	// The new version closes this one. Still being here later means it didn't come up.
	time.AfterFunc(100*time.Second, func() {
		why := ""
		if u.failed != nil {
			why = u.failed()
		}
		u.set(func(s *updateState) {
			s.Stage, s.Err = "idle", model.FirstNonEmpty(why, "The new version didn't start, so this one carries on")
		})
	})
	return nil
}

func (u *Updater) fetch(r *release) (string, error) {
	f := r.Files[runtime.GOOS+"-"+runtime.GOARCH]
	dir, err := u.dir()
	if err != nil {
		return "", err
	}
	ctx, done := context.WithTimeout(context.Background(), 20*time.Minute)
	defer done()
	b, err := u.get(ctx, u.from+"/releases/download/v"+r.Version+"/"+f.Name)
	if err != nil {
		return "", err
	}
	defer b.Close()
	at := filepath.Join(dir, "next.exe")
	w, err := os.OpenFile(at, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o755)
	if err != nil {
		return "", errors.New("Couldn't save the new version")
	}
	sum := sha256.New()
	n, err := io.Copy(io.MultiWriter(w, sum), io.LimitReader(b, f.Size+1))
	if e := w.Close(); err == nil {
		err = e
	}
	switch {
	case err != nil:
		err = errors.New("The download broke off. Try again")
	case n != f.Size || !strings.EqualFold(hex.EncodeToString(sum.Sum(nil)), f.Sum):
		err = errors.New("The download isn't what the maker signed, so it was deleted")
	}
	if err != nil {
		os.Remove(at)
		return "", err
	}
	return at, nil
}

func newer(a, b string) bool {
	x, y := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(x) || i < len(y); i++ {
		var m, n int
		if i < len(x) {
			fmt.Sscan(x[i], &m)
		}
		if i < len(y) {
			fmt.Sscan(y[i], &n)
		}
		if m != n {
			return m > n
		}
	}
	return false
}
