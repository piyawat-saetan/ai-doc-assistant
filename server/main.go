package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/gin-gonic/gin"
)

func main() {
	if err := loadDotEnv(".env"); err != nil {
		log.Fatalf("read .env: %v", err)
	}

	docsDir := getenv("DOCS_DIR", "../docs")
	docs, err := loadDocs(docsDir)
	if err != nil {
		log.Fatalf("load docs: %v", err)
	}
	log.Printf("loaded %d manual topics from %s", len(docs), docsDir)

	// "go run . eval [-answers]" scores the question set in ../evals and exits. See evals/README.md.
	if len(os.Args) > 1 && os.Args[1] == "eval" {
		if err := runEval(os.Args[2:], docs, getenv("CLAUDE_MODEL", "claude-opus-5-5")); err != nil {
			log.Fatal(err)
		}
		return
	}

	// DEMO=true is for a public deployment: it must never spend money, whatever keys are set.
	// Answers quote the manual (mock) and search is keyword-only, so neither Claude nor Voyage is called.
	demo := getenv("DEMO", "") == "true"
	mock := demo || getenv("MOCK_LLM", "") == "true"
	searchMode := os.Getenv("SEARCH")
	noKey := os.Getenv("ANTHROPIC_API_KEY") == "" && os.Getenv("ANTHROPIC_AUTH_TOKEN") == ""
	switch {
	case demo:
		searchMode = "bm25"
		log.Print("DEMO=true: answers quote the manual, keyword search only; no paid API is called")
	case mock:
		log.Print("MOCK_LLM=true: /api/ask streams a canned answer; Claude is not called")
	case noKey:
		log.Print("warning: ANTHROPIC_API_KEY is not set; /api/ask will fail. Put it in server/.env (or set MOCK_LLM=true)")
	}
	thaiDocs, err := loadThaiDocs(docsDir)
	if err != nil {
		log.Fatalf("load Thai docs: %v", err)
	}
	index := langRetriever{
		en: servingRetriever(searchMode, docs, newSearchIndex(docs)),
		th: servingRetriever(searchMode, thaiDocs, newThaiSearchIndex(thaiDocs)),
	}
	log.Printf("search: %s", index.name())

	mockDelay := 60 * time.Millisecond
	if demo {
		mockDelay = 20 * time.Millisecond // demo answers are longer
	}
	ask := &askHandler{
		client:    anthropic.NewClient(), // reads ANTHROPIC_API_KEY
		model:     getenv("CLAUDE_MODEL", "claude-opus-5-5"),
		index:     index,
		noKey:     noKey,
		mock:      mock,
		demo:      demo,
		mockDelay: mockDelay,
	}

	r := gin.Default()
	r.GET("/api/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok", "demo": demo})
	})
	r.GET("/api/docs", func(c *gin.Context) {
		c.JSON(http.StatusOK, docs)
	})
	r.POST("/api/ask", ask.handle)

	// WEB_DIR (the built web app, web/dist) lets one server host both the page and the API, as in the Docker image.
	if dir := os.Getenv("WEB_DIR"); dir != "" {
		serveWeb(r, dir)
	}

	addr := ":" + getenv("PORT", "8080")
	if err := r.Run(addr); err != nil {
		log.Fatal(err)
	}
}

// servingRetriever is newRetriever for the chat: any embedding problem, at startup or later,
// falls back to the keyword index instead of failing the question.
func servingRetriever(mode string, docs []Doc, keyword *searchIndex) retriever {
	backup := keywordRetriever{keyword}
	r, err := newRetriever(context.Background(), mode, docs)
	if err != nil {
		log.Printf("warning: %v; using keyword search", err)
		return backup
	}
	if _, ok := r.(*vectorIndex); !ok {
		return backup
	}
	return fallbackRetriever{primary: r, backup: backup,
		onFail: func(err error) { log.Printf("embedding search failed, used keyword search: %v", err) }}
}

// newRetriever builds the search named by mode: "bm25", "voyage", or "" (voyage when
// VOYAGE_API_KEY is set, otherwise bm25). Building "voyage" embeds the manual (cached on disk).
func newRetriever(ctx context.Context, mode string, docs []Doc) (retriever, error) {
	key := os.Getenv("VOYAGE_API_KEY")
	if mode == "" {
		mode = "bm25"
		if key != "" {
			mode = "voyage"
		}
	}
	switch mode {
	case "bm25":
		return keywordRetriever{newSearchIndex(docs)}, nil
	case "voyage":
		if key == "" {
			return nil, fmt.Errorf("SEARCH=voyage needs VOYAGE_API_KEY in server/.env")
		}
		model := getenv("VOYAGE_MODEL", "voyage-4")
		cache := loadEmbedCache(getenv("EMBED_CACHE_DIR", ".cache") + "/embeddings-" + model + ".json")
		ix, err := newVectorIndex(ctx, newVoyageClient(key, model), cache, docs)
		if err != nil {
			return nil, fmt.Errorf("build embedding index: %w", err)
		}
		return ix, nil
	default:
		return nil, fmt.Errorf("unknown SEARCH=%q (use bm25 or voyage)", mode)
	}
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
