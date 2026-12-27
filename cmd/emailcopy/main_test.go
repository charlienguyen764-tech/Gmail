package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/anthropics/anthropic-sdk-go/v2/option"

	"github.com/charlienguyen764-tech/gmail/emailcopy"
)

type reply struct {
	stop  string
	texts []string
}

// fakeAPI streams the given replies in order and records the request bodies.
func fakeAPI(t *testing.T, replies ...reply) (*emailcopy.Generator, *[]map[string]any) {
	t.Helper()
	var bodies []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var body map[string]any
		if err := json.Unmarshal(raw, &body); err != nil {
			t.Error(err)
		}
		if len(bodies) >= len(replies) {
			t.Error("unexpected extra request")
			w.WriteHeader(400)
			return
		}
		rep := replies[len(bodies)]
		bodies = append(bodies, body)
		if got := r.Header.Get("anthropic-beta"); !strings.Contains(got, "server-side-fallback-2026-07-01") {
			t.Errorf("anthropic-beta = %q", got)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		event := func(name string, data map[string]any) {
			data["type"] = name
			b, _ := json.Marshal(data)
			fmt.Fprintf(w, "event: %s\ndata: %s\n\n", name, b)
		}
		event("message_start", map[string]any{"message": map[string]any{
			"id": "msg_1", "type": "message", "role": "assistant", "model": "claude-opus-5-6",
			"content": []any{}, "usage": map[string]any{"input_tokens": 1, "output_tokens": 1}}})
		for i, text := range rep.texts {
			event("content_block_start", map[string]any{"index": i, "content_block": map[string]any{"type": "text", "text": ""}})
			event("content_block_delta", map[string]any{"index": i, "delta": map[string]any{"type": "text_delta", "text": text}})
			event("content_block_stop", map[string]any{"index": i})
		}
		event("message_delta", map[string]any{"delta": map[string]any{"stop_reason": rep.stop}, "usage": map[string]any{"output_tokens": 5}})
		event("message_stop", map[string]any{})
	}))
	t.Cleanup(srv.Close)
	return emailcopy.New(option.WithBaseURL(srv.URL), option.WithAPIKey("test")), &bodies
}

func put(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

const goodCopy = `{"type":"campaign","emails":[{"name":"Spring","send_timing":"","subject_lines":["Pick your slot"],"preview_text":"Book by [[DATE]]","body":"Hi {{first_name}},\n\nThis is a Game\nChanger & more.","cta_label":"Book","cta_url":"https://example.com"}],"open_questions":["End date?"]}`

func exec(gen *emailcopy.Generator, stdin string, args ...string) (string, string, error) {
	var out, errOut bytes.Buffer
	err := run(context.Background(), args, strings.NewReader(stdin), &out, &errOut, gen)
	return out.String(), errOut.String(), err
}

func TestWrite(t *testing.T) {
	dir := t.TempDir()
	put(t, dir+"/guidelines.md", "Be warm.")
	put(t, dir+"/examples/one.txt", "Hello from us")
	put(t, dir+"/examples/two.pdf", "x")
	put(t, dir+"/banned.txt", "# comment\ngame changer\nchange\n")
	// The first reply fails the schema and must be retried.
	gen, bodies := fakeAPI(t, reply{stop: "schema_enforcement_failed"}, reply{"end_turn", []string{goodCopy}})

	out, errOut, err := exec(gen, "Sell spring visits", "write", "-brand", dir, "-type", "campaign", "-")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"- Pick your slot", "https://example.com", "- End date?", `banned phrase "game changer"`, "fill in [[DATE]]"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, `banned phrase "change"`) {
		t.Error("banned phrase matched part of a word")
	}
	if !strings.Contains(errOut, "two.pdf") {
		t.Errorf("skipped file not reported: %s", errOut)
	}
	if len(*bodies) != 2 {
		t.Fatalf("got %d requests, want 2", len(*bodies))
	}
	b := (*bodies)[0]
	if b["model"] != "claude-opus-5-6" || b["fallbacks"] != "default" || b["stream"] != true {
		t.Errorf("model=%v fallbacks=%v stream=%v", b["model"], b["fallbacks"], b["stream"])
	}
	format := b["output_config"].(map[string]any)["format"].(map[string]any)
	if format["type"] != "json_schema" || format["schema"].(map[string]any)["type"] != "object" {
		t.Errorf("format = %v", format)
	}
	system, _ := json.Marshal(b["system"])
	for _, want := range []string{"Be warm.", "Hello from us", "cache_control"} {
		if !strings.Contains(string(system), want) {
			t.Errorf("system prompt lacks %q", want)
		}
	}
	messages, _ := json.Marshal(b["messages"])
	if !strings.Contains(string(messages), "Sell spring visits") {
		t.Error("the brief was not sent")
	}
}

func TestWriteJSONSplitAcrossBlocks(t *testing.T) {
	dir := t.TempDir()
	put(t, dir+"/guidelines.md", "Be warm.")
	gen, _ := fakeAPI(t, reply{"end_turn", []string{goodCopy[:60], goodCopy[60:]}})
	out, _, err := exec(gen, "brief", "write", "-json", "-brand", dir, "-")
	if err != nil {
		t.Fatal(err)
	}
	var c emailcopy.Copy
	if err := json.Unmarshal([]byte(out), &c); err != nil || len(c.Emails) != 1 {
		t.Fatalf("err=%v copy=%+v", err, c)
	}
}

func TestWriteFailures(t *testing.T) {
	dir := t.TempDir()
	put(t, dir+"/guidelines.md", "Be warm.")
	for name, tc := range map[string]struct {
		reply reply
		want  string
	}{
		"refusal":   {reply{"refusal", []string{"partial"}}, "declined"},
		"truncated": {reply{"max_tokens", []string{goodCopy}}, "cut off"},
	} {
		t.Run(name, func(t *testing.T) {
			gen, _ := fakeAPI(t, tc.reply)
			out, _, err := exec(gen, "brief", "write", "-brand", dir, "-")
			if err == nil || !strings.Contains(err.Error(), tc.want) || out != "" {
				t.Errorf("out=%q err=%v", out, err)
			}
		})
	}
}

// The files shipped in brand/ are a template, so they must not count as a brand.
func TestShippedTemplateIsNotABrand(t *testing.T) {
	gen, bodies := fakeAPI(t)
	_, _, err := exec(gen, "", "write", "-brand", "../../brand", "../../briefs/example.md")
	if err == nil || !strings.Contains(err.Error(), "no brand material") || len(*bodies) != 0 {
		t.Errorf("err=%v requests=%d", err, len(*bodies))
	}
}

func TestGuide(t *testing.T) {
	dir := t.TempDir()
	put(t, dir+"/web/home.md", "We fix boilers.")
	gen, _ := fakeAPI(t, reply{"end_turn", []string{"# Voice"}})
	if _, _, err := exec(gen, "", "guide", "-brand", dir); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(dir + "/guidelines.draft.md")
	if string(got) != "# Voice\n" {
		t.Errorf("draft = %q", got)
	}
	// A second run must not overwrite the draft or spend a request.
	if _, _, err := exec(gen, "", "guide", "-brand", dir); err == nil {
		t.Error("existing draft was not protected")
	}
}
