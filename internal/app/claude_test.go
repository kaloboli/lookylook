package app

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"lookylook/internal/demo"
	"lookylook/internal/hub"
)

func TestHand(t *testing.T) {
	h := played(t)
	c := NewClaude(h, nil)
	in := h.Incidents()[0]
	for _, q := range []string{"What happened here, and why?", strings.Repeat("Γιατί κόλλησε; ", 60)} {
		a := hub.Ask{From: in.T0 - 60_000, To: in.T1 + 30_000, Q: q}
		if !a.OK(time.Now().UnixMilli()) {
			t.Fatal("not valid")
		}
		link, path, err := c.Hand(a)
		if err != nil {
			t.Fatal(err)
		}
		u, err := url.Parse(link)
		if err != nil || u.Scheme != "claude" || len(link) > maxLink || strings.ContainsAny(link, " +\"") {
			t.Fatalf("bad link (%d): %v %s", len(link), err, link)
		}
		if u.Query().Get("file") != path || !filepath.IsAbs(path) {
			t.Fatalf("file %q, want %q", u.Query().Get("file"), path)
		}
		b, err := os.ReadFile(path)
		if err != nil || !strings.Contains(string(b), a.Q) || !strings.Contains(string(b), "<recording>") {
			t.Fatalf("recording file: %v", err)
		}
	}
}

func TestAsk(t *testing.T) {
	h := played(t)
	const key = "sk-test-0123456789abcdefWXYZ"
	var got []map[string]any
	mode := "ok"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+key {
			w.WriteHeader(401)
			fmt.Fprint(w, `{"type":"error","error":{"type":"authentication_error","message":"invalid x-api-key"}}`)
			return
		}
		if r.Header.Get("anthropic-version") != "2026-10-21" {
			t.Error("version header missing")
		}
		if r.URL.Path == "/v1/models" {
			fmt.Fprint(w, `{"data":[]}`)
			return
		}
		b, _ := io.ReadAll(r.Body)
		var m map[string]any
		json.Unmarshal(b, &m)
		got = append(got, m)
		ev := func(n, d string) { fmt.Fprintf(w, "event: %s\ndata: %s\n\n", n, d); w.(http.Flusher).Flush() }
		switch mode {
		case "limit":
			w.WriteHeader(429)
			fmt.Fprint(w, `{"type":"error","error":{"type":"rate_limit_error","message":"slow down"}}`)
			return
		case "redirect":
			http.Redirect(w, r, "https://example.com/", 307)
			return
		}
		ev("message_start", `{"type":"message_start","message":{"usage":{"input_tokens":10000,"output_tokens":1}}}`)
		ev("content_block_start", `{"type":"content_block_start","index":0,"content_block":{"type":"thinking"}}`)
		ev("content_block_delta", `{"type":"content_block_delta","index":0,"delta":{"type":"thinking_delta","thinking":"hidden"}}`)
		ev("ping", `{"type": "ping"}`)
		ev("content_block_delta", `{"type":"content_block_delta","index":1,"delta":{"type":"text_delta","text":"Windows Update "}}`)
		if mode == "drop" {
			return
		}
		if mode == "error" {
			ev("error", `{"type":"error","error":{"type":"overloaded_error","message":"Overloaded"}}`)
			return
		}
		ev("content_block_delta", `{"type":"content_block_delta","index":1,"delta":{"type":"text_delta","text":"did it."}}`)
		stop := "end_turn"
		if mode == "refusal" {
			stop = "refusal"
		}
		ev("message_delta", `{"type":"message_delta","delta":{"stop_reason":"`+stop+`"},"usage":{"output_tokens":1000}}`)
		ev("message_stop", `{"type":"message_stop"}`)
	}))
	defer srv.Close()
	old := apiBase
	apiBase = srv.URL
	defer func() { apiBase = old }()

	c := NewClaude(h, nil)
	in := h.Incidents()[0]
	a := hub.Ask{From: in.T0 - 60_000, To: in.T1 + 30_000, Q: "Why?"}
	run := func(more bool) (string, piece, error) {
		var s string
		var last piece
		err := c.Ask(context.Background(), a, more, func(p piece) {
			if x, ok := p["t"].(string); ok {
				s += x
			}
			last = p
		})
		return s, last, err
	}
	if _, _, err := run(false); err == nil {
		t.Fatal("answered without a key")
	}
	if _, err := c.SetKey(context.Background(), "sk-test-wrong-key-000000000"); err == nil {
		t.Fatal("a refused key was kept")
	}
	if n, err := c.SetKey(context.Background(), " "+key+"\n"); err != nil {
		t.Fatal(n, err)
	}
	st, _ := json.Marshal(c.State(true))
	if strings.Contains(string(st), key) || !strings.Contains(string(st), `"tail":"WXYZ"`) {
		t.Fatalf("state: %s", st)
	}
	s, last, err := run(false)
	if err != nil || s != "Windows Update did it." || last["done"] != true {
		t.Fatal(s, last, err)
	}
	if want := (10000*2.0 + 1000*10.0) / 1e6; last["cost"] != want {
		t.Errorf("cost %v, want %v", last["cost"], want)
	}
	for _, k := range []string{"temperature", "top_p", "top_k", "thinking"} {
		if _, ok := got[0][k]; ok {
			t.Errorf("%s must not be sent", k)
		}
	}
	a.Q = "And how do I stop it?"
	if _, _, err := run(true); err != nil {
		t.Fatal(err)
	}
	ms := got[1]["messages"].([]any)
	if len(ms) != 3 || ms[1].(map[string]any)["role"] != "assistant" || len(ms[0].(map[string]any)["content"].([]any)) != 2 || len(ms[2].(map[string]any)["content"].([]any)) != 1 {
		t.Fatalf("follow-up: %d messages", len(ms))
	}
	if p := c.Past(&a); p == nil || len(p.Turns) != 2 {
		t.Fatal("the conversation was not kept")
	}
	for _, m := range []string{"limit", "drop", "error", "refusal", "redirect"} {
		mode = m
		_, _, err := run(true)
		if err == nil {
			t.Errorf("%s: no error", m)
			continue
		}
		t.Logf("%s: %v", m, err)
		if strings.Contains(err.Error(), key) {
			t.Error("key in an error text")
		}
	}
	if p := c.Past(&a); len(p.Turns) != 2 {
		t.Error("a failed answer was kept")
	}
	if n, err := c.SetKey(context.Background(), ""); err != nil || c.key != "" {
		t.Fatal(n, err)
	}
}

// played is a hub with half an hour of the demo in it.
func played(t *testing.T) *hub.Hub {
	t.Helper()
	h, err := hub.New(t.TempDir(), true)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(h.Close)
	stop := make(chan struct{})
	close(stop)
	demo.New(h).Run(.6, stop)
	if len(h.Incidents()) == 0 {
		t.Fatal("the demo recorded no lag")
	}
	return h
}
