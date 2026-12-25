package main

import (
	"context"
	"path/filepath"
	"regexp"
)

// The manual exists in English (docs/) and Thai (docs/th/, same file names and section order).

// thaiMinMatch is the share of a Thai question that a section must match in keyword search.
// Thai is indexed as 3-letter pieces, so unrelated text often shares one or two by accident.
const thaiMinMatch = 0.25

func loadThaiDocs(docsDir string) ([]Doc, error) {
	docs, err := loadDocs(filepath.Join(docsDir, "th"))
	for i := range docs {
		for j := range docs[i].Sections {
			if docs[i].Sections[j].Heading == overviewHeading {
				docs[i].Sections[j].Heading = "ภาพรวม"
			}
		}
	}
	return docs, err
}

func newThaiSearchIndex(docs []Doc) *searchIndex {
	ix := newSearchIndex(docs)
	ix.minMatch = thaiMinMatch
	return ix
}

// langRetriever searches the Thai manual for questions with Thai letters, otherwise the English one,
// so the cited sections are in the language of the question.
type langRetriever struct{ en, th retriever }

func (l langRetriever) name() string { return l.en.name() + ", English + Thai manuals" }

func (l langRetriever) search(ctx context.Context, q string, k int) ([]Hit, error) {
	if hasThai(q) {
		return l.th.search(ctx, q, k)
	}
	return l.en.search(ctx, q, k)
}

var htmlComment = regexp.MustCompile(`(?s)\s*<!--.*?-->`)

// stripComments removes HTML comments, which a rendered manual page would not show either.
func stripComments(s string) string { return htmlComment.ReplaceAllString(s, "") }
