package csl

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestFetch(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Accept"); got != contentType {
			t.Errorf("want Accept %s, got %s", contentType, got)
		}
		body := map[string]string{
			"/10.5555/csl":  `{"type":"article-journal","title":"A Study","issued":{"date-parts":[[2024,5]]}}`,
			"/10.5555/html": `<!DOCTYPE html><html></html>`,
			"/10.5555/none": `{}`,
		}[r.URL.Path]
		if body == "" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(body)) // an incomplete response fails the test
	}))
	t.Cleanup(server.Close)

	tests := []struct {
		doi string
		ok  bool
	}{
		{"https://doi.org/10.5555/csl", true},
		{"10.5555/html", false},
		{"10.5555/none", false},
		{"10.5555/missing", false},
		{"not a doi", false},
	}
	for _, tt := range tests {
		t.Run(tt.doi, func(t *testing.T) {
			t.Parallel()
			data, err := fetch(server.URL, tt.doi)
			if (err == nil) != tt.ok {
				t.Fatalf("unexpected error: %v", err)
			}
			if tt.ok && (data.ID != "https://doi.org/10.5555/csl" || data.Title != "A Study" || data.DatePublished != "2024-05") {
				t.Errorf("unexpected work: %+v", data)
			}
		})
	}
}

func TestReadISSN(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct{ name, issn, want string }{
		{"with extra info", `"1234-567x (Electronic)"`, "1234-567X"},
		{"list without hyphen", `["13481320","21866139"]`, "1348-1320"},
		{"several in a string", `"03905551, 03905551"`, "0390-5551"},
		{"invalid", `"n/a"`, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			data, err := Read(Content{CSL: &CSL{Type: "article-journal", Page: "1–3"}, ISSN: []byte(tt.issn)})
			if err != nil {
				t.Fatal(err)
			}
			if got := data.Container.Identifier("ISSN"); got != tt.want {
				t.Errorf("want ISSN %q, got %q", tt.want, got)
			}
			if data.Container.FirstPage != "1" || data.Container.LastPage != "3" {
				t.Errorf("want pages 1 and 3, got %s and %s", data.Container.FirstPage, data.Container.LastPage)
			}
		})
	}
}
