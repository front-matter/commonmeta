package commonmeta_test

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"testing"

	schema "codeberg.org/front-matter/commonmeta-schema"
	"github.com/front-matter/commonmeta/commonmeta"
	"github.com/google/go-cmp/cmp"
)

// TestEntityFixtures checks that nothing is lost when works, persons,
// organizations and containers are loaded and written again.
func TestEntityFixtures(t *testing.T) {
	t.Parallel()
	fixtures, err := schema.Fixtures()
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, dir := range []string{"commonmeta", "commonmeta_list", "ror_commonmeta"} {
		list, err := fs.Glob(fixtures, dir+"/*.json")
		if err != nil || len(list) == 0 {
			t.Fatalf("no fixtures in %s: %v", dir, err)
		}
		names = append(names, list...)
	}
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			filename := writeFixture(t, name)
			entities, err := commonmeta.LoadEntities(filename)
			if err != nil {
				t.Fatal(err)
			}
			got, err := commonmeta.WriteEntities(entities, ".json")
			if err != nil {
				t.Fatal(err)
			}
			b, err := os.ReadFile(filename)
			if err != nil {
				t.Fatal(err)
			}
			want := generic(t, b)
			for i, e := range entities {
				if e.Work != nil {
					// optional in the fixtures, but always written
					want[i].(map[string]any)["schema_version"] = commonmeta.SchemaVersion
				}
			}
			if diff := cmp.Diff(want, generic(t, got)); diff != "" {
				t.Errorf("mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestLoadEntitiesKind(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"work", `{"id":"https://doi.org/10.5555/1","type":"Dataset"}`, "work"},
		{"person with ORCID", `{"id":"https://orcid.org/0000-0002-1825-0097","name":"Josiah Carberry"}`, "person"},
		{"person without id", `{"family_name":"Carberry"}`, "person"},
		{"organization with ROR", `{"id":"https://ror.org/02nr0ka47"}`, "organization"},
		{"organization without id", `{"name":"OurResearch","types":["nonprofit"]}`, "organization"},
		{"container", `{"type":"Journal","title":"Examples"}`, "container"},
		{"unknown", `{"name":"Unknown"}`, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			filename := filepath.Join(t.TempDir(), "entity.json")
			if err := os.WriteFile(filename, []byte(tt.in), 0o600); err != nil {
				t.Fatal(err)
			}
			entities, err := commonmeta.LoadEntities(filename)
			if tt.want == "" {
				if !errors.Is(err, commonmeta.ErrUnknownEntity) {
					t.Errorf("want %v, got %v", commonmeta.ErrUnknownEntity, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			got := map[string]bool{
				"work":         entities[0].Work != nil,
				"person":       entities[0].Person != nil,
				"organization": entities[0].Organization != nil,
				"container":    entities[0].Container != nil,
			}
			want := map[string]bool{"work": false, "person": false, "organization": false, "container": false}
			want[tt.want] = true
			if diff := cmp.Diff(want, got); diff != "" {
				t.Errorf("mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestWriteEntitiesFormats(t *testing.T) {
	t.Parallel()
	entities := []commonmeta.Entity{
		{Person: &commonmeta.Person{Name: "Ada Lovelace", DateUpdated: "unknown"}},
		{Container: &commonmeta.Container{Type: "Journal", Title: "Examples"}},
	}
	for extension, want := range map[string]string{
		".jsonl": "{\"name\":\"Ada Lovelace\"}\n{\"type\":\"Journal\",\"title\":\"Examples\"}\n",
		".yaml":  "- name: Ada Lovelace\n- title: Examples\n  type: Journal\n",
	} {
		t.Run(path.Base(extension), func(t *testing.T) {
			t.Parallel()
			got, err := commonmeta.WriteEntities(entities, extension)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got, []byte(want)) {
				t.Errorf("want %q, got %q", want, got)
			}
		})
	}
	if _, err := commonmeta.WriteEntity(commonmeta.Entity{}); !errors.Is(err, commonmeta.ErrUnknownEntity) {
		t.Errorf("want %v, got %v", commonmeta.ErrUnknownEntity, err)
	}
}
