package schemaorg_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/front-matter/commonmeta/commonmeta"
	"github.com/front-matter/commonmeta/schemaorg"
	"github.com/google/go-cmp/cmp"
)

func TestLoadHTML(t *testing.T) {
	t.Parallel()
	got, err := schemaorg.Load("testdata/10.53731_5h5mn-gv214.html", false)
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != "https://doi.org/10.53731/5h5mn-gv214" || got.Type != "BlogPost" || got.Provider != "Crossref" {
		t.Errorf("got ID %q, Type %q, Provider %q", got.ID, got.Type, got.Provider)
	}
	container := commonmeta.Container{
		Identifiers: commonmeta.ContainerIdentifiers("2749-9952", "ISSN"),
		Type:        "Blog",
		Title:       "Front Matter",
		Platform:    "Ghost",
	}
	if diff := cmp.Diff(container, got.Container); diff != "" {
		t.Errorf("Container mismatch (-want +got):\n%s", diff)
	}
	if got.License.ID != "CC-BY-4.0" {
		t.Errorf("License.ID = %q, want CC-BY-4.0", got.License.ID)
	}
	references := []commonmeta.Reference{{
		Key:       "ref1",
		ID:        "https://doi.org/10.53731/eeget-tb780",
		Type:      "Other",
		Reference: "Fenner, M. (2026, December 2). Documents for the December 16 Rogue Scholar General Assembly. Front Matter. https://doi.org/10.53731/eeget-tb780",
	}}
	if diff := cmp.Diff(references, got.References); diff != "" {
		t.Errorf("References mismatch (-want +got):\n%s", diff)
	}
	image := "https://storage.ghost.io/c/c5/33/c533c955-b5f3-4ff1-ae2d-6b52a212e602/content/images/2026/12/IMG_8594.jpg"
	if got.Image != image {
		t.Errorf("Image = %q, want %q", got.Image, image)
	}
}

func TestLoadSingleValues(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, json, image string
		references        int
	}{
		{"image object, one citation", `{"image":{"@type":"ImageObject","url":"https://example.org/a.png"},"citation":{"@id":"https://doi.org/10.5555/1"}}`, "https://example.org/a.png", 1},
		{"image list", `{"image":["https://example.org/b.png","https://example.org/c.png"]}`, "https://example.org/b.png", 0},
		{"empty citation", `{"citation":[{"@type":"CreativeWork"}]}`, "", 0},
		{"none", `{}`, "", 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := filepath.Join(t.TempDir(), "work.json")
			if err := os.WriteFile(f, []byte(tc.json), 0o600); err != nil {
				t.Fatal(err)
			}
			got, err := schemaorg.Load(f, false)
			if err != nil {
				t.Fatal(err)
			}
			if got.Image != tc.image || len(got.References) != tc.references {
				t.Errorf("got image %q and %d references, want %q and %d", got.Image, len(got.References), tc.image, tc.references)
			}
		})
	}
}

func TestLoadHTMLWithoutJSONLD(t *testing.T) {
	t.Parallel()
	f := filepath.Join(t.TempDir(), "page.html")
	if err := os.WriteFile(f, []byte("<p>text</p>"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := schemaorg.Load(f, false); err == nil {
		t.Error("want an error for HTML without JSON-LD")
	}
}
