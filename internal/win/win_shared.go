//go:build windows

package win

import (
	"os"
	"path/filepath"
	"syscall"

	"lookylook/internal/decode"
)

type Guid struct {
	A    uint32
	B, C uint16
	D    [8]byte
}

func NewGuid(a uint32, b, c uint16, d [8]byte) Guid { return Guid{a, b, c, d} }

// FromUTF16 reads Windows' own text out of raw bytes.
func FromUTF16(b []byte) string {
	u := make([]uint16, len(b)/2)
	for i := range u {
		u[i] = decode.Le.Uint16(b[i*2:])
	}
	return syscall.UTF16ToString(append(u, 0))
}

func WindowsDir() string { return filepath.Dir(Sysdir) }

func FileExists(p string) bool { st, err := os.Stat(p); return err == nil && !st.IsDir() }

var ProcLocalFree = Kernel32.NewProc("LocalFree")
