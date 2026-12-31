package schemaorg_test

import (
	"encoding/json/v2"
	"os"
	"path/filepath"
	"testing"

	"github.com/front-matter/commonmeta/commonmeta"
	"github.com/front-matter/commonmeta/schemaorg"
	"github.com/google/go-cmp/cmp"
)

func TestWriteEntity(t *testing.T) {
	t.Parallel()
	lat, lng := 49.2, -123.1
	tests := []struct {
		name string
		in   commonmeta.Entity
		want string
	}{
		{"person", commonmeta.Entity{Person: &commonmeta.Person{
			ID: "https://orcid.org/0000-0002-1825-0097", GivenName: "Josiah", FamilyName: "Carberry",
			Affiliations: []commonmeta.Affiliation{
				{Identifier: "https://ror.org/05gq02987", IdentifierType: "ROR", Name: "Brown University"},
				{Name: "Former University", EndDate: "2001"},
			},
			Identifiers: []commonmeta.Identifier{{Identifier: "Q42410431", IdentifierType: "Wikidata"}, {Identifier: "A-1", IdentifierType: "RID"}},
			URLs:        []commonmeta.NamedURL{{URL: "https://example.org/josiah"}},
		}}, `{"@context":"https://schema.org","@id":"https://orcid.org/0000-0002-1825-0097","@type":"Person",
			"name":"Josiah Carberry","givenName":"Josiah","familyName":"Carberry",
			"affiliation":[{"@id":"https://ror.org/05gq02987","@type":"Organization","name":"Brown University"}],
			"sameAs":["https://www.wikidata.org/wiki/Q42410431","https://example.org/josiah"],"identifier":["A-1"]}`},
		{"organization", commonmeta.Entity{Organization: &commonmeta.Organization{
			ID: "https://ror.org/02nr0ka47", Name: "OurResearch", Acronym: "OR", AdditionalNames: []string{"Impactstory"},
			Types: []string{"nonprofit"}, Established: 2011, Country: "CA",
			URLs:         []commonmeta.NamedURL{{Name: "website", URL: "https://ourresearch.org"}},
			Identifiers:  []commonmeta.Identifier{{Identifier: "0000 0004 6218 8047", IdentifierType: "ISNI"}, {Identifier: "grid.1.2", IdentifierType: "GRID"}},
			GeoLocations: []commonmeta.GeoLocation{{Place: "Vancouver", PointLatitude: &lat, PointLongitude: &lng}},
			Relations:    []commonmeta.Relation{{ID: "https://ror.org/03yrm5c26", Type: "IsPartOf", Name: "Parent"}, {ID: "https://ror.org/05gq02987", Type: "HasPart", Name: "Child"}},
		}}, `{"@context":"https://schema.org","@id":"https://ror.org/02nr0ka47","@type":"NGO","name":"OurResearch",
			"alternateName":["OR","Impactstory"],"url":"https://ourresearch.org","foundingDate":"2011",
			"address":{"@type":"PostalAddress","addressCountry":"CA"},
			"location":{"@type":"Place","name":"Vancouver","geo":{"@type":"GeoCoordinates","latitude":49.2,"longitude":-123.1}},
			"parentOrganization":[{"@id":"https://ror.org/03yrm5c26","@type":"Organization","name":"Parent"}],
			"subOrganization":[{"@id":"https://ror.org/05gq02987","@type":"Organization","name":"Child"}],
			"sameAs":["https://isni.org/isni/0000000462188047"],"identifier":["grid.1.2"]}`},
		{"container", commonmeta.Entity{Container: &commonmeta.Container{
			Type: "Blog", Title: "Front Matter", URL: "https://blog.front-matter.io",
			Publisher:   &commonmeta.ContainerPublisher{Name: "Front Matter"},
			Identifiers: commonmeta.ContainerIdentifiers("2749-9952", "ISSN"),
		}}, `{"@context":"https://schema.org","@id":"https://blog.front-matter.io","@type":"Blog","name":"Front Matter",
			"issn":["2749-9952"],"url":"https://blog.front-matter.io","publisher":{"@type":"Organization","name":"Front Matter"},
			"identifier":["2749-9952"]}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := schemaorg.WriteEntity(tt.in)
			if err != nil {
				t.Fatal(err)
			}
			var gotMap, wantMap map[string]any
			if err := json.Unmarshal(got, &gotMap); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal([]byte(tt.want), &wantMap); err != nil {
				t.Fatal(err)
			}
			if diff := cmp.Diff(wantMap, gotMap); diff != "" {
				t.Errorf("mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestLoadAll(t *testing.T) {
	t.Parallel()
	filename := filepath.Join(t.TempDir(), "list.json")
	list := `[{"@id":"https://doi.org/10.5555/1","@type":"Dataset","provider":{"name":"Crossref"},"name":"One","inLanguage":{"@type":"Language","alternateName":"en","name":"English"},"distribution":{"@type":"MediaObject","contentUrl":"https://example.org/one.csv"}},{"@id":"https://doi.org/10.5555/2","@type":"ScholarlyArticle","provider":{"name":"Crossref"},"name":"Two"}]`
	if err := os.WriteFile(filename, []byte(list), 0o600); err != nil {
		t.Fatal(err)
	}
	data, err := schemaorg.LoadAll(filename)
	if err != nil {
		t.Fatal(err)
	}
	if len(data) != 2 || data[0].Title != "One" || data[0].Language != "en" || data[1].ID != "https://doi.org/10.5555/2" {
		t.Errorf("unexpected works: %+v", data)
	}
}
