package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

func askMock(t *testing.T, ctx context.Context, h *askHandler, question string) string {
	t.Helper()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.POST("/api/ask", h.handle)
	body, _ := json.Marshal(askRequest{Messages: []chatMessage{{Role: "user", Content: question}}})
	req := httptest.NewRequest(http.MethodPost, "/api/ask", strings.NewReader(string(body))).WithContext(ctx)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec.Body.String()
}

// deltaText joins the text of every delta event in an SSE body.
func deltaText(t *testing.T, sse string) string {
	t.Helper()
	var b strings.Builder
	for _, ev := range strings.Split(sse, "\n\n") {
		data, ok := strings.CutPrefix(ev, "event: delta\ndata: ")
		if !ok {
			continue
		}
		var d struct{ Text string }
		if err := json.Unmarshal([]byte(data), &d); err != nil {
			t.Fatalf("bad delta %q: %v", data, err)
		}
		b.WriteString(d.Text)
	}
	return b.String()
}

func TestMockStreamsAnswerAndDone(t *testing.T) {
	// No client is set: the mock must never call the API.
	h := &askHandler{mock: true}

	out := askMock(t, context.Background(), h, "How do I cancel?")
	if n := strings.Count(out, "event: delta"); n < 10 {
		t.Errorf("want the answer split into many deltas, got %d", n)
	}
	if got := deltaText(t, out); got != mockAnswer("How do I cancel?", nil, false) {
		t.Errorf("deltas do not join back into the answer:\n%s", got)
	}
	if !strings.Contains(out, "event: done") || !strings.Contains(out, `"stop_reason":"end_turn"`) {
		t.Errorf("missing done event:\n%s", out)
	}

	if got := deltaText(t, askMock(t, context.Background(), h, "ยกเลิกนัดยังไง")); !strings.Contains(got, "คำตอบจำลอง") {
		t.Errorf("Thai question should get a Thai answer, got:\n%s", got)
	}
}

// The public demo must not show setup steps or the [mock] test text.
func TestMockDemoAnswer(t *testing.T) {
	for _, q := range []string{"How do I cancel?", "ยกเลิกนัดยังไง"} {
		got := deltaText(t, askMock(t, context.Background(), &askHandler{mock: true, demo: true}, q))
		if got == "" || strings.Contains(got, ".env") || strings.Contains(got, "[mock]") {
			t.Errorf("%s: demo answer should be for visitors, got:\n%s", q, got)
		}
	}
}

func TestMockErrorTrigger(t *testing.T) {
	out := askMock(t, context.Background(), &askHandler{mock: true}, "please MOCK-ERROR now")
	if !strings.Contains(out, "event: error") || strings.Contains(out, "event: delta") {
		t.Errorf("want only an error event, got:\n%s", out)
	}
}

func TestMockStopsWhenCancelled(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	out := askMock(t, ctx, &askHandler{mock: true, mockDelay: 10 * time.Millisecond}, "hi")
	if strings.Contains(out, "event: done") {
		t.Errorf("stream should stop without done after cancel, got:\n%s", out)
	}
}

func TestSplitKeepSpaces(t *testing.T) {
	for _, s := range []string{"", "one", "a b  c\n\nd ", "ภาษาไทยไม่มีเว้นวรรคเลย ok"} {
		if got := strings.Join(splitKeepSpaces(s), ""); got != s {
			t.Errorf("split(%q) joins to %q", s, got)
		}
	}
	if n := len(splitKeepSpaces("ภาษาไทยไม่มีเว้นวรรคเลย")); n < 3 {
		t.Errorf("long Thai run should be cut into pieces, got %d", n)
	}
}
