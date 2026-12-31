package datacite_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/front-matter/commonmeta/datacite"
	"github.com/front-matter/commonmeta/ror"
)

// TestFunder checks that funders are mapped to ROR.
func TestFunder(t *testing.T) {
	ror.SetFinder(func(string) (ror.ROR, error) {
		return ror.ROR{ID: "https://ror.org/021nxhr62", Names: ror.Names{{Value: "NSF", Types: ror.Strings{"ror_display"}}}}, nil
	})
	t.Cleanup(func() { ror.SetFinder(nil) })
	data, err := datacite.ReadRaw([]byte(`{"id":"10.5555/1","attributes":{"doi":"10.5555/1","fundingReferences":[
		{"funderName":"National Science Foundation","funderIdentifier":"https://doi.org/10.13039/100000001","funderIdentifierType":"Crossref Funder ID"}]}}`), false)
	if err != nil || len(data.FundingReferences) != 1 {
		t.Fatalf("want a funder, got %v: %v", data.FundingReferences, err)
	}
	if f := data.FundingReferences[0]; f.FunderID != "https://ror.org/021nxhr62" || f.FunderName != "NSF" {
		t.Errorf("unexpected funder %+v", f)
	}
}

// TestLoadAttributes loads a work from a list in the format of the DataCite API.
func TestLoadAttributes(t *testing.T) {
	t.Parallel()
	filename := filepath.Join(t.TempDir(), "work.json")
	for content, want := range map[string]string{
		`{"id":"10.5555/1","attributes":{"doi":"10.5555/1"}}`:          "https://doi.org/10.5555/1",
		`{"data":{"id":"10.5555/1","attributes":{"doi":"10.5555/1"}}}`: "https://doi.org/10.5555/1",
		`{"doi":"10.5555/1"}`: "https://doi.org/10.5555/1",
		`{}`:                  "",
	} {
		if err := os.WriteFile(filename, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		data, err := datacite.Load(filename, false)
		if data.ID != want || (want == "") != (err != nil) {
			t.Errorf("%s: got %q: %v", content, data.ID, err)
		}
	}
}
