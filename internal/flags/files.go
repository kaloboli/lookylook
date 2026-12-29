package flags

import (
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// OwnPath is this program's own file. It goes online only when asked to, and
// warning about itself would teach people to wave warnings through.
var OwnPath, _ = os.Executable()

var own struct {
	mu   sync.Mutex
	sum  string
	same map[string]bool // by path and Print
}

// Own says whether a file is this very program: the file that is running, the
// one an update just moved out of its way, or a copy with the same contents. A
// name proves nothing, so an older or a changed copy counts as a stranger.
func Own(path string) bool {
	if path == "" || OwnPath == "" {
		return false
	}
	if strings.EqualFold(path, OwnPath) || LeftByUpdate(path) {
		return true
	}
	a, err := os.Stat(path)
	if err != nil {
		return false
	}
	b, err := os.Stat(OwnPath)
	if err != nil || a.Size() != b.Size() {
		return false
	}
	own.mu.Lock()
	defer own.mu.Unlock()
	k := path + "|" + Print(path)
	if v, ok := own.same[k]; ok {
		return v
	}
	if own.sum == "" {
		own.sum = sum(OwnPath)
	}
	if own.same == nil {
		own.same = map[string]bool{}
	}
	s := sum(path)
	own.same[k] = s != "" && s == own.sum
	return own.same[k]
}

// LeftByUpdate says whether a file is the older LookyLook that an update keeps
// going for a moment: the program it renamed, or the copy that watches over the
// switch (see switchTo in internal/app/win_update.go).
func LeftByUpdate(path string) bool { return movedAside(path, OwnPath, os.Getenv("ProgramFiles")) }

// movedAside goes by the full path. Only administrators can put a file in that
// folder, so there it is enough.
func movedAside(path, self, programs string) bool {
	l, s := strings.ToLower(path), strings.ToLower(self)
	if !under(path, programs) {
		return false
	}
	if i := strings.LastIndex(s, `\`); i > 0 && l == s[:i]+`\update\previous.exe` {
		return true
	}
	return strings.HasPrefix(l, s+".") && strings.HasSuffix(l, ".old") && !strings.ContainsAny(l[len(s):], `\/`)
}

// StoreApp says whether a file was installed by the Microsoft Store or like it.
// Windows checks the signature of the whole package before it puts it there and
// lets nobody else write to it, so the files carry none of their own.
func StoreApp(path string) bool { return storeApp(path, os.Getenv("ProgramFiles")) }

func storeApp(path, programs string) bool {
	return programs != "" && under(path, programs+`\WindowsApps`)
}

func under(path, dir string) bool {
	return dir != "" && !strings.Contains(path, "..") && strings.HasPrefix(strings.ToLower(path), strings.ToLower(dir)+`\`)
}

func sum(path string) string {
	f, err := os.Open(filepath.Clean(path))
	if err != nil {
		return ""
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return ""
	}
	return string(h.Sum(nil))
}

// Print tells one version of a file from the next, the same way the publisher
// check does. Empty when the file can't be read.
func Print(path string) string {
	if path == "" {
		return ""
	}
	st, err := os.Stat(path)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%d-%d", st.Size(), st.ModTime().Unix())
}
