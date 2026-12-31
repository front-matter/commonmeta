package ris_test

import (
	"testing"

	"github.com/front-matter/commonmeta/ris"
)

func TestReadAll(t *testing.T) {
	t.Parallel()
	list, err := ris.ReadAll([]byte("\ufeffTY  - JOUR\r\nT1  - A long\r\n  title\r\nAU  - Lovelace, Ada\r\nDO  - 10.5555/ABC\r\nPY  - 2024/03/15\r\nJF  - Journal\r\nSP  - 1\r\nEP  - 9\r\nER  - \r\n\r\nTY  - RPRT\nTI  - Second\nUR  - https://example.org/2\nPY  - 2024/3/Spring\nER  -\n"))
	if err != nil || len(list) != 2 {
		t.Fatalf("want 2 works, got %d: %v", len(list), err)
	}
	one, two := list[0], list[1]
	if one.ID != "https://doi.org/10.5555/abc" || one.Title != "A long title" || one.DatePublished != "2024-03-15" ||
		one.Type != "JournalArticle" || one.Container.Title != "Journal" || one.Container.FirstPage != "1" || one.Container.LastPage != "9" || len(one.Contributors) != 1 {
		t.Errorf("unexpected article %+v", one)
	}
	if two.ID != "https://example.org/2" || two.Type != "Report" || two.DatePublished != "2024-03" {
		t.Errorf("unexpected report %+v", two)
	}
}

func TestReadNothing(t *testing.T) {
	t.Parallel()
	for _, input := range []string{"", "not RIS", "ER  - "} {
		if _, err := ris.Read([]byte(input)); err == nil {
			t.Errorf("%q: want an error", input)
		}
	}
}
