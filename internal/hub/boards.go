package hub

import (
	"bytes"
	"encoding/json"
)

// How the Board is arranged is kept beside the recordings, so it survives a
// restart, an update and a cleared window. The page knows what a panel is and
// checks what it gets back; here it's only text of a sensible size.

const boardsFile = "boards.json"

func (h *Hub) boards() json.RawMessage {
	var b json.RawMessage
	h.store.LoadJSON(boardsFile, &b)
	return b
}

func (h *Hub) KeepBoards(b json.RawMessage) bool {
	if b = bytes.TrimSpace(b); len(b) == 0 || len(b) > 128<<10 || b[0] != '{' {
		return false
	}
	return h.store.SaveJSON(boardsFile, b) == nil
}
