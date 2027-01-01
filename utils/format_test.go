package utils_test

import (
	"testing"

	"github.com/front-matter/commonmeta/utils"
)

func TestFindFromFormatByContent(t *testing.T) {
	t.Parallel()
	tests := map[string]string{
		`{"schema_version":"https://commonmeta.org/commonmeta_v1.0.json"}`: "commonmeta",
		`{"@context":"http://schema.org"}`:                                 "schemaorg",
		`{"@context":["https://schema.org",{}]}`:                           "schemaorg",
		`{"data":{"type":"dois"}}`:                                         "datacite",
		`{"schemaVersion":"http://datacite.org/schema/kernel-4"}`:          "datacite",
		`{"message-type":"work","message":{}}`:                             "crossref",
		`{"pids":{"doi":{}}}`:                                              "inveniordm",
		`{"issued":{"date-parts":[[2024]]}}`:                               "csl",
		`<resource xmlns="http://datacite.org/schema/kernel-4">`:           "datacite_xml",
		`<record:record xmlns:record="http://www.orcid.org/ns/record">`:    "orcid_xml",
		`{"orcid-identifier":{"path":"0000-0002-0068-716X"}}`:              "orcid",
		`{"id":"https://openalex.org/S1","issn":[]}`:                       "openalex_source",
		`{"data":{"id":"cern.zenodo","type":"clients"}}`:                   "datacite_client",
		"TY  - JOUR":      "ris",
		"@article{a}":     "bibtex",
		`{"source":1}`:    "",
		`[]`:              "",
		`{"unknown":"x"}`: "",
		"":                "",
	}
	for input, want := range tests {
		if got := utils.FindFromFormatByContent([]byte(input)); got != want {
			t.Errorf("%s: want %q, got %q", input, want, got)
		}
	}
}

func TestFindFromFormatSchemaorg(t *testing.T) {
	t.Parallel()
	for context, want := range map[string]string{
		"http://schema.org":   "schemaorg",
		"https://schema.org":  "schemaorg",
		"https://schema.org/": "schemaorg",
		"https://example.org": "",
	} {
		if got := utils.FindFromFormatByString(`{"@context":"` + context + `"}`); got != want {
			t.Errorf("string with %s: want %q, got %q", context, want, got)
		}
		if got := utils.FindFromFormatByMap(map[string]any{"@context": context}); got != want {
			t.Errorf("map with %s: want %q, got %q", context, want, got)
		}
	}
}
