package main

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func bothManuals(t *testing.T) (en, th []Doc) {
	t.Helper()
	en, err := loadDocs("../docs")
	if err != nil {
		t.Fatal(err)
	}
	if th, err = loadThaiDocs("../docs"); err != nil {
		t.Fatal(err)
	}
	return en, th
}

func keywordBoth(t *testing.T) retriever {
	en, th := bothManuals(t)
	return langRetriever{en: keywordRetriever{newSearchIndex(en)}, th: keywordRetriever{newThaiSearchIndex(th)}}
}

// Both manuals must have the same topics and sections, in the same order.
func TestThaiManualMatchesEnglish(t *testing.T) {
	en, th := bothManuals(t)
	if len(en) != len(th) {
		t.Fatalf("%d English topics, %d Thai", len(en), len(th))
	}
	for i := range en {
		if en[i].ID != th[i].ID || len(en[i].Sections) != len(th[i].Sections) {
			t.Errorf("%s has %d sections, Thai %s has %d", en[i].ID, len(en[i].Sections), th[i].ID, len(th[i].Sections))
		}
		if !hasThai(th[i].Title) {
			t.Errorf("%s: title is not Thai", th[i].ID)
		}
	}
}

// Every question the web app suggests must lead to its topic, to the same section in both languages
// (not the intro), and together they must cover the whole manual.
func TestSuggestedQuestions(t *testing.T) {
	b, err := os.ReadFile("../web/src/suggestions.json")
	if err != nil {
		t.Fatal(err)
	}
	var groups []struct {
		Items []struct{ Doc, En, Th string }
	}
	if err := json.Unmarshal(b, &groups); err != nil {
		t.Fatal(err)
	}
	r := keywordBoth(t)
	covered := map[string]bool{}
	for _, g := range groups {
		for _, it := range g.Items {
			covered[it.Doc] = true
			var top []string
			for _, q := range []string{it.En, it.Th} {
				hits, _ := r.search(context.Background(), q, topK)
				if len(hits) == 0 || hits[0].DocID != it.Doc {
					t.Errorf("%q: want %s first, got %v", q, it.Doc, ids(hits))
				} else {
					top = append(top, hits[0].ID)
					if hits[0].Heading == overviewHeading || hits[0].Heading == "ภาพรวม" {
						t.Errorf("%q finds only the intro", q)
					}
				}
			}
			if len(top) == 2 && top[0] != top[1] {
				t.Errorf("%q finds %s but %q finds %s", it.En, top[0], it.Th, top[1])
			}
		}
	}
	if len(covered) != 21 {
		t.Errorf("suggestions cover %d of 21 topics", len(covered))
	}
}

func ids(hits []Hit) (out []string) {
	for _, h := range hits {
		out = append(out, h.ID)
	}
	return out
}

// Known limit: a very short question can still match by accident ("ใครเป็นนายก" shares "นาย").
func TestThaiOffTopicFindsNothing(t *testing.T) {
	r := keywordBoth(t)
	for _, q := range []string{"พรุ่งนี้อากาศเป็นยังไง", "สั่งพิซซ่าที่ไหนดี", "ราคาทองวันนี้เท่าไร", "แนะนำหนังสนุกๆ หน่อย", "เขียนโค้ด python ให้หน่อย"} {
		if hits, _ := r.search(context.Background(), q, topK); len(hits) != 0 {
			t.Errorf("%q should find nothing, got %v (%.2f)", q, ids(hits), hits[0].Score)
		}
	}
}

// Questions in everyday Thai, not in the manual's own words.
func TestThaiEverydayQuestions(t *testing.T) {
	r := keywordBoth(t)
	for q, want := range map[string]string{
		"ข้อมูลคนไข้เก็บไว้กี่ปี":             "21-faq",
		"หมอลา แล้วคนไข้ที่นัดไว้ต้องทำยังไง": "10-doctor-schedules",
		"จองนัดล่วงหน้าได้นานสุดกี่วัน":       "06-book-appointment",
	} {
		hits, _ := r.search(context.Background(), q, topK)
		if len(hits) == 0 || hits[0].DocID != want {
			t.Errorf("%q: want %s first, got %v", q, want, ids(hits))
		}
	}
}

func TestStripComments(t *testing.T) {
	if got := stripComments("a\n\n<!-- x\ny -->\nb"); got != "a\nb" {
		t.Errorf("got %q", got)
	}
}

// The demo answer quotes the best section, never the hidden comment in it.
func TestDemoAnswerQuotesManual(t *testing.T) {
	r := keywordBoth(t)
	for q, want := range map[string]string{
		"What are the booking rules?":  "90 days",
		"กติกาการจองมีอะไรบ้าง":        "90 วัน",
		"Check-in window closed error": "15 minutes",
	} {
		hits, _ := r.search(context.Background(), q, topK)
		got := mockAnswer(q, hits, true)
		if !strings.Contains(got, want) || !strings.Contains(got, "[1]") || strings.Contains(got, "<!--") {
			t.Errorf("%s: got\n%s", q, got)
		}
	}
}
