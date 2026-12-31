package inveniordm_test

import (
	"errors"
	"testing"

	"github.com/front-matter/commonmeta/commonmeta"
	"github.com/front-matter/commonmeta/inveniordm"
	"github.com/google/go-cmp/cmp"
)

func TestWriteNames(t *testing.T) {
	t.Parallel()
	person := commonmeta.Person{
		ID: "https://orcid.org/0000-0002-1825-0097", Name: "Josiah Carberry", GivenName: "Josiah", FamilyName: "Carberry",
		Affiliations: []commonmeta.Affiliation{
			{Identifier: "https://ror.org/05gq02987", IdentifierType: "ROR", Name: "Brown University", StartDate: "1929"},
			{Name: "Former University", EndDate: "1928"},
		},
	}
	want := `[{"id":"0000-0002-1825-0097","name":"Josiah Carberry","given_name":"Josiah","family_name":"Carberry",` +
		`"identifiers":[{"identifier":"https://orcid.org/0000-0002-1825-0097"}],` +
		`"affiliations":[{"id":"05gq02987","name":"Brown University","start_date":"1929"},{"name":"Former University","end_date":"1928"}]}]`
	got, err := inveniordm.WriteNames([]commonmeta.Person{person})
	if err != nil {
		t.Fatal(err)
	}
	if diff := cmp.Diff(want, string(got)); diff != "" {
		t.Errorf("mismatch (-want +got):\n%s", diff)
	}
	if _, err := inveniordm.WriteName(commonmeta.Person{Name: "Ada Lovelace"}); !errors.Is(err, inveniordm.ErrNoORCID) {
		t.Errorf("want %v, got %v", inveniordm.ErrNoORCID, err)
	}
}
