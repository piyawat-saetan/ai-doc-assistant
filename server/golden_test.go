package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"testing"
)

const goldenPath = "../web/test/golden.json"

type goldenCase struct {
	Question string    `json:"question"`
	Hits     []string  `json:"hits"`
	Scores   []float64 `json:"scores"`
	Answer   string    `json:"answer"`
}

// golden.json holds what the demo answers here, so web/test can check that the browser copy
// (web/src/demo, used on GitHub Pages) does the same. After an intended change to the manual,
// search or demo answer: UPDATE_GOLDEN=1 go test -run TestDemoGolden .
func TestDemoGolden(t *testing.T) {
	questions := []string{"ใครเป็นนายก", "สั่งพิซซ่าที่ไหนดี", "What is the weather?", "how is it", "SMS", "PN-000123",
		"Does the doctor's address process 2 buses?", "คะ", "นัด appointment ๒ ครั้ง"}
	b, err := os.ReadFile("../web/src/suggestions.json")
	if err != nil {
		t.Fatal(err)
	}
	var groups []struct {
		Items []struct{ En, Th string }
	}
	if err := json.Unmarshal(b, &groups); err != nil {
		t.Fatal(err)
	}
	for _, g := range groups {
		for _, it := range g.Items {
			questions = append(questions, it.En, it.Th)
		}
	}
	for _, p := range []string{"../evals/questions.json", "../evals/questions-v2.json"} {
		set, err := loadEvalSet(p)
		if err != nil {
			t.Fatal(err)
		}
		for _, q := range set.Questions {
			questions = append(questions, q.Question)
		}
	}

	r := keywordBoth(t)
	var cases []goldenCase
	for _, q := range questions {
		hits, _ := r.search(context.Background(), q, topK)
		c := goldenCase{Question: q, Hits: ids(hits), Answer: mockAnswer(q, hits, true)}
		for _, h := range hits {
			c.Scores = append(c.Scores, h.Score)
		}
		cases = append(cases, c)
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", " ")
	if err := enc.Encode(cases); err != nil {
		t.Fatal(err)
	}

	if os.Getenv("UPDATE_GOLDEN") != "" {
		if err := os.WriteFile(goldenPath, buf.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	b, err = os.ReadFile(goldenPath)
	if err != nil {
		t.Fatal(err)
	}
	// Compare parsed values with a tolerance: line endings and the last float digit differ between machines.
	var want []goldenCase
	if err := json.Unmarshal(b, &want); err != nil {
		t.Fatal(err)
	}
	if len(want) != len(cases) {
		t.Fatalf("golden.json has %d questions, want %d; run with UPDATE_GOLDEN=1", len(want), len(cases))
	}
	for i, c := range cases {
		w := want[i]
		same := w.Question == c.Question && w.Answer == c.Answer && len(w.Hits) == len(c.Hits)
		for j := 0; same && j < len(c.Hits); j++ {
			d := w.Scores[j] - c.Scores[j]
			same = w.Hits[j] == c.Hits[j] && d < 1e-9 && d > -1e-9
		}
		if !same {
			t.Errorf("%q changed; if intended, run with UPDATE_GOLDEN=1", c.Question)
		}
	}
}
