package openalex_test

import (
	"encoding/json/v2"
	"testing"

	"github.com/front-matter/commonmeta/commonmeta"
	"github.com/front-matter/commonmeta/openalex"
	"github.com/google/go-cmp/cmp"
)

func TestWrite(t *testing.T) {
	t.Parallel()
	brown := commonmeta.NewAffiliation("https://ror.org/05gq02987", "Brown University", "")
	data := commonmeta.Data{
		ID:            "https://doi.org/10.5555/12345678",
		Type:          "JournalArticle",
		Title:         "A Study",
		URL:           "https://example.org/a",
		DatePublished: "2024-05-01",
		Description:   "the cat the",
		License:       commonmeta.License{ID: "CC-BY-4.0"},
		Publisher:     commonmeta.Organization{Name: "Example Press"},
		Container: commonmeta.Container{Type: "Journal", Title: "Examples", Volume: "12",
			Identifiers: commonmeta.ContainerIdentifiers("1234-5678", "ISSN")},
		Identifiers: []commonmeta.Identifier{
			{Identifier: "https://openalex.org/W2741809807", IdentifierType: "OpenAlex"},
			{Identifier: "29456894", IdentifierType: "PMID"},
		},
		Contributors: []commonmeta.Contributor{
			commonmeta.NewPerson("https://orcid.org/0000-0002-1825-0097", "Josiah", "Carberry", "", []commonmeta.Affiliation{brown}, "Author"),
			commonmeta.NewOrganization("", "Example Group", "Author"),
		},
		Files: []commonmeta.File{{URL: "https://example.org/a.pdf", MimeType: "application/pdf"}},
		Subjects: []commonmeta.Subject{
			{ID: "https://openalex.org/subfields/1804", Subject: "Statistics"},
			{ID: "https://openalex.org/T10102", Subject: "Bibliometrics"},
			{Subject: "no topic"},
		},
		FundingReferences: []commonmeta.FundingReference{
			{FunderID: "https://ror.org/021nxhr62", FunderName: "NSF", GrantNumber: "1"},
			{FunderID: "https://ror.org/021nxhr62", FunderName: "NSF", GrantNumber: "2", GrantTitle: "Second"},
		},
		References: []commonmeta.Reference{{ID: "https://openalex.org/W1234567890"}, {ID: "https://doi.org/10.5555/2"}},
	}
	want := `{
		"id": "https://openalex.org/W2741809807",
		"doi": "https://doi.org/10.5555/12345678",
		"title": "A Study", "display_name": "A Study",
		"publication_year": 2024, "publication_date": "2024-05-01",
		"ids": {"openalex": "https://openalex.org/W2741809807", "doi": "https://doi.org/10.5555/12345678",
			"pmid": "https://pubmed.ncbi.nlm.nih.gov/29456894"},
		"language": null, "type": "article",
		"primary_location": {"landing_page_url": "https://example.org/a", "pdf_url": "https://example.org/a.pdf",
			"source": {"display_name": "Examples", "issn_l": "1234-5678", "issn": ["1234-5678"], "type": "journal",
				"host_organization_name": "Example Press"}, "license": "cc-by"},
		"best_oa_location": {"landing_page_url": "https://example.org/a", "pdf_url": "https://example.org/a.pdf", "license": "cc-by"},
		"authorships": [
			{"author_position": "first",
				"author": {"display_name": "Josiah Carberry", "orcid": "https://orcid.org/0000-0002-1825-0097"},
				"institutions": [{"display_name": "Brown University", "ror": "https://ror.org/05gq02987"}],
				"raw_author_name": "Josiah Carberry", "raw_affiliation_strings": ["Brown University"]},
			{"author_position": "last", "author": {"display_name": "Example Group", "orcid": null},
				"institutions": [], "raw_author_name": "Example Group", "raw_affiliation_strings": []}
		],
		"biblio": {"volume": "12", "issue": null, "first_page": null, "last_page": null},
		"primary_topic": {"id": "https://openalex.org/T10102", "display_name": "Bibliometrics",
			"subfield": {"id": "https://openalex.org/subfields/1804", "display_name": "Statistics"}},
		"topics": [{"id": "https://openalex.org/T10102", "display_name": "Bibliometrics"}],
		"awards": [{"funder_award_id": "1", "display_name": null, "funder_display_name": "NSF"},
			{"funder_award_id": "2", "display_name": "Second", "funder_display_name": "NSF"}],
		"funders": [{"display_name": "NSF", "ror": "https://ror.org/021nxhr62"}],
		"referenced_works": ["https://openalex.org/W1234567890"],
		"abstract_inverted_index": {"the": [0, 2], "cat": [1]}
	}`
	got, err := openalex.Write(data)
	if err != nil {
		t.Fatal(err)
	}
	if diff := cmp.Diff(parse(t, []byte(want)), parse(t, got)); diff != "" {
		t.Errorf("Write mismatch (-want +got):\n%s", diff)
	}
}

func TestWriteAll(t *testing.T) {
	t.Parallel()
	got, err := openalex.WriteAll([]commonmeta.Data{{Type: "Workflow"}, {Type: "Preprint"}})
	if err != nil {
		t.Fatal(err)
	}
	list, ok := parse(t, got).([]any)
	if !ok || len(list) != 2 {
		t.Fatalf("want 2 works, got %s", got)
	}
	work := list[0].(map[string]any)
	if work["type"] != "other" || work["id"] != nil || work["abstract_inverted_index"] != nil || work["best_oa_location"] != nil {
		t.Errorf("want type other and null for missing values, got %v", work)
	}
}

func parse(t *testing.T, b []byte) any {
	t.Helper()
	var v any
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatal(err)
	}
	return v
}
