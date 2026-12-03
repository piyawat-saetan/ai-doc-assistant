package main

import (
	"reflect"
	"testing"
)

func TestTokenize(t *testing.T) {
	got := tokenize("How do I cancel the Appointments? (24 hours)")
	want := []string{"cancel", "appointment", "24", "hour"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("tokenize = %v, want %v", got, want)
	}
}

func realIndex(t *testing.T) *searchIndex {
	t.Helper()
	docs, err := loadDocs("../docs")
	if err != nil {
		t.Fatal(err)
	}
	return newSearchIndex(docs)
}

// The expected topic should be among the topK sections sent to the model.
// Rank 1 is not required: ranking is tuned later against the eval set (P3), not this smoke test.
func TestSearchRealManual(t *testing.T) {
	ix := realIndex(t)
	cases := []struct{ q, wantDoc string }{
		{"How do I cancel an appointment?", "08-cancel-appointment"},
		{"How do I reschedule an appointment?", "07-reschedule-appointment"},
		{"What does Slot no longer available mean?", "20-common-errors"},
		{"I forgot my password", "01-sign-in"},
		{"how to print an appointment card", "16-print-appointment-card"},
	}
	for _, c := range cases {
		hits := ix.search(c.q, topK)
		var got []string
		found := false
		for _, h := range hits {
			got = append(got, h.ID)
			found = found || h.DocID == c.wantDoc
		}
		if !found {
			t.Errorf("%q: %s not in top %d: %v", c.q, c.wantDoc, topK, got)
		}
	}
}

// Known miss, kept visible on purpose: the reschedule topic never says "move", and the
// cancel topic does ("To move an appointment to another time, use Reschedule"), so keyword
// search ranks cancel first and reschedule not at all. Embeddings (P2b) should fix this.
func TestSearchKnownMissSynonym(t *testing.T) {
	for _, h := range realIndex(t).search("Can I move an appointment to another day?", topK) {
		if h.DocID == "07-reschedule-appointment" {
			t.Log("reschedule is now found for \"move\"; update this note and the plan")
			return
		}
	}
	t.Log("known miss: \"move\" does not find the reschedule topic (keyword search)")
}

func TestSearchNoMatch(t *testing.T) {
	ix := realIndex(t)
	if hits := ix.search("ยกเลิกนัดยังไง", 4); len(hits) != 0 {
		t.Errorf("Thai question should find nothing in the English manual yet, got %d hits", len(hits))
	}
	if hits := ix.search("how is it", 4); len(hits) != 0 {
		t.Errorf("stopwords only should find nothing, got %d hits", len(hits))
	}
	if hits := ix.search("appointment", 3); len(hits) != 3 {
		t.Errorf("k not applied: got %d hits", len(hits))
	}
}
