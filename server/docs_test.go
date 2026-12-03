package main

import "testing"

func TestParseDoc(t *testing.T) {
	src := "# Cancel an appointment\r\n\r\nIntro line.\r\n\r\n## Rules\r\nCancel at least 24 hours before.\r\n\r\n## Steps\r\n1. Open the appointment.\r\n"
	d := parseDoc("08-cancel", src)

	if d.Title != "Cancel an appointment" {
		t.Fatalf("title = %q", d.Title)
	}
	want := []string{"Overview", "Rules", "Steps"}
	if len(d.Sections) != len(want) {
		t.Fatalf("got %d sections, want %d: %+v", len(d.Sections), len(want), d.Sections)
	}
	for i, h := range want {
		if d.Sections[i].Heading != h {
			t.Errorf("section %d heading = %q, want %q", i, d.Sections[i].Heading, h)
		}
	}
	if d.Sections[1].Text != "Cancel at least 24 hours before." {
		t.Errorf("rules text = %q", d.Sections[1].Text)
	}
}

func TestLoadDocsRealManual(t *testing.T) {
	docs, err := loadDocs("../docs")
	if err != nil {
		t.Fatal(err)
	}
	if len(docs) != 21 {
		t.Fatalf("got %d topics, want 21", len(docs))
	}
	for _, d := range docs {
		if d.Title == "" || len(d.Sections) == 0 {
			t.Errorf("%s: missing title or sections", d.ID)
		}
	}
}
