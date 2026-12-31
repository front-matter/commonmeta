package ror

import (
	"archive/zip"
	"bytes"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/parquet-go/parquet-go"
)

// The tests in this file change package variables and don't run in parallel.

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// serve handles all requests with the default transport, and returns a function
// for the number of requests.
func serve(t *testing.T, handler http.HandlerFunc) func() int {
	t.Helper()
	count := 0
	original := http.DefaultTransport
	http.DefaultTransport = transport(func(r *http.Request) (*http.Response, error) {
		count++
		w := httptest.NewRecorder()
		handler(w, r)
		return w.Result(), nil
	})
	t.Cleanup(func() {
		http.DefaultTransport = original
		SetFinder(nil)
		search.results = nil
	})
	return func() int { return count }
}

func TestSearch(t *testing.T) {
	const items = `{"number_of_results":2,"items":[
		{"id":"https://ror.org/021nxhr62","external_ids":[{"type":"fundref","all":["100000999"]}]},
		{"id":"https://ror.org/00k4n6c32","external_ids":[{"type":"fundref","all":["501100000780"]},{"type":"isni","all":["0000 0001 2290 4914"]}]}]}`
	tests := []struct {
		name, id, query, want string
	}{
		{"funder", "https://doi.org/10.13039/501100000780", `"501100000780"`, "https://ror.org/00k4n6c32"},
		{"isni", "https://isni.org/isni/0000000122904914", `"0000 0001 2290 4914"`, "https://ror.org/00k4n6c32"},
		{"other organization in results", "10.13039/501100000781", `"501100000781"`, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			requests := serve(t, func(w http.ResponseWriter, r *http.Request) {
				if got := r.URL.Query().Get("query"); got != tt.query {
					t.Errorf("want query %s, got %s", tt.query, got)
				}
				_, _ = w.Write([]byte(items)) // can't fail
			})
			for range 2 {
				got, err := Search(tt.id)
				if got.ID != tt.want || (tt.want == "") != errors.Is(err, ErrNotFound) {
					t.Errorf("want %q, got %q: %v", tt.want, got.ID, err)
				}
			}
			if requests() != 1 {
				t.Errorf("want the result to be remembered, got %d requests", requests())
			}
		})
	}
}

func TestSearchFinder(t *testing.T) {
	requests := serve(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNotFound) })
	SetFinder(func(id string) (ROR, error) {
		if strings.HasSuffix(id, "00k4n6c32") {
			return ROR{ID: id}, nil
		}
		return ROR{}, ErrNotFound
	})
	if got, err := Search("https://ror.org/00k4n6c32"); err != nil || got.ID == "" || requests() != 0 {
		t.Errorf("want no request, got %d: %v", requests(), err)
	}
	if _, err := Search("https://ror.org/021nxhr62"); !errors.Is(err, ErrNotFound) || requests() != 1 {
		t.Errorf("want ErrNotFound from the API, got %v", err)
	}
}

func TestDownloadLatest(t *testing.T) {
	var archive bytes.Buffer
	z := zip.NewWriter(&archive)
	for name, content := range map[string]string{
		"v2.0-2026-01-01-ror-data.csv":            "id",
		"v2.0-2026-01-01-ror-data.json":           `[{"id":"v1"}]`,
		"v2.0-2026-01-01-ror-data_schema_v2.json": `[{"id":"v2"}]`,
	} {
		f, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	serve(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.String() == latestReleaseURL {
			_, _ = w.Write([]byte(`{"metadata":{"version":"v2.0","publication_date":"2026-01-01"},
				"files":[{"key":"v2.0-2026-01-01-ror-data.zip","links":{"self":"https://zenodo.org/zip"}}]}`))
			return
		}
		_, _ = w.Write(archive.Bytes())
	})
	release, err := FindRelease("")
	if err != nil {
		t.Fatal(err)
	}
	if release.Name() != "v2.0-2026-01-01-ror-data" {
		t.Errorf("unexpected name %s", release.Name())
	}
	list, err := Download(release)
	if err != nil || len(list) != 1 || list[0].ID != "v2" {
		t.Errorf("unexpected organizations %v: %v", list, err)
	}
	if _, err := FindRelease("v9.9"); err == nil {
		t.Error("want an error for an unknown version")
	}
}

// TestLoadParquet checks that the last, incomplete batch is included.
func TestLoadParquet(t *testing.T) {
	want := make([]ROR, 1049)
	for i := range want {
		want[i].ID = "https://ror.org/021nxhr62"
	}
	var b bytes.Buffer
	if err := parquet.Write(&b, want); err != nil {
		t.Fatal(err)
	}
	got, err := LoadAllFromBytes(b.Bytes(), ".parquet")
	if err != nil || len(got) != len(want) || got[len(got)-1].ID == "" {
		t.Errorf("want %d organizations, got %d: %v", len(want), len(got), err)
	}
}
