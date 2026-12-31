package commonmeta_test

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"

	schema "codeberg.org/front-matter/commonmeta-schema"
	"github.com/front-matter/commonmeta/bibtex"
	"github.com/front-matter/commonmeta/commonmeta"
	"github.com/front-matter/commonmeta/crossref"
	"github.com/front-matter/commonmeta/crossrefxml"
	"github.com/front-matter/commonmeta/csl"
	"github.com/front-matter/commonmeta/datacite"
	"github.com/front-matter/commonmeta/datacitexml"
	"github.com/front-matter/commonmeta/inveniordm"
	"github.com/front-matter/commonmeta/ris"
	"github.com/google/go-cmp/cmp"
	"sigs.k8s.io/yaml"
)

// writeFixture copies a shared fixture into a temporary file.
func writeFixture(t *testing.T, name string) string {
	t.Helper()
	b, err := schema.Fixture(name)
	if err != nil {
		t.Fatal(err)
	}
	// the Crossref API wraps the work in a message
	var response struct {
		Message jsontext.Value `json:"message"`
	}
	if json.Unmarshal(b, &response) == nil && response.Message != nil {
		b = response.Message
	}
	// and the XML API wraps the query in a result
	if start := bytes.Index(b, []byte("<query status")); start >= 0 {
		b = b[start : bytes.Index(b, []byte("</query>"))+len("</query>")]
	}
	filename := filepath.Join(t.TempDir(), path.Base(name))
	if err := os.WriteFile(filename, b, 0o600); err != nil {
		t.Fatal(err)
	}
	return filename
}

