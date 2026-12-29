package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Publish runs on GitHub, as the last job of the Release workflow. It signs the
// draft that the job before it built and makes it public. The key and its
// passphrase come from the environment called release, which only gives them to
// the main branch, once the maintainer has approved.

const most = 200 << 20

type shop struct {
	api, site, repo string
	token           string
	key, pass       string
	root            string // of the source
	commit          string
	wait            time.Duration
	out             io.Writer
}

type asset struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	Digest string `json:"digest"`
}

type draft struct {
	ID     int64   `json:"id"`
	Tag    string  `json:"tag_name"`
	Draft  bool    `json:"draft"`
	Commit string  `json:"target_commitish"`
	Upload string  `json:"upload_url"`
	Assets []asset `json:"assets"`
}

// call talks to GitHub. Without a kind of its own the answer is JSON.
func (s *shop) call(method, at, accept string, body []byte, signedIn bool) ([]byte, error) {
	r, err := http.NewRequest(method, at, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	if signedIn {
		r.Header.Set("Authorization", "Bearer "+s.token)
	}
	r.Header.Set("Accept", accept)
	r.Header.Set("Content-Type", "application/octet-stream")
	a, err := (&http.Client{Timeout: 5 * time.Minute}).Do(r)
	if err != nil {
		return nil, err
	}
	defer a.Body.Close()
	b, err := io.ReadAll(io.LimitReader(a.Body, most+1))
	switch {
	case err != nil:
		return nil, err
	case len(b) > most:
		return nil, errors.New("the answer is far too big")
	case a.StatusCode/100 != 2:
		var m struct{ Message string }
		json.Unmarshal(b, &m)
		return nil, fmt.Errorf("GitHub refused to %s %s: %d %s", method, r.URL.Path, a.StatusCode, m.Message)
	}
	return b, nil
}

func (s *shop) ask(method, path string, body []byte, v any) error {
	b, err := s.call(method, s.api+"/repos/"+s.repo+path, "application/vnd.github+json", body, true)
	if err != nil || v == nil {
		return err
	}
	return json.Unmarshal(b, v)
}

// words reads what changed. The list at the top is what LookyLook shows beside
// Update; the whole text goes on the release page.
func words(root, v string) (short []string, page string, err error) {
	name := "docs/changes/" + v + ".md"
	b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
	if err != nil {
		return nil, "", errors.New(name + " is missing, so there is nothing to say about this version")
	}
	page = strings.TrimSpace(strings.ReplaceAll(string(b), "\r\n", "\n"))
	for _, l := range strings.Split(page, "\n") {
		if !strings.HasPrefix(l, "- ") {
			break
		}
		short = append(short, strings.TrimSpace(l[2:]))
	}
	if len(short) == 0 {
		return nil, "", errors.New(name + " has to start with a short list of what is new")
	}
	return short, page, nil
}

// unlock opens the key, and makes sure it's one that LookyLook listens to.
func (s *shop) unlock() (ed25519.PrivateKey, error) {
	if s.key == "" || s.pass == "" {
		return nil, errors.New("the environment release has no LOOKYLOOK_KEY or no LOOKYLOOK_PASSPHRASE")
	}
	k, err := parseKey([]byte(s.key))
	if err != nil {
		return nil, errors.New("LOOKYLOOK_KEY isn't the text of a key file")
	}
	src, err := os.ReadFile(filepath.Join(s.root, "internal", "update", "update.go"))
	if err != nil {
		return nil, err
	}
	if !bytes.Contains(src, []byte(base64.StdEncoding.EncodeToString(k.Public))) {
		return nil, errors.New("LOOKYLOOK_KEY isn't a key that LookyLook trusts")
	}
	return k.open(strings.TrimRight(s.pass, "\r\n"))
}

// publish signs and publishes the draft with this tag. sum is the fingerprint
// of the program as the build job made it.
func (s *shop) publish(tag, sum string) error {
	v := strings.TrimPrefix(tag, "v")
	short, page, err := words(s.root, v)
	if err != nil {
		return err
	}
	key, err := s.unlock()
	if err != nil {
		return err
	}
	var all []draft
	if err := s.ask("GET", "/releases?per_page=100", nil, &all); err != nil {
		return err
	}
	var d draft
	for _, r := range all {
		if r.Tag != tag {
			continue
		}
		if !r.Draft {
			return errors.New(tag + " is out already")
		}
		if d.ID != 0 {
			return errors.New("there are two drafts of " + tag)
		}
		d = r
	}
	if d.ID == 0 {
		return errors.New("there is no draft of " + tag)
	}
	if d.Commit != s.commit {
		return errors.New("the draft was built from another commit")
	}
	var exe asset
	for _, a := range d.Assets {
		if a.Name == "LookyLook.exe" {
			exe = a
		}
	}
	one := func(id int64) string { return "/releases/assets/" + strconv.FormatInt(id, 10) }
	file, err := s.call("GET", s.api+"/repos/"+s.repo+one(exe.ID), "application/octet-stream", nil, true)
	if err != nil {
		return err
	}
	if h := sha256.Sum256(file); hex.EncodeToString(h[:]) != sum {
		return errors.New("LookyLook.exe in the draft isn't the one that was built, so nothing was signed")
	}
	text, sig := seal(key, release{App: "lookylook", Version: v, Notes: short, Files: map[string]relFile{"windows-amd64": {exe.Name, int64(len(file)), sum}}})

	up, _, _ := strings.Cut(d.Upload, "{")
	for _, f := range []struct {
		name string
		b    []byte
	}{{"update.json", text}, {"update.json.sig", sig}} {
		for _, a := range d.Assets { // from a run that was broken off
			if a.Name == f.name {
				if err := s.ask("DELETE", one(a.ID), nil, nil); err != nil {
					return err
				}
			}
		}
		if _, err := s.call("POST", up+"?name="+url.QueryEscape(f.name), "application/vnd.github+json", f.b, true); err != nil {
			return err
		}
	}
	b, _ := json.Marshal(map[string]any{"name": "LookyLook " + v, "body": page, "draft": false, "prerelease": false, "make_latest": "true"})
	if err := s.ask("PATCH", "/releases/"+strconv.FormatInt(d.ID, 10), b, nil); err != nil {
		return err
	}
	for i := 0; ; i++ {
		if err = s.see(text, sig, sum); err == nil {
			break
		}
		if i == 9 {
			return fmt.Errorf("%s is published, but reading it back went wrong: %w", tag, err)
		}
		time.Sleep(s.wait)
	}
	fmt.Fprintf(s.out, "LookyLook %s is out, sha256 %s\n", v, sum)
	return nil
}

// see reads the release the way every copy of LookyLook does.
func (s *shop) see(text, sig []byte, sum string) error {
	get := func(name string) ([]byte, error) {
		return s.call("GET", s.site+"/"+s.repo+"/releases/latest/download/"+name, "*/*", nil, false)
	}
	if b, err := get("update.json"); err != nil {
		return err
	} else if !bytes.Equal(b, text) {
		return errors.New("update.json isn't the one that was signed")
	}
	if b, err := get("update.json.sig"); err != nil {
		return err
	} else if !bytes.Equal(b, sig) {
		return errors.New("the signature isn't the new one")
	}
	b, err := get("LookyLook.exe")
	if err != nil {
		return err
	}
	if h := sha256.Sum256(b); hex.EncodeToString(h[:]) != sum {
		return errors.New("LookyLook.exe isn't the one that was signed")
	}
	return nil
}

// seal gives the text of update.json and its signature.
func seal(k ed25519.PrivateKey, r release) (text, sig []byte) {
	text, _ = json.MarshalIndent(r, "", "  ")
	return text, []byte(base64.StdEncoding.EncodeToString(ed25519.Sign(k, append([]byte(mark), text...))) + "\n")
}
