// Release makes signing keys, signs releases and publishes them. GitHub runs
// publish; the rest is for the maintainer's own computer.
//
//	go run . key lookylook.key                                  make a key, asks for a passphrase
//	go run . sign lookylook.key LookyLook.exe 0.5.7 notes.txt    write update.json and update.json.sig beside the program
//	go run . publish v0.5.7 SHA256                              sign the draft on GitHub and publish it, see publish.go
//	go run . check PUBLICKEY folder                            check a folder the way LookyLook does
package main

import (
	"bufio"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ed25519"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	mark   = "lookylook update v1\n" // the same as updateMark in internal/update/update.go
	rounds = 1_000_000
)

type keyFile struct {
	About  string `json:"about"`
	Public []byte `json:"public"`
	Salt   []byte `json:"salt"`
	Rounds int    `json:"rounds"`
	Nonce  []byte `json:"nonce"`
	Box    []byte `json:"box"`
}

type relFile struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
	Sum  string `json:"sha256"`
}

type release struct {
	App     string             `json:"app"`
	Version string             `json:"version"`
	Notes   []string           `json:"notes"`
	Files   map[string]relFile `json:"files"`
}

var in = bufio.NewReader(os.Stdin)

func ask(q string) (string, error) {
	fmt.Fprint(os.Stderr, q)
	show := hide()
	s, err := in.ReadString('\n')
	show()
	fmt.Fprintln(os.Stderr)
	if err != nil && s == "" {
		return "", errors.New("nothing was typed")
	}
	return strings.TrimRight(s, "\r\n"), nil
}

func lock(pass string, k *keyFile) (cipher.AEAD, error) {
	b, err := pbkdf2.Key(sha256.New, pass, k.Salt, k.Rounds, 32)
	if err != nil {
		return nil, err
	}
	c, err := aes.NewCipher(b)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(c)
}

func makeKey(at string) error {
	if _, err := os.Stat(at); err == nil {
		return errors.New(at + " exists already. A lost key can't be replaced, so nothing is written over it")
	}
	pass, err := ask("A passphrase of at least 12 letters (it doesn't show): ")
	if err != nil {
		return err
	}
	if len(pass) < 12 {
		return errors.New("that is too short")
	}
	if again, err := ask("Once more: "); err != nil || again != pass {
		return errors.New("those two differ")
	}
	pub, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return err
	}
	k := keyFile{About: "LookyLook release key, locked with a passphrase. Keep it off GitHub and keep a copy somewhere safe.", Public: pub, Salt: make([]byte, 16), Rounds: rounds, Nonce: make([]byte, 12)}
	rand.Read(k.Salt)
	rand.Read(k.Nonce)
	g, err := lock(pass, &k)
	if err != nil {
		return err
	}
	k.Box = g.Seal(nil, k.Nonce, key.Seed(), pub)
	b, _ := json.MarshalIndent(k, "", "  ")
	if err := os.WriteFile(at, append(b, '\n'), 0o600); err != nil {
		return err
	}
	fmt.Printf("Written to %s. The public half, which goes into LookyLook:\n%s\n", at, base64.StdEncoding.EncodeToString(pub))
	return nil
}

func parseKey(b []byte) (*keyFile, error) {
	var k keyFile
	if err := json.Unmarshal(b, &k); err != nil || k.Rounds < 1000 || len(k.Nonce) != 12 {
		return nil, errors.New("that isn't a key file")
	}
	return &k, nil
}

func (k *keyFile) open(pass string) (ed25519.PrivateKey, error) {
	g, err := lock(pass, k)
	if err != nil {
		return nil, err
	}
	seed, err := g.Open(nil, k.Nonce, k.Box, k.Public)
	if err != nil || len(seed) != ed25519.SeedSize {
		return nil, errors.New("wrong passphrase, or a damaged key file")
	}
	return ed25519.NewKeyFromSeed(seed), nil
}

func fingerprint(at string) (int64, string, error) {
	b, err := os.ReadFile(at)
	if err != nil {
		return 0, "", err
	}
	s := sha256.Sum256(b)
	return int64(len(b)), hex.EncodeToString(s[:]), nil
}

func sign(key, exe, version, notes string) error {
	n, sum, err := fingerprint(exe)
	if err != nil {
		return err
	}
	t, err := os.ReadFile(notes)
	if err != nil {
		return err
	}
	r := release{App: "lookylook", Version: strings.TrimPrefix(version, "v"), Files: map[string]relFile{"windows-amd64": {filepath.Base(exe), n, sum}}}
	for _, l := range strings.Split(string(t), "\n") {
		if l = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(l), "- ")); l != "" {
			r.Notes = append(r.Notes, l)
		}
	}
	fmt.Fprintf(os.Stderr, "Signing %s, version %s\n%d bytes, sha256 %s\n", exe, r.Version, n, sum)
	b, err := os.ReadFile(key)
	if err != nil {
		return err
	}
	kf, err := parseKey(b)
	if err != nil {
		return err
	}
	pass, err := ask("Passphrase: ")
	if err != nil {
		return err
	}
	k, err := kf.open(pass)
	if err != nil {
		return err
	}
	text, sig := seal(k, r)
	at := filepath.Join(filepath.Dir(exe), "update.json")
	return errors.Join(os.WriteFile(at, text, 0o644), os.WriteFile(at+".sig", sig, 0o644))
}

func check(pub, dir string) error {
	k, err := base64.StdEncoding.DecodeString(pub)
	if err != nil || len(k) != ed25519.PublicKeySize {
		return errors.New("that isn't a public key")
	}
	text, err := os.ReadFile(filepath.Join(dir, "update.json"))
	if err != nil {
		return err
	}
	b, err := os.ReadFile(filepath.Join(dir, "update.json.sig"))
	if err != nil {
		return err
	}
	sig, _ := base64.StdEncoding.DecodeString(strings.TrimSpace(string(b)))
	if !ed25519.Verify(k, append([]byte(mark), text...), sig) {
		return errors.New("the signature is wrong")
	}
	var r release
	if err := json.Unmarshal(text, &r); err != nil {
		return err
	}
	for sys, f := range r.Files {
		n, sum, err := fingerprint(filepath.Join(dir, f.Name))
		if err != nil {
			return err
		}
		if n != f.Size || sum != f.Sum {
			return errors.New(f.Name + " isn't the file that was signed")
		}
		fmt.Printf("%s, version %s for %s: all right\n", f.Name, r.Version, sys)
	}
	return nil
}

func main() {
	a := os.Args[1:]
	err := errors.New("use it as: key FILE, or sign KEYFILE PROGRAM VERSION NOTES, or publish TAG SHA256, or check PUBLICKEY FOLDER")
	switch {
	case len(a) == 2 && a[0] == "key":
		err = makeKey(a[1])
	case len(a) == 5 && a[0] == "sign":
		err = sign(a[1], a[2], a[3], a[4])
	case len(a) == 3 && a[0] == "publish":
		s := &shop{api: "https://api.github.com", site: "https://github.com", repo: os.Getenv("GITHUB_REPOSITORY"), token: os.Getenv("GH_TOKEN"),
			key: os.Getenv("LOOKYLOOK_KEY"), pass: os.Getenv("LOOKYLOOK_PASSPHRASE"), root: filepath.Join("..", ".."), commit: os.Getenv("GITHUB_SHA"), wait: 5 * time.Second, out: os.Stdout}
		err = s.publish(a[1], a[2])
	case len(a) == 3 && a[0] == "check":
		err = check(a[1], a[2])
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "Stopped:", err)
		os.Exit(1)
	}
}
