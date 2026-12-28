package hub

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestBoardsAreKept(t *testing.T) {
	h, err := New(t.TempDir(), true)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(h.Close)
	if b := h.boards(); len(b) != 0 {
		t.Fatalf("a new folder already has an arrangement: %s", b)
	}
	for _, bad := range []string{"", "null", "[1]", `"x"`, `{"a":"` + strings.Repeat("x", 130<<10) + `"}`} {
		if h.KeepBoards(json.RawMessage(bad)) {
			t.Fatalf("kept %.20q", bad)
		}
	}
	const mine = `{"at":0,"list":[{"name":"Mine","panels":[]}]}`
	if !h.KeepBoards(json.RawMessage(mine)) {
		t.Fatal("not kept")
	}
	var v struct{ List []struct{ Name string } }
	if json.Unmarshal(h.boards(), &v); len(v.List) != 1 || v.List[0].Name != "Mine" {
		t.Fatalf("came back as %s", h.boards())
	}
}
