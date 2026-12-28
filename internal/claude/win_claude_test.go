//go:build windows

package claude

import (
	"bytes"
	"testing"
)

func TestSealOnWindows(t *testing.T) {
	k := []byte("sk-something-secret-0123456789")
	s, err := KeySealer.Seal(append([]byte(nil), k...))
	if err != nil || bytes.Contains(s, k) {
		t.Fatalf("seal: %v", err)
	}
	b, err := KeySealer.Unseal(s)
	if err != nil || !bytes.Equal(b, k) {
		t.Fatalf("unseal: %q %v", b, err)
	}
	if _, err := KeySealer.Unseal([]byte("not a sealed key")); err == nil {
		t.Fatal("nonsense was accepted")
	}
}
