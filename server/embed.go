package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"sync"
	"time"
)

// Embedding search with Voyage AI (P2b). Each section and each question becomes a vector;
// sections are ranked by cosine similarity to the question. Unlike keyword search this can
// match "move" to "reschedule", and a Thai question to an English section.
//
// Vectors are cached on disk (server/.cache, git-ignored) by model + input type + text,
// so restarts and eval runs do not embed the same text again.

const (
	voyageURL       = "https://api.voyageai.com/v1/embeddings"
	voyageBatchSize = 32 // sections are short; 32 per request stays far below the API limits
)

type voyageClient struct {
	key     string
	model   string
	url     string
	http    *http.Client
	retries int           // extra attempts on 429 / 5xx
	backoff time.Duration // wait before a retry when the API gives no Retry-After
}

func newVoyageClient(key, model string) *voyageClient {
	return &voyageClient{
		key: key, model: model, url: voyageURL,
		http:    &http.Client{Timeout: 60 * time.Second},
		retries: 3, backoff: 20 * time.Second,
	}
}

type voyageRequest struct {
	Input     []string `json:"input"`
	Model     string   `json:"model"`
	InputType string   `json:"input_type"` // "document" or "query"
}

type voyageResponse struct {
	Data []struct {
		Embedding []float32 `json:"embedding"`
		Index     int       `json:"index"`
	} `json:"data"`
	Usage struct {
		TotalTokens int `json:"total_tokens"`
	} `json:"usage"`
	Detail string `json:"detail"` // error message on 4xx
}

// embed returns one unit-length vector per text, in the same order.
func (v *voyageClient) embed(ctx context.Context, texts []string, inputType string) ([][]float32, error) {
	body, _ := json.Marshal(voyageRequest{Input: texts, Model: v.model, InputType: inputType})
	for attempt := 0; ; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, v.url, bytes.NewReader(body))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", "Bearer "+v.key)
		req.Header.Set("Content-Type", "application/json")

		res, err := v.http.Do(req)
		if err != nil {
			return nil, fmt.Errorf("voyage: %w", err)
		}
		b, _ := io.ReadAll(res.Body)
		res.Body.Close()

		retryable := res.StatusCode == http.StatusTooManyRequests || res.StatusCode >= 500
		if retryable && attempt < v.retries {
			wait := v.backoff
			if s, err := strconv.Atoi(res.Header.Get("Retry-After")); err == nil {
				wait = time.Duration(s) * time.Second
			}
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(wait):
			}
			continue
		}

		var out voyageResponse
		_ = json.Unmarshal(b, &out)
		if res.StatusCode != http.StatusOK {
			msg := out.Detail
			if msg == "" {
				msg = http.StatusText(res.StatusCode)
			}
			return nil, fmt.Errorf("voyage: %d %s", res.StatusCode, msg)
		}
		if len(out.Data) != len(texts) {
			return nil, fmt.Errorf("voyage: got %d embeddings for %d texts", len(out.Data), len(texts))
		}
		vecs := make([][]float32, len(texts))
		for _, d := range out.Data {
			if d.Index < 0 || d.Index >= len(texts) {
				return nil, fmt.Errorf("voyage: bad index %d", d.Index)
			}
			vecs[d.Index] = normalize(d.Embedding)
		}
		return vecs, nil
	}
}

// The docs do not say the vectors are unit length, so make them so; cosine is then a dot product.
func normalize(v []float32) []float32 {
	var sum float64
	for _, x := range v {
		sum += float64(x) * float64(x)
	}
	n := math.Sqrt(sum)
	if n == 0 {
		return v
	}
	out := make([]float32, len(v))
	for i, x := range v {
		out[i] = float32(float64(x) / n)
	}
	return out
}

func dot(a, b []float32) float64 {
	var s float64
	for i := range a {
		s += float64(a[i]) * float64(b[i])
	}
	return s
}

// embedCache keeps vectors in memory and in one JSON file per model.
type embedCache struct {
	mu   sync.Mutex
	path string // "" = memory only
	vecs map[string][]float32
}

func loadEmbedCache(path string) *embedCache {
	c := &embedCache{path: path, vecs: map[string][]float32{}}
	if path != "" {
		if b, err := os.ReadFile(path); err == nil {
			_ = json.Unmarshal(b, &c.vecs) // a broken cache is just rebuilt
		}
	}
	return c
}

func cacheKey(inputType, text string) string {
	h := sha256.Sum256([]byte(inputType + "\x00" + text))
	return hex.EncodeToString(h[:])
}

