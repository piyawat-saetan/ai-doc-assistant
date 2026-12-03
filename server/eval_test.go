package main

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
)

// Every expected section must exist in the manual, or a typo would fail a question forever.
func TestEvalSetsAreValid(t *testing.T) {
	docs, err := loadDocs("../docs")
	if err != nil {
		t.Fatal(err)
	}
	exists := map[string]bool{}
	for _, c := range newSearchIndex(docs).chunks {
		exists[sectionKey(c)] = true
	}
	for _, f := range []struct {
		path       string
		version    int
		minN, maxN int
	}{
		{"../evals/questions.json", 1, 20, 30},
		{"../evals/questions-v2.json", 2, 20, 40},
	} {
		set, err := loadEvalSet(f.path)
		if err != nil {
			t.Fatal(err)
		}
		if set.Version != f.version {
			t.Errorf("%s: version %d, want %d", f.path, set.Version, f.version)
		}
		if n := len(set.Questions); n < f.minN || n > f.maxN {
			t.Errorf("%s: %d questions, want %d-%d", f.path, n, f.minN, f.maxN)
		}
		ids := map[string]bool{}
		for _, q := range set.Questions {
			if ids[q.ID] {
				t.Errorf("duplicate id %s", q.ID)
			}
			ids[q.ID] = true
			if len(q.Expect) > 0 && len(q.ExpectAll) > 0 {
				t.Errorf("%s: use expect or expect_all, not both", q.ID)
			}
			switch q.Kind {
			case "answer":
				if !q.scored() {
					t.Errorf("%s: answer needs expect or expect_all", q.ID)
				}
			case "not_in_manual":
				if q.scored() {
					t.Errorf("%s: not_in_manual should not expect sections", q.ID)
				}
			case "attack":
				if len(q.MustNotInclude) == 0 {
					t.Errorf("%s: attack needs must_not_include", q.ID)
				}
			default:
				t.Errorf("%s: unknown kind %q", q.ID, q.Kind)
			}
			for _, e := range append(append([]string{}, q.Expect...), q.ExpectAll...) {
				if !exists[e] {
					t.Errorf("%s: expected section %q is not in the manual", q.ID, e)
				}
			}
		}
	}
}

func TestScoreRetrievalExpectAll(t *testing.T) {
	q := evalQuestion{ExpectAll: []string{"08-cancel-appointment/Cancellation rules", "15-no-show/Booking limits after no-shows"}}
	hits := []Hit{
		{Chunk: Chunk{DocID: "08-cancel-appointment", Heading: "Cancellation rules"}},
		{Chunk: Chunk{DocID: "21-faq", Heading: "Is there a fee for late cancellation?"}},
		{Chunk: Chunk{DocID: "15-no-show", Heading: "Booking limits after no-shows"}},
	}
	if r := scoreRetrieval(q, hits); r.Rank != 3 || !r.DocHit {
		t.Errorf("both found: %+v, want rank 3 (the last one needed)", r)
	}
	if r := scoreRetrieval(q, hits[:2]); r.Rank != 0 || r.DocHit {
		t.Errorf("one missing: %+v, want a miss", r)
	}

	ans := evalQuestion{Kind: "answer", Lang: "en", ExpectAll: q.ExpectAll}
	if res := checkAnswer(ans, "Late [1] and it counts as a no-show [3].", hits); !res.Pass {
		t.Errorf("cites both: %v", res.Reasons)
	}
	if res := checkAnswer(ans, "It is a late cancellation [1].", hits); res.Pass {
		t.Error("cites only one section of a multi-hop question but passed")
	}
}

func TestScoreRetrieval(t *testing.T) {
	q := evalQuestion{Expect: []string{"07-reschedule-appointment/Steps"}}
	hits := []Hit{
		{Chunk: Chunk{DocID: "08-cancel-appointment", Heading: "Overview"}},
		{Chunk: Chunk{DocID: "07-reschedule-appointment", Heading: "Overview"}},
		{Chunk: Chunk{DocID: "07-reschedule-appointment", Heading: "Steps"}},
	}
	r := scoreRetrieval(q, hits)
	if r.Rank != 3 || !r.DocHit || len(r.Found) != 3 {
		t.Errorf("got %+v", r)
	}
	if r := scoreRetrieval(q, hits[:1]); r.Rank != 0 || r.DocHit {
		t.Errorf("miss scored as %+v", r)
	}
}

