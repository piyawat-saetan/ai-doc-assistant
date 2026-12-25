package main

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Doc is one manual topic: one Markdown file in docs/.
type Doc struct {
	ID       string    `json:"id"`
	Title    string    `json:"title"`
	Sections []Section `json:"sections"`
}

// overviewHeading names the text before the first "##".
const overviewHeading = "Overview"

// Section is the text under one "##" heading. Sections are the chunks used for retrieval later.
type Section struct {
	Heading string `json:"heading"`
	Text    string `json:"text"`
}

func loadDocs(dir string) ([]Doc, error) {
	paths, err := filepath.Glob(filepath.Join(dir, "*.md"))
	if err != nil {
		return nil, err
	}
	sort.Strings(paths)

	docs := make([]Doc, 0, len(paths))
	for _, p := range paths {
		b, err := os.ReadFile(p)
		if err != nil {
			return nil, err
		}
		id := strings.TrimSuffix(filepath.Base(p), ".md")
		docs = append(docs, parseDoc(id, string(b)))
	}
	return docs, nil
}

func parseDoc(id, src string) Doc {
	doc := Doc{ID: id}
	var cur *Section
	var body []string

	flush := func() {
		if cur != nil {
			cur.Text = strings.TrimSpace(strings.Join(body, "\n"))
			doc.Sections = append(doc.Sections, *cur)
		}
		body = nil
	}

	for _, line := range strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n") {
		switch {
		case strings.HasPrefix(line, "## "):
			flush()
			cur = &Section{Heading: strings.TrimSpace(line[3:])}
		case strings.HasPrefix(line, "# ") && doc.Title == "":
			doc.Title = strings.TrimSpace(line[2:])
		default:
			if cur == nil {
				// Text before the first "##" becomes an "Overview" section.
				cur = &Section{Heading: overviewHeading}
			}
			body = append(body, line)
		}
	}
	flush()

	// Drop empty sections (e.g. a blank Overview).
	out := doc.Sections[:0]
	for _, s := range doc.Sections {
		if s.Text != "" {
			out = append(out, s)
		}
	}
	doc.Sections = out
	return doc
}
