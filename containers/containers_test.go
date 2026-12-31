package containers

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	schema "codeberg.org/front-matter/commonmeta-schema"
	"github.com/front-matter/commonmeta/commonmeta"
)

func TestParseIdentifier(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct{ input, id, type_ string }{
		{"S7407056926", "https://openalex.org/S7407056926", OpenAlex},
		{"https://openalex.org/S7407056926", "https://openalex.org/S7407056926", OpenAlex},
		{"https://openalex.org/W2741809807", "", ""},
		{"2749-9952", "2749-9952", ISSN},
		{"ISSN: 0317-847x", "0317-847X", ISSN},
		{"https://portal.issn.org/resource/ISSN/2749-9952", "2749-9952", ISSN},
		{"978-3-16-148410-0", "9783161484100", ISBN},
		{"0-306-40615-2", "0306406152", ISBN},
		{"9783161484101", "", ""},
		{"10.53731/Front_Matter", "https://doi.org/10.53731/front_matter", DOI},
		{"cern.zenodo", "cern.zenodo", DataCite},
		{"datacite:cern.zenodo", "cern.zenodo", DataCite},
		{"missing.json", "", ""},
		{"zenodo", "", ""},
		{"", "", ""},
	} {
		t.Run(tt.input, func(t *testing.T) {
			t.Parallel()
			if id, type_ := ParseIdentifier(tt.input); id != tt.id || type_ != tt.type_ {
				t.Errorf("want %q %q, got %q %q", tt.id, tt.type_, id, type_)
			}
			if want := tt.type_ != "" && tt.type_ != DOI; IsIdentifier(tt.input) != want {
				t.Errorf("IsIdentifier: want %t", want)
			}
		})
	}
}

func TestReadFixtures(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		folder, name string
		read         func([]byte) (commonmeta.Container, error)
	}{
		{"openalex_source", "openalex_source_journal", ReadOpenAlex},
		{"openalex_source", "openalex_source_repository_zenodo", ReadOpenAlex},
		{"openalex_source", "openalex_source_blog_front_matter", ReadOpenAlex},
		{"datacite_client", "datacite_client_zenodo", ReadDataCite},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			input, err := schema.Fixture(tt.folder + "/" + tt.name + ".json")
			if err != nil {
				t.Fatal(err)
			}
			b, err := schema.Fixture("commonmeta/" + tt.name + ".json")
			if err != nil {
				t.Fatal(err)
			}
			var want commonmeta.Container
			if err := json.Unmarshal(b, &want); err != nil {
				t.Fatal(err)
			}
			got, err := tt.read(input)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("want %+v\ngot  %+v", want, got)
			}
			if _, err := commonmeta.WriteEntity(commonmeta.Entity{Container: &got}); err != nil {
				t.Errorf("not valid: %v", err)
			}
		})
	}
}

const journal = `{"DOI":"10.5555/journal","type":"journal","title":["A Journal"],"publisher":"A Publisher","ISSN":["2749-9952","1234-5679"],"URL":"https://doi.org/10.5555/journal"}`

func TestReadCrossref(t *testing.T) {
	t.Parallel()
	c, err := ReadCrossref([]byte(journal))
	if err != nil {
		t.Fatal(err)
	}
	want := []commonmeta.ContainerIdentifier{
		{Identifier: "https://doi.org/10.5555/journal", IdentifierType: DOI},
		{Identifier: "2749-9952", IdentifierType: ISSN},
		{Identifier: "1234-5679", IdentifierType: ISSN},
	}
	if c.Type != "Journal" || c.Title != "A Journal" || c.Publisher == nil || c.Publisher.Name != "A Publisher" || !reflect.DeepEqual(c.Identifiers, want) {
		t.Errorf("unexpected container: %+v", c)
	}
	// the ISSN of a book is that of the book series
	c, err = ReadCrossref([]byte(`{"DOI":"10.5555/book","type":"book","title":["A Book"],"ISSN":["2197-5744"],"ISBN":["9783161484100"]}`))
	if err != nil || c.Identifier(ISSN) != "" || c.Identifier(ISBN) != "9783161484100" {
		t.Errorf("unexpected book: %+v, %v", c, err)
	}
	if _, err := ReadCrossref([]byte(`{"DOI":"10.5555/1","type":"journal-article"}`)); !errors.Is(err, ErrNoContainer) {
		t.Errorf("want ErrNoContainer, got %v", err)
	}
}

func TestMerge(t *testing.T) {
	t.Parallel()
	a := commonmeta.Container{Type: "Journal", Title: "A", Identifiers: commonmeta.ContainerIdentifiers("2749-9952", ISSN)}
	b := commonmeta.Container{Title: "B", Country: "DE", Publisher: &commonmeta.ContainerPublisher{Name: "Front Matter"},
		Identifiers: []commonmeta.ContainerIdentifier{{Identifier: "2749-9952", IdentifierType: ISSN}, {Identifier: "S1", IdentifierType: OpenAlex}}}
	got := Merge(a, b)
	if got.Type != "Blog" || got.Title != "A" || got.Country != "DE" || len(got.Identifiers) != 2 || len(a.Identifiers) != 1 {
		t.Errorf("unexpected container: %+v", got)
	}
}

func testClient(t *testing.T, handler func(path string, query map[string][]string) (int, string)) *Client {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		status, body := handler(r.URL.Path, r.URL.Query())
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body)) // an incomplete response fails the test
	}))
	t.Cleanup(server.Close)
	return &Client{OpenAlexAPI: server.URL, CrossrefAPI: server.URL, DataCiteAPI: server.URL, Snapshot: server.URL, backoff: time.Millisecond}
}