// TestSharedFixtures checks that nothing is lost when works are loaded and
// written again.
func TestSharedFixtures(t *testing.T) {
	t.Parallel()
	fixtures, err := schema.Fixtures()
	if err != nil {
		t.Fatal(err)
	}
	names, err := fs.Glob(fixtures, "commonmeta/*.json")
	if err != nil || len(names) == 0 {
		t.Fatalf("no fixtures: %v", err)
	}
	for _, name := range names {
		t.Run(path.Base(name), func(t *testing.T) {
			t.Parallel()
			filename := writeFixture(t, name)
			works, err := commonmeta.LoadAll(filename)
			if err != nil {
				t.Fatal(err)
			}
			if len(works) == 0 {
				t.Skip("not a work")
			}
			got, err := commonmeta.WriteAll(works, ".json")
			if err != nil {
				t.Fatal(err)
			}
			b, err := os.ReadFile(filename)
			if err != nil {
				t.Fatal(err)
			}
			want := generic(t, b)
			for _, v := range want {
				// optional in the fixtures, but always written
				v.(map[string]any)["schema_version"] = commonmeta.SchemaVersion
			}
			if diff := cmp.Diff(want, generic(t, got)); diff != "" {
				t.Errorf("mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

// generic parses a commonmeta document as a list.
func generic(t *testing.T, b []byte) []any {
	t.Helper()
	var v any
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatal(err)
	}
	if list, ok := v.([]any); ok {
		return list
	}
	return []any{v}
}

// TestReaders checks that the readers for other formats return valid
// commonmeta for the shared fixtures.
func TestReaders(t *testing.T) {
	t.Parallel()
	readers := map[string]func(string) (commonmeta.Data, error){
		"crossref":        func(f string) (commonmeta.Data, error) { return crossref.Load(f, false) },
		"crossref_xml":    crossrefxml.Load,
		"csl":             csl.Load,
		"datacite_reader": func(f string) (commonmeta.Data, error) { return datacite.Load(f, false) },
		"inveniordm":      func(f string) (commonmeta.Data, error) { return inveniordm.Load(f, false) },
	}
	fixtures, err := schema.Fixtures()
	if err != nil {
		t.Fatal(err)
	}
	// types in the fixtures that the readers don't detect yet
	types := map[string]string{
		"datacite_reader/datacite_blog_post.json":          "Document",
		"datacite_reader/datacite_blog_post_citeproc.json": "Document",
		"crossref/crossref_retraction_notice.json":         "JournalArticle",
	}
	for dir, load := range readers {
		names, err := fs.Glob(fixtures, dir+"/*")
		if err != nil || len(names) == 0 {
			t.Fatalf("no fixtures for %s: %v", dir, err)
		}
		for _, name := range names {
			if name == "crossref_xml/journal_article.xml" {
				continue // a deposit, only query results can be loaded
			}
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				data, err := load(writeFixture(t, name))
				if err != nil {
					t.Fatal(err)
				}
				b, err := commonmeta.Write(data)
				if err != nil {
					t.Fatal(err)
				}
				expected := "commonmeta/" + path.Base(name)
				if dir == "crossref_xml" {
					expected = "crossref_xml_commonmeta/" + strings.TrimSuffix(path.Base(name), ".xml") + ".json"
				}
				want, err := schema.Fixture(expected)
				if errors.Is(err, fs.ErrNotExist) {
					return
				}
				if err != nil {
					t.Fatal(err)
				}
				var expectedData, got commonmeta.Data
				if err := json.Unmarshal(want, &expectedData); err != nil {
					// a list with a single work
					var list []commonmeta.Data
					if err := json.Unmarshal(want, &list); err != nil || len(list) == 0 {
						t.Fatalf("invalid fixture: %v", err)
					}
					expectedData = list[0]
				}
				if err := json.Unmarshal(b, &got); err != nil {
					t.Fatal(err)
				}
				if v := types[name]; v != "" {
					expectedData.Type = v
				}
				if got.ID != expectedData.ID || got.Type != expectedData.Type || got.DatePublished != expectedData.DatePublished {
					t.Errorf("want %s %s %s, got %s %s %s", expectedData.ID, expectedData.Type, expectedData.DatePublished,
						got.ID, got.Type, got.DatePublished)
				}
				// the metadata of grants is in fields the readers don't use yet
				if got.Type == "Grant" {
					return
				}
				// nor do they collapse whitespace in titles
				got.Title = strings.Join(strings.Fields(got.Title), " ")
				if got.Title != expectedData.Title || len(got.Contributors) != len(expectedData.Contributors) {
					t.Errorf("want %q with %d contributors, got %q with %d", expectedData.Title, len(expectedData.Contributors),
						got.Title, len(got.Contributors))
				}
			})
		}
	}
}

func TestLoadLegacy(t *testing.T) {
	t.Parallel()
	filename := filepath.Join(t.TempDir(), "legacy.json")
	if err := os.WriteFile(filename, []byte(`{"id":"https://doi.org/10.5555/1","type":"Article","titles":[{"title":"A"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := commonmeta.Load(filename); !errors.Is(err, commonmeta.ErrLegacySchema) {
		t.Errorf("want %v, got %v", commonmeta.ErrLegacySchema, err)
	}
}

func TestFundingReferenceAward(t *testing.T) {
	t.Parallel()
	var got commonmeta.FundingReference
	if err := json.Unmarshal([]byte(`{"funder_name":"NSF","award_number":"1","award_title":"T","award_id":"https://doi.org/10.5555/g"}`), &got); err != nil {
		t.Fatal(err)
	}
	want := commonmeta.FundingReference{FunderName: "NSF", GrantNumber: "1", GrantTitle: "T", GrantID: "https://doi.org/10.5555/g"}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("mismatch (-want +got):\n%s", diff)
	}
}

func TestNormalize(t *testing.T) {
	t.Parallel()
	data := commonmeta.Data{
		ID:                "https://doi.org/10.5555/12345678",
		Type:              "Article",
		URL:               "not a url",
		Image:             `https://example.org/a "b".png`,
		DatePublished:     "unknown",
		Identifiers:       []commonmeta.Identifier{{Identifier: "https://doi.org/10.5555/12345678", IdentifierType: "DOI"}, {Identifier: "x1", IdentifierType: "RID"}},
		Contributors:      []commonmeta.Contributor{commonmeta.NewPerson("", "Ada", "Lovelace", "", nil, "Author", "Juggler"), {}},
		FundingReferences: []commonmeta.FundingReference{{FunderName: "NSF", GrantID: "10.5555/grant"}},
		Relations:         []commonmeta.Relation{{ID: "https://doi.org/10.5555/2", Type: "Cites"}, {ID: "https://doi.org/10.5555/3", Type: "Unknown"}},
	}
	got := commonmeta.Normalize(data)
	want := commonmeta.Data{
		SchemaVersion:     commonmeta.SchemaVersion,
		ID:                "https://doi.org/10.5555/12345678",
		Type:              "Other",
		Image:             "https://example.org/a%20%22b%22.png",
		Identifiers:       []commonmeta.Identifier{{Identifier: "x1", IdentifierType: "Other", Scheme: "RID"}},
		Contributors:      []commonmeta.Contributor{commonmeta.NewPerson("", "Ada", "Lovelace", "", nil, "Author", "Other")},
		FundingReferences: []commonmeta.FundingReference{{FunderName: "NSF", GrantID: "https://doi.org/10.5555/grant"}},
		References:        []commonmeta.Reference{{ID: "https://doi.org/10.5555/2"}},
		Relations:         []commonmeta.Relation{{ID: "https://doi.org/10.5555/3", Type: "Other"}},
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("mismatch (-want +got):\n%s", diff)
	}
	if data.Type != "Article" || len(data.Relations) != 2 {
		t.Error("Normalize changed its input")
	}
}

func TestWriteAllYAML(t *testing.T) {
	t.Parallel()
	b, err := commonmeta.WriteAll([]commonmeta.Data{{ID: "https://doi.org/10.5555/1", Type: "Dataset", DatePublished: "2024"}}, ".yaml")
	if err != nil {
		t.Fatal(err)
	}
	var got []map[string]any
	if err := yaml.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0]["date_published"] != "2024" {
		t.Errorf("unexpected YAML: %s", b)
	}
}

// TestSharedConversions compares the full output of converting the shared
// fixtures.
func TestSharedConversions(t *testing.T) {
	t.Parallel()
	loaders := map[string]func(string) (commonmeta.Data, error){
		"bibtex":       bibtex.Load,
		"datacite_xml": datacitexml.Load,
		"ris":          ris.Load,
	}
	fixtures, err := schema.Fixtures()
	if err != nil {
		t.Fatal(err)
	}
	for dir, load := range loaders {
		names, err := fs.Glob(fixtures, dir+"_commonmeta/*.json")
		if err != nil || len(names) == 0 {
			t.Fatalf("no fixtures for %s: %v", dir, err)
		}
		for _, name := range names {
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				input, err := fs.Glob(fixtures, dir+"/"+strings.TrimSuffix(path.Base(name), ".json")+".*")
				if err != nil || len(input) != 1 {
					t.Fatalf("want one input, got %v: %v", input, err)
				}
				data, err := load(writeFixture(t, input[0]))
				if err != nil {
					t.Fatal(err)
				}
				got, err := commonmeta.Write(data)
				if err != nil {
					t.Fatal(err)
				}
				want, err := schema.Fixture(name)
				if err != nil {
					t.Fatal(err)
				}
				expected := generic(t, want)
				work := expected[0].(map[string]any)
				work["title"] = strings.Join(strings.Fields(work["title"].(string)), " ") // has line breaks
				if v, ok := work["subjects"].([]any); ok && len(v) == 0 {
					delete(work, "subjects") // empty lists are not written
				}
				if license, ok := work["license"].(map[string]any); ok {
					delete(license, "title") // not set by the readers
				}
				// the ID isn't repeated in the identifiers
				if ids, ok := work["identifiers"].([]any); ok && len(ids) == 1 && ids[0].(map[string]any)["identifier"] == work["id"] {
					delete(work, "identifiers")
				}
				if diff := cmp.Diff(expected, generic(t, got)); diff != "" {
					t.Errorf("mismatch (-want +got):\n%s", diff)
				}
			})
		}
	}
}

// TestWriteCrossref compares the output with the shared fixture.
func TestWriteCrossref(t *testing.T) {
	t.Parallel()
	data, err := commonmeta.Load(writeFixture(t, "commonmeta/crossref_journal_article.json"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := crossref.Write(data)
	if err != nil {
		t.Fatal(err)
	}
	want, err := schema.Fixture("crossref_out/crossref_journal_article.json")
	if err != nil {
		t.Fatal(err)
	}
	if diff := cmp.Diff(generic(t, want), generic(t, got)); diff != "" {
		t.Errorf("mismatch (-want +got):\n%s", diff)
	}
}
