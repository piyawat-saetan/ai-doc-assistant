package main

import (
	"math"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

// Keyword search over manual sections with BM25 (the classic ranking used by search engines).
// Everything lives in memory: 21 topics / ~90 sections is tiny.
//
// Known limit (on purpose, measured later in P3): words must match. A Thai question finds
// nothing in the English manual; embeddings (P2b) are meant to fix that.

const (
	bm25K1 = 1.2  // how fast repeated words stop adding score
	bm25B  = 0.75 // how much long sections are penalised
)

// Chunk is one searchable section, with enough context to cite it.
type Chunk struct {
	ID       string `json:"id"` // "08-cancel-appointment#2"
	DocID    string `json:"doc_id"`
	DocTitle string `json:"title"`
	Heading  string `json:"heading"`
	Text     string `json:"text"`
}

type Hit struct {
	Chunk
	Score float64 `json:"score"`
}

type searchIndex struct {
	chunks []Chunk
	tf     []map[string]int // term counts per chunk
	length []int            // terms per chunk
	df     map[string]int   // chunks containing each term
	avgLen float64
}

func newSearchIndex(docs []Doc) *searchIndex {
	ix := &searchIndex{df: map[string]int{}}
	total := 0
	for _, d := range docs {
		for i, s := range d.Sections {
			ix.chunks = append(ix.chunks, Chunk{
				ID:       d.ID + "#" + strconv.Itoa(i),
				DocID:    d.ID,
				DocTitle: d.Title,
				Heading:  s.Heading,
				Text:     s.Text,
			})
			// The topic title and heading say what a section is about, so they count too.
			terms := tokenize(d.Title + " " + s.Heading + " " + s.Heading + " " + s.Text)
			tf := map[string]int{}
			for _, t := range terms {
				tf[t]++
			}
			for t := range tf {
				ix.df[t]++
			}
			ix.tf = append(ix.tf, tf)
			ix.length = append(ix.length, len(terms))
			total += len(terms)
		}
	}
	if len(ix.chunks) > 0 {
		ix.avgLen = float64(total) / float64(len(ix.chunks))
	}
	return ix
}

// search returns up to k sections that share words with the query, best first.
func (ix *searchIndex) search(query string, k int) []Hit {
	terms := uniq(tokenize(query))
	n := float64(len(ix.chunks))
	var hits []Hit
	for i, tf := range ix.tf {
		score := 0.0
		for _, t := range terms {
			f := float64(tf[t])
			if f == 0 {
				continue
			}
			df := float64(ix.df[t])
			idf := math.Log(1 + (n-df+0.5)/(df+0.5))
			norm := 1 - bm25B + bm25B*float64(ix.length[i])/ix.avgLen
			score += idf * f * (bm25K1 + 1) / (f + bm25K1*norm)
		}
		if score > 0 {
			hits = append(hits, Hit{Chunk: ix.chunks[i], Score: score})
		}
	}
	sort.SliceStable(hits, func(a, b int) bool { return hits[a].Score > hits[b].Score })
	if len(hits) > k {
		hits = hits[:k]
	}
	return hits
}

// tokenize lowercases, splits on anything that is not a letter or digit,
// drops common English words and strips a plural "s" so "appointments" matches "appointment".
func tokenize(s string) []string {
	fields := strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	out := fields[:0]
	for _, f := range fields {
		if stopwords[f] {
			continue
		}
		out = append(out, stem(f))
	}
	return out
}

func stem(w string) string {
	if len(w) > 3 && strings.HasSuffix(w, "s") && !strings.HasSuffix(w, "ss") {
		return w[:len(w)-1]
	}
	return w
}

func uniq(in []string) []string {
	seen := map[string]bool{}
	out := in[:0]
	for _, s := range in {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

var stopwords = func() map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(`a an and are as at be by can do does for from has have how i
		if in is it its me my of on or so that the then there this to up was we what when where
		which who why will with you your should would could`) {
		m[w] = true
	}
	return m
}()
