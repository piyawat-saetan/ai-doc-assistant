package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// toyVector is a stand-in for a real embedding: 3 "meaning" axes found by keywords in any language.
func toyVector(text string) []float32 {
	t := strings.ToLower(text)
	has := func(words ...string) float32 {
		for _, w := range words {
			if strings.Contains(t, w) {
				return 1
			}
		}
		return 0
	}
	return []float32{
		has("reschedule", "move", "เลื่อน") * 3, // not unit length on purpose: the client normalizes
		has("cancel", "ยกเลิก") * 3,
		0.1,
	}
}

type fakeVoyage struct {
	*httptest.Server
	requests  atomic.Int32
	fail429   atomic.Int32 // answer 429 this many times first
	lastInput atomic.Value // voyageRequest
}

func newFakeVoyage(t *testing.T) *fakeVoyage {
	t.Helper()
	f := &fakeVoyage{}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.requests.Add(1)
		if r.Header.Get("Authorization") != "Bearer test-key" {
			w.WriteHeader(http.StatusUnauthorized)
			io.WriteString(w, `{"detail":"Provided API key is invalid."}`)
			return
		}
		if f.fail429.Load() > 0 {
			f.fail429.Add(-1)
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		var req voyageRequest
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &req)
		f.lastInput.Store(req)
		type item struct {
			Embedding []float32 `json:"embedding"`
			Index     int       `json:"index"`
		}
		var data []item
		// Reply in reverse order: the client must place vectors by "index".
		for i := len(req.Input) - 1; i >= 0; i-- {
			data = append(data, item{toyVector(req.Input[i]), i})
		}
		json.NewEncoder(w).Encode(map[string]any{"object": "list", "data": data, "usage": map[string]int{"total_tokens": 10}})
	}))
	t.Cleanup(f.Close)
	return f
}

func (f *fakeVoyage) client(key string) *voyageClient {
	c := newVoyageClient(key, "voyage-4")
	c.url = f.URL
	c.backoff = time.Millisecond
	return c
}

func testDocs() []Doc {
	return []Doc{
		{ID: "07-reschedule", Title: "Reschedule an appointment", Sections: []Section{{Heading: "Steps", Text: "Click Reschedule."}}},
		{ID: "08-cancel", Title: "Cancel an appointment", Sections: []Section{{Heading: "Steps", Text: "Click Cancel appointment."}}},
		{ID: "01-sign-in", Title: "Sign in", Sections: []Section{{Heading: "Sign in", Text: "Enter your password."}}},
	}
}

func TestVectorSearchMatchesMeaningAndThai(t *testing.T) {
	f := newFakeVoyage(t)
	ix, err := newVectorIndex(context.Background(), f.client("test-key"), loadEmbedCache(""), testDocs())
	if err != nil {
		t.Fatal(err)
	}
	if req := f.lastInput.Load().(voyageRequest); req.InputType != "document" || req.Model != "voyage-4" ||
		!strings.HasPrefix(req.Input[0], "Reschedule an appointment › Steps") {
		t.Errorf("index request = %+v", req)
	}

	for q, want := range map[string]string{
		"Can I move an appointment to another day?": "07-reschedule", // a word BM25 cannot match
		"เลื่อนนัดได้ไหม":                           "07-reschedule",
		"ยกเลิกนัดยังไง":                            "08-cancel",
	} {
		hits, err := ix.search(context.Background(), q, 2)
		if err != nil {
			t.Fatal(err)
		}
		if len(hits) != 2 || hits[0].DocID != want {
			t.Errorf("%q: top = %+v, want %s", q, hits, want)
		}
		if req := f.lastInput.Load().(voyageRequest); req.InputType != "query" {
			t.Errorf("question sent with input_type %q", req.InputType)
		}
	}
}

func TestEmbedCacheAvoidsRepeatCalls(t *testing.T) {
	f := newFakeVoyage(t)
	path := filepath.Join(t.TempDir(), "embeddings.json")
	if _, err := newVectorIndex(context.Background(), f.client("test-key"), loadEmbedCache(path), testDocs()); err != nil {
		t.Fatal(err)
	}
	if n := f.requests.Load(); n != 1 {
		t.Fatalf("first build: %d requests, want 1", n)
	}
	// A restart reads the file and sends nothing.
	ix, err := newVectorIndex(context.Background(), f.client("test-key"), loadEmbedCache(path), testDocs())
	if err != nil {
		t.Fatal(err)
	}
	if n := f.requests.Load(); n != 1 {
		t.Errorf("second build sent %d requests in total, want 1 (cache)", n)
	}
	// Same question twice: one request.
	ix.search(context.Background(), "move it", 1)
	ix.search(context.Background(), "move it", 1)
	if n := f.requests.Load(); n != 2 {
		t.Errorf("repeat question: %d requests in total, want 2", n)
	}
}

func TestEmbedBatchesAndRetries(t *testing.T) {
	f := newFakeVoyage(t)
	ix := &vectorIndex{client: f.client("test-key"), cache: loadEmbedCache("")}
	texts := make([]string, voyageBatchSize+5)
	for i := range texts {
		texts[i] = "question " + strings.Repeat("x", i)
	}
	f.fail429.Store(1)
	vecs, err := ix.embedAll(context.Background(), texts, "query")
	if err != nil {
		t.Fatal(err)
	}
	if len(vecs) != len(texts) {
		t.Fatalf("got %d vectors", len(vecs))
	}
	if n := f.requests.Load(); n != 3 { // 1 rate-limited + 2 batches
		t.Errorf("%d requests, want 3", n)
	}
	var sum float64
	for _, x := range vecs[0] {
		sum += float64(x) * float64(x)
	}
	if math.Abs(sum-1) > 1e-5 {
		t.Errorf("vector not unit length: |v|² = %f", sum)
	}
}

func TestEmbedErrorShowsDetail(t *testing.T) {
	f := newFakeVoyage(t)
	_, err := f.client("wrong-key").embed(context.Background(), []string{"hi"}, "query")
	if err == nil || !strings.Contains(err.Error(), "401") || !strings.Contains(err.Error(), "invalid") {
		t.Errorf("err = %v", err)
	}
}

type failingRetriever struct{}

func (failingRetriever) name() string { return "broken" }
func (failingRetriever) search(context.Context, string, int) ([]Hit, error) {
	return nil, errors.New("voyage: 503")
}

func TestFallbackRetriever(t *testing.T) {
	var logged error
	r := fallbackRetriever{primary: failingRetriever{}, backup: keywordRetriever{newSearchIndex(testDocs())},
		onFail: func(err error) { logged = err }}
	hits, err := r.search(context.Background(), "cancel appointment", 1)
	if err != nil || len(hits) != 1 || hits[0].DocID != "08-cancel" || logged == nil {
		t.Errorf("hits %+v err %v logged %v", hits, err, logged)
	}
}

func TestNewRetrieverChoosesByKey(t *testing.T) {
	t.Setenv("VOYAGE_API_KEY", "")
	r, err := newRetriever(context.Background(), "", testDocs())
	if err != nil || r.name() != "BM25 keyword" {
		t.Errorf("no key: %v %v", r, err)
	}
	if _, err := newRetriever(context.Background(), "voyage", testDocs()); err == nil {
		t.Error("SEARCH=voyage without a key should fail")
	}
	if _, err := newRetriever(context.Background(), "magic", testDocs()); err == nil {
		t.Error("unknown SEARCH should fail")
	}
}
