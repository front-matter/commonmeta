package orcid

import (
	"encoding/json/v2"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	schema "codeberg.org/front-matter/commonmeta-schema"
	"github.com/front-matter/commonmeta/commonmeta"
)

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := schema.Fixture(name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestReadFixtures(t *testing.T) {
	t.Parallel()
	for input, want := range map[string]string{
		"orcid/0000-0002-0068-716X.json":    "orcid_commonmeta/0000-0002-0068-716X.json",
		"orcid_xml/0000-0002-0068-716X.xml": "orcid_xml_commonmeta/0000-0002-0068-716X.json",
		"orcid_xml/0000-0003-1419-2405.xml": "orcid_xml_commonmeta/0000-0003-1419-2405.json",
	} {
		t.Run(input, func(t *testing.T) {
			t.Parallel()
			got, err := Read(fixture(t, input))
			if err != nil {
				t.Fatal(err)
			}
			var person commonmeta.Person
			if err := json.Unmarshal(fixture(t, want), &person); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, person) {
				t.Errorf("want %+v\ngot  %+v", person, got)
			}
			if _, err := commonmeta.WriteEntity(commonmeta.Entity{Person: &got}); err != nil {
				t.Errorf("not valid: %v", err)
			}

			// reading the written record again returns the same person
			output, err := Write(got)
			if err != nil {
				t.Fatal(err)
			}
			again, err := Read(output)
			if err != nil {
				t.Fatal(err)
			}
			got.DateUpdated = got.DateUpdated[:19] + "Z" // JSON is read in seconds
			if !reflect.DeepEqual(again, got) {
				t.Errorf("round trip: want %+v\ngot  %+v", got, again)
			}
		})
	}
}

func TestRead(t *testing.T) {
	t.Parallel()
	const id = "https://orcid.org/0000-0002-0068-716X"
	tests := []struct {
		name, input string
		want        commonmeta.Person
	}{
		{"person section", `{"last-modified-date":{"value":0},"name":{"given-names":{"value":"Kai"},"family-name":null,"credit-name":null},"biography":null,"path":"/0000-0002-0068-716X/person"}`,
			commonmeta.Person{ID: id, GivenName: "Kai", AssertedBy: "ORCID"}},
		{"private name", `{"orcid-identifier":{"path":"0000-0002-0068-716X"},"person":{"name":null,"addresses":{"address":[]}},"activities-summary":null}`,
			commonmeta.Person{ID: id, AssertedBy: "ORCID"}},
		{"partial dates", `{"orcid-identifier":{"path":"0000-0002-0068-716X"},"activities-summary":{"employments":{"affiliation-group":[{"summaries":[{"employment-summary":{"department-name":"Library","role-title":null,"start-date":{"year":{"value":"2020"},"month":{"value":"3"},"day":null},"end-date":null,"organization":{"name":"A University","disambiguated-organization":{"disambiguated-organization-identifier":"1234","disambiguation-source":"RINGGOLD"}}}}]}]}}}`,
			commonmeta.Person{ID: id, AssertedBy: "ORCID", Affiliations: []commonmeta.Affiliation{{Name: "A University, Library", Identifier: "1234", IdentifierType: "Ringgold", StartDate: "2020-03"}}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := Read([]byte(tt.input))
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("want %+v\ngot  %+v", tt.want, got)
			}
		})
	}
}

func TestReadInvalid(t *testing.T) {
	t.Parallel()
	for name, input := range map[string]string{
		"locked record": `<error:error xmlns:error="http://www.orcid.org/ns/error"><error:response-code>409</error:response-code></error:error>`,
		"other JSON":    `{"title":"A Study"}`,
		"invalid iD":    `{"orcid-identifier":{"path":"1234"},"person":{}}`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if _, err := Read([]byte(input)); !errors.Is(err, ErrNoRecord) {
				t.Errorf("want ErrNoRecord, got %v", err)
			}
		})
	}
}

func TestLoadAll(t *testing.T) {
	t.Parallel()
	persons := []commonmeta.Person{
		{ID: "https://orcid.org/0000-0002-0068-716X", Name: "A", AssertedBy: "ORCID"},
		{ID: "https://orcid.org/0000-0003-1419-2405", Name: "B", AssertedBy: "ORCID"},
	}
	b, err := WriteAll(persons)
	if err != nil {
		t.Fatal(err)
	}
	filename := filepath.Join(t.TempDir(), "orcid.json")
	if err := os.WriteFile(filename, b, 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := LoadAll(filename)
	if err != nil || !reflect.DeepEqual(got, persons) {
		t.Errorf("want %+v, got %+v, %v", persons, got, err)
	}
	if _, err := Write(commonmeta.Person{Name: "no iD"}); err == nil {
		t.Error("want error for a person without ORCID iD")
	}
}

func TestFetch(t *testing.T) {
	t.Parallel()
	record := fixture(t, "orcid_xml/0000-0003-1419-2405.xml")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/0000-0003-1419-2405/record" || r.Header.Get("Accept") != contentType {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(record) // an incomplete response fails the test
	}))
	t.Cleanup(server.Close)
	raw, err := fetch(server.URL, "https://orcid.org/0000-0003-1419-2405")
	if err != nil || string(raw) != string(record) {
		t.Errorf("unexpected record or error: %v", err)
	}
	for _, id := range []string{"0000-0002-0068-716X", "10.5555/12345678"} {
		if _, err := fetch(server.URL, id); err == nil {
			t.Errorf("%s: want error", id)
		}
	}
}
