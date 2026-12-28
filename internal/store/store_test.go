package store

import (
	"path/filepath"
	"slices"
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

func TestFoldKeepsTheWorstOfEveryDrive(t *testing.T) {
	first := []model.DriveT{{N: "A", C: 40}, {N: "B", C: 35}}
	var f Fold
	for _, l := range [][]model.DriveT{nil, first, {{N: "A", C: 52}}, {{N: "C", C: 30}, {N: "B", C: 34}}} {
		f.Add(&model.Tick{T: 1000, DrvT: l, CpuT: float32(len(l)) * 30})
	}
	k := f.Done()
	if want := []model.DriveT{{N: "A", C: 52}, {N: "B", C: 35}, {N: "C", C: 30}}; !slices.Equal(k.DrvT, want) || k.CpuT != 60 {
		t.Errorf("got %v, %v", k.DrvT, k.CpuT)
	}
	if first[0].C != 40 {
		t.Error("changed a second it was only given to read")
	}
}