func (c *embedCache) save() error {
	if c.path == "" {
		return nil
	}
	c.mu.Lock()
	b, err := json.Marshal(c.vecs)
	c.mu.Unlock()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(c.path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(c.path, b, 0o644)
}

// vectorIndex ranks manual sections by embedding similarity.
type vectorIndex struct {
	client *voyageClient
	cache  *embedCache
	chunks []Chunk
	vecs   [][]float32
}

// chunkText is what gets embedded for a section: where it sits in the manual, then its text.
func chunkText(c Chunk) string { return c.DocTitle + " › " + c.Heading + "\n\n" + c.Text }

// newVectorIndex embeds every section (or reads it from the cache). Run once at startup.
func newVectorIndex(ctx context.Context, client *voyageClient, cache *embedCache, docs []Doc) (*vectorIndex, error) {
	ix := &vectorIndex{client: client, cache: cache, chunks: newSearchIndex(docs).chunks}
	texts := make([]string, len(ix.chunks))
	for i, c := range ix.chunks {
		texts[i] = chunkText(c)
	}
	vecs, err := ix.embedAll(ctx, texts, "document")
	if err != nil {
		return nil, err
	}
	ix.vecs = vecs
	return ix, nil
}

// embedAll embeds texts not in the cache, in batches, and saves the cache once at the end.
func (ix *vectorIndex) embedAll(ctx context.Context, texts []string, inputType string) ([][]float32, error) {
	out := make([][]float32, len(texts))
	var todo []int
	ix.cache.mu.Lock()
	for i, t := range texts {
		if v, ok := ix.cache.vecs[cacheKey(inputType, t)]; ok {
			out[i] = v
		} else {
			todo = append(todo, i)
		}
	}
	ix.cache.mu.Unlock()

	for start := 0; start < len(todo); start += voyageBatchSize {
		batch := todo[start:min(start+voyageBatchSize, len(todo))]
		in := make([]string, len(batch))
		for j, i := range batch {
			in[j] = texts[i]
		}
		vecs, err := ix.client.embed(ctx, in, inputType)
		if err != nil {
			return nil, err
		}
		ix.cache.mu.Lock()
		for j, i := range batch {
			out[i] = vecs[j]
			ix.cache.vecs[cacheKey(inputType, texts[i])] = vecs[j]
		}
		ix.cache.mu.Unlock()
	}
	if len(todo) > 0 {
		if err := ix.cache.save(); err != nil {
			return nil, fmt.Errorf("save embedding cache: %w", err)
		}
	}
	return out, nil
}

// warmQueries embeds many questions in a few requests, so the eval does not send one per question.
func (ix *vectorIndex) warmQueries(ctx context.Context, questions []string) error {
	_, err := ix.embedAll(ctx, questions, "query")
	return err
}

func (ix *vectorIndex) name() string { return "embedding (Voyage " + ix.client.model + ")" }

func (ix *vectorIndex) search(ctx context.Context, query string, k int) ([]Hit, error) {
	vecs, err := ix.embedAll(ctx, []string{query}, "query")
	if err != nil {
		return nil, err
	}
	q := vecs[0]
	hits := make([]Hit, len(ix.chunks))
	for i, c := range ix.chunks {
		hits[i] = Hit{Chunk: c, Score: dot(q, ix.vecs[i])}
	}
	sort.SliceStable(hits, func(a, b int) bool { return hits[a].Score > hits[b].Score })
	if len(hits) > k {
		hits = hits[:k]
	}
	return hits, nil
}

// retriever is a way to find manual sections for a question.
type retriever interface {
	name() string
	search(ctx context.Context, query string, k int) ([]Hit, error)
}

// keywordRetriever adapts the BM25 index to the retriever interface.
type keywordRetriever struct{ ix *searchIndex }

func (k keywordRetriever) name() string { return "BM25 keyword" }
func (k keywordRetriever) search(_ context.Context, q string, n int) ([]Hit, error) {
	return k.ix.search(q, n), nil
}

// fallbackRetriever uses primary and, if it fails (API down, rate limit), backup.
type fallbackRetriever struct {
	primary, backup retriever
	onFail          func(error)
}

func (f fallbackRetriever) name() string { return f.primary.name() }
func (f fallbackRetriever) search(ctx context.Context, q string, k int) ([]Hit, error) {
	hits, err := f.primary.search(ctx, q, k)
	if err == nil || errors.Is(err, context.Canceled) {
		return hits, err
	}
	if f.onFail != nil {
		f.onFail(err)
	}
	return f.backup.search(ctx, q, k)
}
