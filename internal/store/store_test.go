package store

import (
	"path/filepath"
	"testing"

	"lookylook/internal/model"
)

func TestNothingIsWrittenAfterClosing(t *testing.T) {
	dir := t.TempDir()
	st, err := NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	at := blockOf(1_760_000_400_000)
	for i := int64(0); i < 4; i++ {
		for s := int64(0); s < 200; s++ {
			st.Add(&model.Tick{T: at + i*blockMs + s*1000})
		}
	}
	st.Close()
	open, _ := filepath.Glob(filepath.Join(dir, "raw", "*", "*.tmp"))
	plain, _ := filepath.Glob(filepath.Join(dir, "raw", "*", "*.jsonl"))
	if len(open) != 0 || len(plain) != 1 {
		t.Errorf("%d blocks half packed and %d unpacked, want 0 and only the last", len(open), len(plain))
	}
}