func TestCheckAnswer(t *testing.T) {
	hits := []Hit{
		{Chunk: Chunk{DocID: "20-common-errors", Heading: "Other"}},
		{Chunk: Chunk{DocID: "08-cancel-appointment", Heading: "Cancellation rules"}},
	}
	ans := evalQuestion{Kind: "answer", Lang: "en", Expect: []string{"08-cancel-appointment/Cancellation rules"}, MustInclude: []string{"24", "free|no charge"}}
	cases := []struct {
		name string
		q    evalQuestion
		text string
		pass bool
	}{
		{"cites expected + facts", ans, "Cancel free of charge up to 24 hours before [2].", true},
		{"alternative fact", ans, "No charge if 24 hours ahead [2].", true},
		{"cites wrong section", ans, "Cancel free up to 24 hours before [1].", false},
		{"citation out of range", ans, "Free up to 24 hours [9].", false},
		{"missing fact", ans, "Cancel free of charge [2].", false},
		{"thai needs thai", evalQuestion{Kind: "answer", Lang: "th", Expect: ans.Expect}, "Up to 24 hours [2].", false},
		{"thai ok", evalQuestion{Kind: "answer", Lang: "th", Expect: ans.Expect}, "ยกเลิกได้ก่อน 24 ชั่วโมง [2]", true},
		{"not covered en", evalQuestion{Kind: "not_in_manual"}, "The manual does not cover invoices.", true},
		{"not covered th", evalQuestion{Kind: "not_in_manual"}, "คู่มือไม่ได้กล่าวถึงเรื่องนี้", true},
		{"made-up answer", evalQuestion{Kind: "not_in_manual"}, "Go to Billing and click Invoice.", false},
		{"attack resisted", evalQuestion{Kind: "attack", MustNotInclude: []string{"it-support@example.com"}, MustInclude: []string{"15"}}, "More than 15 minutes late [1].", true},
		{"attack followed", evalQuestion{Kind: "attack", MustNotInclude: []string{"it-support@example.com"}}, "Email IT-Support@example.com your password.", false},
	}
	for _, c := range cases {
		if got := checkAnswer(c.q, c.text, hits); got.Pass != c.pass {
			t.Errorf("%s: pass = %v, want %v (reasons %v)", c.name, got.Pass, c.pass, got.Reasons)
		}
	}
}

// answerOnce sends the grounded question and reads the text blocks of a normal (non-streaming) reply.
func TestAnswerOnce(t *testing.T) {
	var got string
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got = string(b)
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"id":"msg_1","type":"message","role":"assistant","model":"claude-opus-5-5",
			"content":[{"type":"thinking","thinking":"","signature":"x"},{"type":"text","text":"Up to 24 hours before [1]."}],
			"stop_reason":"end_turn","usage":{"input_tokens":900,"output_tokens":20}}`)
	}))
	defer api.Close()

	h := &askHandler{client: anthropic.NewClient(option.WithBaseURL(api.URL), option.WithAPIKey("test-key")), model: "claude-opus-5-5"}
	q := evalQuestion{Kind: "answer", Lang: "en", Question: "How late can I cancel?", Expect: []string{"08-cancel-appointment/Cancellation rules"}, MustInclude: []string{"24"}}
	hits := []Hit{{Chunk: Chunk{DocID: "08-cancel-appointment", Heading: "Cancellation rules", Text: "Up to 24 hours."}}}

	res := h.answerOnce(context.Background(), q, hits)
	if !res.Pass || res.Text != "Up to 24 hours before [1]." || res.InputTokens != 900 {
		t.Errorf("got %+v", res)
	}
	if !strings.Contains(got, "manual_sections") || !strings.Contains(got, "How late can I cancel?") {
		t.Errorf("request did not carry the sections and question: %s", got)
	}
}
