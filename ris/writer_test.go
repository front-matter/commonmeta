package ris_test

import (
	"strings"
	"testing"

	"github.com/front-matter/commonmeta/commonmeta"
	"github.com/front-matter/commonmeta/ris"
	"github.com/google/go-cmp/cmp"
)

func article() commonmeta.Data {
	return commonmeta.Data{
		ID:            "https://doi.org/10.5555/12345678",
		Type:          "JournalArticle",
		Title:         "A Study of\n Things",
		URL:           "https://example.org/things",
		DatePublished: "2024-05-01",
		Description:   "First line.\r\nER  - not a tag",
		Language:      "en",
		Publisher:     commonmeta.Organization{Name: "Example Press"},
		Container:     commonmeta.Container{Type: "Journal", Title: "Journal of Examples", Volume: "12", Issue: "3", FirstPage: "100", LastPage: "110"},
		Subjects:      []commonmeta.Subject{{Subject: "Examples"}, {Subject: "Things"}},
		Contributors: []commonmeta.Contributor{
			commonmeta.NewPerson("", "Ada", "Lovelace", "", nil, "Author"),
			commonmeta.NewOrganization("", "Example Group", "Author"),
			commonmeta.NewPerson("", "Grace", "Hopper", "", nil, "Editor"),
		},
	}
}

func TestWrite(t *testing.T) {
	t.Parallel()
	got, err := ris.Write(article())
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Join([]string{
		"TY  - JOUR",
		"T1  - A Study of Things",
		"T2  - Journal of Examples",
		"AU  - Lovelace, Ada",
		"AU  - Example Group",
		"DO  - 10.5555/12345678",
		"UR  - https://example.org/things",
		"AB  - First line. ER - not a tag",
		"KW  - Examples",
		"KW  - Things",
		"PY  - 2024",
		"PB  - Example Press",
		"LA  - en",
		"VL  - 12",
		"IS  - 3",
		"SP  - 100",
		"EP  - 110",
		"ER  - ",
		"",
	}, "\r\n")
	if diff := cmp.Diff(want, string(got)); diff != "" {
		t.Errorf("Write mismatch (-want +got):\n%s", diff)
	}
}

func TestWriteTypes(t *testing.T) {
	t.Parallel()
	tests := map[string]string{
		"BlogPost":     "BLOG",
		"Dissertation": "THES",
		"Preprint":     "RPRT",
		"Workflow":     "GEN",
		"":             "GEN",
	}
	for type_, want := range tests {
		t.Run(type_, func(t *testing.T) {
			t.Parallel()
			got, err := ris.Write(commonmeta.Data{Type: type_})
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != "TY  - "+want+"\r\nER  - \r\n" {
				t.Errorf("want type %s, got %q", want, got)
			}
		})
	}
}

func TestWriteAll(t *testing.T) {
	t.Parallel()
	got, err := ris.WriteAll([]commonmeta.Data{article(), article()})
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(got), "\r\nER  - \r\n"); n != 2 {
		t.Errorf("want 2 records, got %d", n)
	}
}
