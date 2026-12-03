package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
	"github.com/gin-gonic/gin"
)

// fakeClaude answers like the Messages API streaming endpoint and records the request body.
func fakeClaude(t *testing.T, gotBody *map[string]any) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, gotBody)
		w.Header().Set("Content-Type", "text/event-stream")
		events := []string{
			`{"type":"message_start","message":{"id":"msg_1","type":"message","role":"assistant","model":"claude-opus-5-5","content":[],"stop_reason":null,"usage":{"input_tokens":12,"output_tokens":0}}}`,
			`{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`,
			`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"Hello"}}`,
			`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":" there"}}`,
			`{"type":"content_block_stop","index":0}`,
			`{"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":3}}`,
			`{"type":"message_stop"}`,
		}
		for _, e := range events {
			var head struct{ Type string }
			_ = json.Unmarshal([]byte(e), &head)
			io.WriteString(w, "event: "+head.Type+"\ndata: "+e+"\n\n")
		}
	}))
}

func TestAskStreamsDeltasAndDone(t *testing.T) {
	gin.SetMode(gin.TestMode)
	var body map[string]any
	api := fakeClaude(t, &body)
	defer api.Close()

	h := &askHandler{
		client: anthropic.NewClient(option.WithBaseURL(api.URL), option.WithAPIKey("test-key")),
		model:  "claude-opus-5-5",
		index:  keywordRetriever{realIndex(t)},
	}
	r := gin.New()
	r.POST("/api/ask", h.handle)

	req := httptest.NewRequest(http.MethodPost, "/api/ask",
		strings.NewReader(`{"messages":[{"role":"user","content":"How do I cancel an appointment?"}]}`))
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	out := rec.Body.String()
	if !strings.HasPrefix(out, "event: sources\n") || !strings.Contains(out, `"doc_id":"08-cancel-appointment"`) {
		t.Errorf("want a sources event first, citing the cancel topic\n---\n%s", out)
	}
	for _, want := range []string{
		"event: delta\ndata: {\"text\":\"Hello\"}",
		"event: delta\ndata: {\"text\":\" there\"}",
		`"stop_reason":"end_turn"`,
		`"input_tokens":12`,
		`"output_tokens":3`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("response missing %q\n---\n%s", want, out)
		}
	}

	if body["model"] != "claude-opus-5-5" {
		t.Errorf("model sent = %v", body["model"])
	}
	if body["fallbacks"] != "default" {
		t.Errorf("fallbacks sent = %v, want \"default\"", body["fallbacks"])
	}
	if oc, _ := body["output_config"].(map[string]any); oc["effort"] != "low" {
		t.Errorf("output_config sent = %v", body["output_config"])
	}

	// The question sent to Claude carries the numbered manual sections.
	b, _ := json.Marshal(body["messages"])
	// (json.Marshal escapes "<" and ">", so match the tag name only.)
	for _, want := range []string{"manual_sections", `n=\"1\"`, "Cancellation rules", "Question: How do I cancel an appointment?"} {
		if !strings.Contains(string(b), want) {
			t.Errorf("messages sent missing %q\n---\n%s", want, b)
		}
	}
}

func TestWithSectionsNoHits(t *testing.T) {
	got := withSections("ยกเลิกนัดยังไง", nil)
	if !strings.Contains(got, "No manual section matched") || !strings.HasSuffix(got, "Question: ยกเลิกนัดยังไง") {
		t.Errorf("withSections = %q", got)
	}
}

func TestToParams(t *testing.T) {
	cases := []struct {
		name    string
		in      []chatMessage
		wantN   int
		wantErr bool
	}{
		{"single question", []chatMessage{{"user", "hi"}}, 1, false},
		{"conversation", []chatMessage{{"user", "a"}, {"assistant", "b"}, {"user", "c"}}, 3, false},
		{"drops leading assistant", []chatMessage{{"assistant", "hello"}, {"user", "a"}}, 1, false},
		{"empty", nil, 0, true},
		{"ends with assistant", []chatMessage{{"user", "a"}, {"assistant", "b"}}, 0, true},
		{"blank message", []chatMessage{{"user", "  "}}, 0, true},
		{"too long", []chatMessage{{"user", strings.Repeat("ก", maxMessageChars+1)}}, 0, true},
		{"bad role", []chatMessage{{"user", "a"}, {"system", "b"}, {"user", "c"}}, 0, true},
	}
	for _, c := range cases {
		got, err := toParams(c.in)
		if (err != nil) != c.wantErr {
			t.Errorf("%s: err = %v, wantErr %v", c.name, err, c.wantErr)
			continue
		}
		if !c.wantErr && len(got) != c.wantN {
			t.Errorf("%s: got %d messages, want %d", c.name, len(got), c.wantN)
		}
	}

	long := make([]chatMessage, maxTurns+5)
	for i := range long {
		long[i] = chatMessage{Role: map[bool]string{true: "user", false: "assistant"}[i%2 == 0], Content: "x"}
	}
	long[len(long)-1].Role = "user"
	if got, err := toParams(long); err != nil || len(got) > maxTurns {
		t.Errorf("history not trimmed: len %d err %v", len(got), err)
	}
}

func TestLoadDotEnv(t *testing.T) {
	p := filepath.Join(t.TempDir(), ".env")
	os.WriteFile(p, []byte("# comment\nTEST_DOTENV_A=one\nTEST_DOTENV_B=\"two\"\nTEST_DOTENV_C=file\n"), 0o600)
	t.Setenv("TEST_DOTENV_C", "real")
	os.Unsetenv("TEST_DOTENV_A")
	os.Unsetenv("TEST_DOTENV_B")
	t.Cleanup(func() { os.Unsetenv("TEST_DOTENV_A"); os.Unsetenv("TEST_DOTENV_B") })

	if err := loadDotEnv(p); err != nil {
		t.Fatal(err)
	}
	if os.Getenv("TEST_DOTENV_A") != "one" || os.Getenv("TEST_DOTENV_B") != "two" {
		t.Errorf("values not loaded: A=%q B=%q", os.Getenv("TEST_DOTENV_A"), os.Getenv("TEST_DOTENV_B"))
	}
	if os.Getenv("TEST_DOTENV_C") != "real" {
		t.Errorf("file overrode a real env var: %q", os.Getenv("TEST_DOTENV_C"))
	}
	if err := loadDotEnv(filepath.Join(t.TempDir(), "missing")); err != nil {
		t.Errorf("missing file should be ignored, got %v", err)
	}
}
