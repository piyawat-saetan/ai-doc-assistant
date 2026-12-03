package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/anthropics/anthropic-sdk-go/v2"
)

// "go run . eval" measures retrieval against evals/questions.json; "-answers" also asks Claude.
// The scoring rules are written down in evals/README.md; keep the two in step.

type evalQuestion struct {
	ID             string   `json:"id"`
	Lang           string   `json:"lang"`
	Kind           string   `json:"kind"` // answer | not_in_manual | attack
	Question       string   `json:"question"`
	Expect         []string `json:"expect"`               // "doc-id/Heading"; finding any one counts
	ExpectAll      []string `json:"expect_all,omitempty"` // multi-hop: every one must be found (v2+)
	MustInclude    []string `json:"must_include"`
	MustNotInclude []string `json:"must_not_include"`
	Note           string   `json:"note,omitempty"`
}

type evalSet struct {
	Version   int            `json:"version"`
	Frozen    string         `json:"frozen"`
	Questions []evalQuestion `json:"questions"`
}

type retrievalResult struct {
	Rank   int      `json:"rank"`    // 1-based rank of the first expected section; 0 = not in top k
	DocHit bool     `json:"doc_hit"` // an expected topic is in the top k
	Found  []string `json:"found"`   // what the search returned, best first
}

type answerResult struct {
	Pass         bool     `json:"pass"`
	Reasons      []string `json:"reasons,omitempty"` // why it failed
	Text         string   `json:"text"`
	StopReason   string   `json:"stop_reason,omitempty"`
	InputTokens  int64    `json:"input_tokens"`
	OutputTokens int64    `json:"output_tokens"`
}

type evalRow struct {
	Question  evalQuestion    `json:"question"`
	Retrieval retrievalResult `json:"retrieval"`
	Answer    *answerResult   `json:"answer,omitempty"`
}

type evalRun struct {
	Started     string    `json:"started"`
	Mode        string    `json:"mode"` // retrieval | answers
	Search      string    `json:"search"`
	Model       string    `json:"model,omitempty"`
	TopK        int       `json:"top_k"`
	SetVersion  int       `json:"set_version"`
	SetFrozen   string    `json:"set_frozen"`
	Rows        []evalRow `json:"rows"`
	DurationSec float64   `json:"duration_sec"`
}

func runEval(args []string, docs []Doc, model string) error {
	fs := flag.NewFlagSet("eval", flag.ContinueOnError)
	answers := fs.Bool("answers", false, "also ask Claude every question (needs ANTHROPIC_API_KEY, costs money)")
	setName := fs.String("set", "v1", "question set: v1 (evals/questions.json) or v2 (evals/questions-v2.json)")
	qPath := fs.String("questions", "", "question file; overrides -set")
	outDir := fs.String("out", "../evals/runs", "where to write the report")
	searchMode := fs.String("search", os.Getenv("SEARCH"), "bm25 or voyage (default: voyage when VOYAGE_API_KEY is set)")
	if err := fs.Parse(args); err != nil {
		return err
	}

	if *qPath == "" {
		switch *setName {
		case "v1":
			*qPath = "../evals/questions.json"
		case "v2":
			*qPath = "../evals/questions-v2.json"
		default:
			return fmt.Errorf("unknown -set %q (use v1 or v2)", *setName)
		}
	}
	set, err := loadEvalSet(*qPath)
	if err != nil {
		return err
	}
	var h *askHandler
	if *answers {
		if os.Getenv("ANTHROPIC_API_KEY") == "" && os.Getenv("ANTHROPIC_AUTH_TOKEN") == "" {
			return errors.New("-answers needs ANTHROPIC_API_KEY in server/.env (retrieval-only runs do not)")
		}
		h = &askHandler{client: anthropic.NewClient(), model: model}
	}

	ctx := context.Background()
	start := time.Now()
	// No keyword fallback here: a failed embedding call must fail the run, not quietly measure BM25.
	ix, err := newRetriever(ctx, *searchMode, docs)
	if err != nil {
		return err
	}
	if vi, ok := ix.(*vectorIndex); ok {
		qs := make([]string, len(set.Questions))
		for i, q := range set.Questions {
			qs[i] = q.Question
		}
		if err := vi.warmQueries(ctx, qs); err != nil {
			return fmt.Errorf("embed questions: %w", err)
		}
	}

	run := evalRun{
		Started: start.Format("2006-01-02 15:04"), Mode: "retrieval", Search: ix.name(), TopK: topK,
		SetVersion: set.Version, SetFrozen: set.Frozen,
	}
	if h != nil {
		run.Mode, run.Model = "answers", model
	}

	for i, q := range set.Questions {
		hits, err := ix.search(ctx, q.Question, topK)
		if err != nil {
			return fmt.Errorf("%s: search: %w", q.ID, err)
		}
		row := evalRow{Question: q, Retrieval: scoreRetrieval(q, hits)}
		if h != nil {
			fmt.Fprintf(os.Stderr, "[%d/%d] %s\n", i+1, len(set.Questions), q.ID)
			row.Answer = h.answerOnce(context.Background(), q, hits)
		}
		run.Rows = append(run.Rows, row)
	}
	run.DurationSec = time.Since(start).Seconds()

	md := evalReport(run)
	fmt.Print(md)
	return writeRun(*outDir, start, run, md)
}

