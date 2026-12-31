package ror_test

import (
	"encoding/json/v2"
	"os"
	"path/filepath"
	"testing"

	schema "codeberg.org/front-matter/commonmeta-schema"
	"github.com/front-matter/commonmeta/commonmeta"
	"github.com/front-matter/commonmeta/ror"
	"github.com/google/go-cmp/cmp"
)

// TestRead compares with the organizations that all commonmeta libraries return.
func TestRead(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"ror_cambridge_university.json", "ror_nsf.json"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			b, err := schema.Fixture("ror/" + name)
			if err != nil {
				t.Fatal(err)
			}
			filename := filepath.Join(t.TempDir(), name)
			if err := os.WriteFile(filename, b, 0o600); err != nil {
				t.Fatal(err)
			}
			data, err := ror.Load(filename)
			if err != nil {
				t.Fatal(err)
			}
			org := ror.Read(data)
			got, err := commonmeta.WriteEntity(commonmeta.Entity{Organization: &org})
			if err != nil {
				t.Fatal(err)
			}
			want, err := schema.Fixture("ror_commonmeta/" + name)
			if err != nil {
				t.Fatal(err)
			}
			var gotMap, wantMap map[string]any
			if err := json.Unmarshal(got, &gotMap); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(want, &wantMap); err != nil {
				t.Fatal(err)
			}
			if diff := cmp.Diff(wantMap, gotMap); diff != "" {
				t.Errorf("mismatch (-want +got):\n%s", diff)
			}
		})
	}
}
