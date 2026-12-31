package sqlite

import (
	"testing"

	schema "codeberg.org/front-matter/commonmeta-schema"
)

func TestORCID(t *testing.T) {
	t.Parallel()
	raw, err := schema.Fixture("orcid_xml/0000-0003-1419-2405.xml")
	if err != nil {
		t.Fatal(err)
	}
	const id = "0000-0003-1419-2405"
	r, err := openStore(t, create(t, Record{PID: id, Source: ORCID, Raw: raw})).Get(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	if r.RawType == nil || *r.RawType != "application/xml"+zstdSuffix {
		t.Errorf("unexpected type %v", r.RawType)
	}
	e, err := r.Entity(false)
	if err != nil || e.Person == nil || e.Person.FamilyName != "Fenner" {
		t.Errorf("unexpected person %+v, %v", e.Person, err)
	}
}