func TestFetch(t *testing.T) {
	t.Parallel()
	busy := true
	c := testClient(t, func(path string, query map[string][]string) (int, string) {
		switch {
		case path == "/sources/issn:2749-9952" && busy:
			busy = false
			return http.StatusTooManyRequests, ""
		case path == "/sources/issn:2749-9952":
			return http.StatusOK, `{"id":"https://openalex.org/S1","type":"journal","display_name":"OpenAlex Title","issn":["2749-9952"],"host_organization":null}`
		case path == "/works" && strings.HasPrefix(query["filter"][0], "issn:"):
			return http.StatusOK, `{"message":{"items":[` + journal + `]}}`
		case path == "/works":
			return http.StatusOK, `{"message":{"items":[]}}`
		case path == "/clients/cern.zenodo":
			return http.StatusOK, `{"data":{"id":"cern.zenodo","attributes":{"name":"Zenodo","clientType":"repository","language":null,"issn":[]}}}`
		}
		return http.StatusNotFound, ""
	})
	for _, tt := range []struct{ id, title, doi string }{
		{"2749-9952", "OpenAlex Title", "https://doi.org/10.5555/journal"},
		{"1234-5679", "A Journal", "https://doi.org/10.5555/journal"}, // not in OpenAlex
		{"cern.zenodo", "Zenodo", ""},
	} {
		got, err := c.Fetch(t.Context(), tt.id)
		if err != nil || got.Title != tt.title || got.Identifier(DOI) != tt.doi {
			t.Errorf("%s: unexpected container %+v, %v", tt.id, got, err)
		}
	}
	for _, id := range []string{"S99", "9783161484100", "cern.missing"} {
		if _, err := c.Fetch(t.Context(), id); !errors.Is(err, ErrNotFound) {
			t.Errorf("%s: want ErrNotFound, got %v", id, err)
		}
	}
}

func TestEach(t *testing.T) {
	t.Parallel()
	var zipped bytes.Buffer
	w := gzip.NewWriter(&zipped)
	_, err := w.Write([]byte("{\"id\":\"https://openalex.org/S1\",\"display_name\":\"One\"}\n{\"id\":\"https://openalex.org/S2\",\"display_name\":\"Two\"}\n{\"id\":null}\n"))
	if err = errors.Join(err, w.Close()); err != nil {
		t.Fatal(err)
	}
	c := testClient(t, func(path string, query map[string][]string) (int, string) {
		switch path {
		case "/data/jsonl/sources/manifest.json":
			return http.StatusOK, `{"date":"2026-10-14","record_count":3,"files":[{"url":"s3://openalex/data/jsonl/sources/part_0000.gz"}]}`
		case "/data/jsonl/sources/part_0000.gz":
			return http.StatusOK, zipped.String()
		case "/works":
			switch query["cursor"][0] {
			case "*":
				return http.StatusOK, `{"message":{"next-cursor":"a+b","items":[` + journal + `]}}`
			case "a+b":
				return http.StatusOK, `{"message":{"next-cursor":"c","items":[` + journal + `]}}`
			}
			return http.StatusOK, `{"message":{"next-cursor":"d","items":[]}}`
		case "/clients":
			return http.StatusOK, fmt.Sprintf(`{"data":[{"id":"a.b%s","attributes":{"name":"A"}}],"meta":{"totalPages":2}}`, query["page[number]"][0])
		}
		return http.StatusNotFound, ""
	})
	for name, tt := range map[string]struct {
		each func(context.Context, func([]commonmeta.Container) error) error
		want []string
	}{
		"openalex": {c.EachOpenAlex, []string{"https://openalex.org/S1", "https://openalex.org/S2"}},
		"crossref": {c.EachCrossref, []string{"https://doi.org/10.5555/journal", "https://doi.org/10.5555/journal"}},
		"datacite": {c.EachDataCite, []string{"a.b1", "a.b2"}},
	} {
		t.Run(name, func(t *testing.T) {
			var got []string
			err := tt.each(t.Context(), func(list []commonmeta.Container) error {
				for _, container := range list {
					got = append(got, container.Identifier(""))
				}
				return nil
			})
			if err != nil || !slices.Equal(got, tt.want) {
				t.Errorf("want %v, got %v, %v", tt.want, got, err)
			}
		})
	}
}

func TestEachWork(t *testing.T) {
	t.Parallel()
	c := testClient(t, func(path string, query map[string][]string) (int, string) {
		if path == "/dois" {
			return http.StatusOK, `{"data":[
				{"id":"10.5555/part","attributes":{"relatedIdentifiers":[{"relatedIdentifier":"2749-9952","relationType":"IsPartOf"}]}},
				{"id":"10.5555/cites","attributes":{"relatedIdentifiers":[{"relatedIdentifier":"2749-9952","relationType":"References"}]}}]}`
		}
		if strings.HasPrefix(query["filter"][0], "issn:") {
			return http.StatusOK, `{"message":{"items":[` + journal + `,{"DOI":"10.5555/A"},{"DOI":"10.5555/b"}]}}`
		}
		return http.StatusOK, `{"message":{"items":[{"DOI":"10.5555/a"},{"DOI":"10.5555/c"}]}}`
	})
	container, err := ReadCrossref([]byte(strings.Replace(journal, `,"1234-5679"`, "", 1)))
	if err != nil {
		t.Fatal(err)
	}
	all := []string{"10.5555/a", "10.5555/b", "10.5555/c", "10.5555/part"}
	for _, count := range []int{1, 10} {
		var got []string
		err := c.EachWork(t.Context(), container, 10, func(w RawWork) (bool, error) {
			got = append(got, w.DOI)
			return len(got) < count, nil
		})
		if want := all[:min(count, len(all))]; err != nil || !slices.Equal(got, want) {
			t.Errorf("want %v, got %v, %v", want, got, err)
		}
	}
}
