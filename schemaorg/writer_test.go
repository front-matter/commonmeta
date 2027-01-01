package schemaorg_test

import (
	"encoding/json/v2"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/front-matter/commonmeta/commonmeta"
	"github.com/front-matter/commonmeta/crossref"
	"github.com/front-matter/commonmeta/datacite"
	"github.com/front-matter/commonmeta/doiutils"
	"github.com/front-matter/commonmeta/schemaorg"
	"github.com/google/go-cmp/cmp"
)

func TestWrite(t *testing.T) {
	t.Parallel()

	type testCase struct {
		name string
		id   string
		from string
	}

	testCases := []testCase{
		//{name: "journal article", id: "https://doi.org/10.7554/elife.01567", from: "crossref"},
		//{name: "preprint", id: "https://doi.org/10.1101/097196", from: "crossref"},
		{name: "dataset", id: "https://doi.org/10.5061/dryad.8515", from: "datacite"},
	}
	match := true
	for _, tc := range testCases {
		var data commonmeta.Data
		var err error
		if tc.from == "crossref" {
			data, err = crossref.Fetch(tc.id, match)
		} else if tc.from == "datacite" {
			data, err = datacite.Fetch(tc.id, match)
		}
		if err != nil {
			t.Errorf("Crossref Fetch (%v): error %v", tc.id, err)
		}

		got, err := schemaorg.Write(data)
		if err != nil {
			t.Errorf("Schemaorg Write (%v): error %v", tc.id, err)
		}
		// read json file from testdata folder and convert to Data struct
		doi, ok := doiutils.ValidateDOI(tc.id)
		if !ok {
			t.Fatal(errors.New("invalid doi"))
		}
		filename := strings.ReplaceAll(doi, "/", "_") + ".json"
		filepath := filepath.Join("testdata/writer", filename)
		content, err := os.ReadFile(filepath)
		if err != nil {
			t.Fatal(err)
		}
		var want schemaorg.Schemaorg
		err = json.Unmarshal(content, &want)
		if err != nil {
			t.Fatal(err)
		}
		if diff := cmp.Diff(want, got); diff != "" {
			t.Errorf("Schemaorg Fetch (%v): -want +got %s", tc.id, diff)
		}
	}
}

func person(given, family string, affiliations ...commonmeta.Affiliation) *commonmeta.Person {
	return &commonmeta.Person{GivenName: given, FamilyName: family, Affiliations: affiliations}
}

func TestWriteOffline(t *testing.T) {
	t.Parallel()

	const head = `"@context": "https://schema.org", "@id": "https://doi.org/10.5555/abc", `
	for _, tc := range []struct {
		name string
		data commonmeta.Data
		want string
	}{
		{"blog post", commonmeta.Data{
			Type:          "BlogPost",
			Title:         "A post",
			DatePublished: "2026-08-05",
			Image:         "https://example.org/a.png",
			Contributors:  []commonmeta.Contributor{{Type: "Person", Person: person("Jane", "Doe"), Roles: []string{"Author"}}},
			Container: commonmeta.Container{
				Type: "Blog", Title: "A Blog", URL: "https://example.org", Platform: "Hugo",
				Identifiers: []commonmeta.ContainerIdentifier{{Identifier: "2749-9952", IdentifierType: "ISSN"}},
			},
			Publisher: commonmeta.Organization{Name: "Front Matter"},
		}, `"@type": "BlogPosting", "name": "A post", "datePublished": "2026-08-05", "image": "https://example.org/a.png",
			"author": [{"@type": "Person", "givenName": "Jane", "familyName": "Doe"}],
			"isPartOf": {"@type": "Blog", "name": "A Blog", "issn": "2749-9952", "url": "https://example.org", "provider": {"@type": "Organization", "name": "Hugo"}},
			"publisher": {"@type": "Organization", "name": "Front Matter"}`},
		{"journal article", commonmeta.Data{
			Type:     "JournalArticle",
			Provider: "Crossref",
			Contributors: []commonmeta.Contributor{
				{Type: "Person", Person: person("Jane", "Doe", commonmeta.Affiliation{Identifier: "https://ror.org/03yrm5c26", Name: "CDL"}), Roles: []string{"Author"}},
				{Type: "Organization", Organization: &commonmeta.Organization{Name: "A Group"}, Roles: []string{"Author"}},
				{Type: "Person", Person: person("Ann", "Roe"), Roles: []string{"Editor"}},
			},
			Container: commonmeta.Container{Type: "Journal", Title: "A Journal"},
		}, `"@type": "ScholarlyArticle",
			"author": [
				{"@type": "Person", "givenName": "Jane", "familyName": "Doe", "affiliation": {"@id": "https://ror.org/03yrm5c26", "@type": "Organization", "name": "CDL"}},
				{"@type": "Organization", "name": "A Group"}],
			"editor": [{"@type": "Person", "givenName": "Ann", "familyName": "Roe"}],
			"isPartOf": {"@type": "Periodical", "name": "A Journal"},
			"provider": {"@type": "Organization", "name": "Crossref"}`},
		{"other container", commonmeta.Data{
			Type: "BookChapter", Container: commonmeta.Container{Type: "Book", Title: "A Book"},
		}, `"@type": "BookChapter", "isPartOf": {"@type": "CreativeWork", "additionalType": "Book", "name": "A Book"}`},
		{"dataset", commonmeta.Data{
			Type: "Dataset", Container: commonmeta.Container{Type: "DataRepository", Title: "Dryad"},
		}, `"@type": "Dataset", "includedInDataCatalog": {"@type": "DataCatalog", "name": "Dryad"}`},
		{"dataset without container", commonmeta.Data{Type: "Dataset"}, `"@type": "Dataset"`},
		{"type without mapping", commonmeta.Data{Type: "Other"}, `"@type": "CreativeWork"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			tc.data.ID = "https://doi.org/10.5555/abc"
			b, err := schemaorg.Write(tc.data)
			if err != nil {
				t.Fatal(err)
			}
			var got, want map[string]any
			if err := json.Unmarshal(b, &got); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal([]byte("{"+head+tc.want+"}"), &want); err != nil {
				t.Fatal(err)
			}
			if diff := cmp.Diff(want, got); diff != "" {
				t.Errorf("-want +got %s", diff)
			}
		})
	}
}