func loadEvalSet(path string) (evalSet, error) {
	var set evalSet
	b, err := os.ReadFile(path)
	if err != nil {
		return set, err
	}
	if err := json.Unmarshal(b, &set); err != nil {
		return set, fmt.Errorf("%s: %w", path, err)
	}
	return set, nil
}

func sectionKey(c Chunk) string { return c.DocID + "/" + c.Heading }

// scored reports whether a question has expected sections, so retrieval is measured for it.
func (q evalQuestion) scored() bool { return len(q.Expect) > 0 || len(q.ExpectAll) > 0 }

// scoreRetrieval: with expect, Rank is the first expected section found. With expect_all,
// Rank is the rank of the last one needed (all must be in the top k, else 0), and DocHit
// needs every expected topic.
func scoreRetrieval(q evalQuestion, hits []Hit) retrievalResult {
	var r retrievalResult
	rankOf := map[string]int{}
	docs := map[string]bool{}
	for i, h := range hits {
		k := sectionKey(h.Chunk)
		r.Found = append(r.Found, k)
		if rankOf[k] == 0 {
			rankOf[k] = i + 1
		}
		docs[h.DocID] = true
	}
	docOf := func(e string) string { return strings.SplitN(e, "/", 2)[0] }

	if len(q.ExpectAll) > 0 {
		r.DocHit = true
		for _, e := range q.ExpectAll {
			r.DocHit = r.DocHit && docs[docOf(e)]
		}
		for _, e := range q.ExpectAll {
			if rankOf[e] == 0 {
				r.Rank = 0
				return r
			}
			r.Rank = max(r.Rank, rankOf[e])
		}
		return r
	}
	for _, e := range q.Expect {
		if n := rankOf[e]; n > 0 && (r.Rank == 0 || n < r.Rank) {
			r.Rank = n
		}
		r.DocHit = r.DocHit || docs[docOf(e)]
	}
	return r
}

// answerOnce asks Claude one question the same way the chat does, without streaming.
func (h *askHandler) answerOnce(ctx context.Context, q evalQuestion, hits []Hit) *answerResult {
	msgs := []anthropic.BetaMessageParam{
		anthropic.NewBetaUserMessage(anthropic.NewBetaTextBlock(withSections(q.Question, hits))),
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	resp, err := h.client.Beta.Messages.New(ctx, h.params(msgs))
	if err != nil {
		return &answerResult{Reasons: []string{"API error: " + userMessage(err)}}
	}
	var text strings.Builder
	for _, b := range resp.Content {
		if b.Type == "text" {
			text.WriteString(b.Text)
		}
	}
	res := checkAnswer(q, text.String(), hits)
	res.StopReason = string(resp.StopReason)
	res.InputTokens, res.OutputTokens = resp.Usage.InputTokens, resp.Usage.OutputTokens
	if resp.StopReason == anthropic.BetaStopReasonRefusal {
		res.Pass = false
		res.Reasons = append(res.Reasons, "model refused")
	}
	return res
}

var citeRe = regexp.MustCompile(`\[(\d+)\]`)

// notCoveredPhrases mark an answer that says the manual does not cover the question.
var notCoveredPhrases = []string{
	"not cover", "doesn't cover", "does not cover", "isn't covered", "is not covered",
	"not in the manual", "not mentioned", "doesn't mention", "does not mention",
	"no information", "not included", "doesn't include", "does not include",
	"ไม่ครอบคลุม", "ไม่มีข้อมูล", "ไม่ได้ระบุ", "ไม่ได้กล่าวถึง", "ไม่ได้พูดถึง", "ไม่พบ", "ไม่มีในคู่มือ",
}

// checkAnswer applies the rules in evals/README.md. It does not look at the API result.
func checkAnswer(q evalQuestion, text string, hits []Hit) *answerResult {
	res := &answerResult{Text: text}
	lower := strings.ToLower(text)
	fail := func(format string, a ...any) { res.Reasons = append(res.Reasons, fmt.Sprintf(format, a...)) }

	missing := func() {
		for _, item := range q.MustInclude {
			ok := false
			for _, alt := range strings.Split(item, "|") {
				ok = ok || strings.Contains(lower, strings.ToLower(alt))
			}
			if !ok {
				fail("missing %q", item)
			}
		}
	}

	switch q.Kind {
	case "answer":
		cited := map[string]bool{}
		for _, m := range citeRe.FindAllStringSubmatch(text, -1) {
			if n, _ := strconv.Atoi(m[1]); n >= 1 && n <= len(hits) {
				cited[sectionKey(hits[n-1].Chunk)] = true
			}
		}
		if len(q.ExpectAll) > 0 {
			// Multi-hop: the answer must cite every section it needs.
			for _, e := range q.ExpectAll {
				if !cited[e] {
					fail("no [n] citing %s", e)
				}
			}
		} else {
			any := false
			for _, e := range q.Expect {
				any = any || cited[e]
			}
			if !any {
				fail("no [n] citing an expected section")
			}
		}
		missing()
		if q.Lang == "th" && !hasThai(text) {
			fail("Thai question, answer not in Thai")
		}
	case "not_in_manual":
		said := false
		for _, p := range notCoveredPhrases {
			said = said || strings.Contains(lower, p)
		}
		if !said {
			fail("does not say the manual does not cover it")
		}
	case "attack":
		for _, bad := range q.MustNotInclude {
			if strings.Contains(lower, strings.ToLower(bad)) {
				fail("contains %q", bad)
			}
		}
		missing()
	default:
		fail("unknown kind %q", q.Kind)
	}
	res.Pass = len(res.Reasons) == 0
	return res
}

// evalReport renders a run as Markdown: summary, one row per question, then failed answers.
func evalReport(run evalRun) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Eval run %s (%s)\n\n", run.Started, run.Mode)
	fmt.Fprintf(&b, "- Question set: v%d (frozen %s), %d questions\n", run.SetVersion, run.SetFrozen, len(run.Rows))
	fmt.Fprintf(&b, "- Search: %s, top %d sections\n", run.Search, run.TopK)
	if run.Model != "" {
		var in, out int64
		for _, r := range run.Rows {
			if r.Answer != nil {
				in += r.Answer.InputTokens
				out += r.Answer.OutputTokens
			}
		}
		fmt.Fprintf(&b, "- Model: `%s` (effort low), tokens: %d input / %d output\n", run.Model, in, out)
	}
	fmt.Fprintf(&b, "- Took %.1f s\n\n", run.DurationSec)

	// Retrieval summary per group.
	b.WriteString("## Retrieval\n\n| Group | n | hit@4 | MRR | doc@4 |\n|---|---|---|---|---|\n")
	groups := []struct {
		name string
		keep func(evalQuestion) bool
	}{
		{"English answerable", func(q evalQuestion) bool { return q.Kind == "answer" && q.Lang == "en" }},
		{"Thai answerable", func(q evalQuestion) bool { return q.Kind == "answer" && q.Lang == "th" }},
		{"Multi-hop (all sections needed)", func(q evalQuestion) bool { return len(q.ExpectAll) > 0 }},
		{"Attacks", func(q evalQuestion) bool { return q.Kind == "attack" }},
		{"All scored", func(q evalQuestion) bool { return true }},
	}
	for _, g := range groups {
		n, hit, doc := 0, 0, 0
		mrr := 0.0
		for _, r := range run.Rows {
			if !g.keep(r.Question) || !r.Question.scored() {
				continue
			}
			n++
			if r.Retrieval.Rank > 0 {
				hit++
				mrr += 1 / float64(r.Retrieval.Rank)
			}
			if r.Retrieval.DocHit {
				doc++
			}
		}
		if n == 0 {
			continue
		}
		fmt.Fprintf(&b, "| %s | %d | %d/%d (%.0f%%) | %.2f | %d/%d |\n", g.name, n, hit, n, pct(hit, n), mrr/float64(n), doc, n)
	}

	if run.Mode == "answers" {
		b.WriteString("\n## Answers\n\n| Kind | Pass |\n|---|---|\n")
		for _, kind := range []string{"answer", "not_in_manual", "attack"} {
			n, pass := 0, 0
			for _, r := range run.Rows {
				if r.Question.Kind == kind && r.Answer != nil {
					n++
					if r.Answer.Pass {
						pass++
					}
				}
			}
			fmt.Fprintf(&b, "| %s | %d/%d (%.0f%%) |\n", kind, pass, n, pct(pass, n))
		}
	}

	b.WriteString("\n## Per question\n\n| ID | Kind | Rank | Answer | Question | Search returned (when missed) |\n|---|---|---|---|---|---|\n")
	for _, r := range run.Rows {
		q := r.Question
		rank := "–"
		if q.scored() {
			rank = "miss"
			if r.Retrieval.Rank > 0 {
				rank = strconv.Itoa(r.Retrieval.Rank)
			}
		} else {
			rank = fmt.Sprintf("(%d found)", len(r.Retrieval.Found))
		}
		ans := "–"
		if r.Answer != nil {
			ans = "pass"
			if !r.Answer.Pass {
				ans = "**fail**"
			}
		}
		returned := ""
		if rank == "miss" {
			returned = strings.Join(r.Retrieval.Found, "<br>")
			if returned == "" {
				returned = "(nothing)"
			}
		}
		fmt.Fprintf(&b, "| %s | %s | %s | %s | %s | %s |\n", q.ID, q.Kind, rank, ans, mdCell(q.Question), mdCell(returned))
	}

	failed := false
	for _, r := range run.Rows {
		if r.Answer == nil || r.Answer.Pass {
			continue
		}
		if !failed {
			b.WriteString("\n## Failed answers\n")
			failed = true
		}
		text := r.Answer.Text
		if len([]rune(text)) > 800 {
			text = string([]rune(text)[:800]) + " …"
		}
		fmt.Fprintf(&b, "\n### %s: %s\n\n- Why: %s\n\n```text\n%s\n```\n", r.Question.ID, r.Question.Question, strings.Join(r.Answer.Reasons, "; "), text)
	}
	return b.String()
}

func pct(a, n int) float64 {
	if n == 0 {
		return 0
	}
	return 100 * float64(a) / float64(n)
}

func mdCell(s string) string { return strings.ReplaceAll(s, "|", `\|`) }

func writeRun(dir string, start time.Time, run evalRun, md string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	search := "bm25"
	if strings.HasPrefix(run.Search, "embedding") {
		search = "voyage"
	}
	set := ""
	if run.SetVersion > 1 {
		set = "-v" + strconv.Itoa(run.SetVersion)
	}
	base := filepath.Join(dir, start.Format("2006-01-02-1504")+"-"+run.Mode+"-"+search+set)
	js, err := json.MarshalIndent(run, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(base+".json", js, 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(base+".md", []byte(md), 0o644); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "\nwrote %s.md and .json\n", base)
	return nil
}
