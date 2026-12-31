package crossref_test

import (
	"encoding/json/v2"
	"testing"

	"github.com/front-matter/commonmeta/crossref"
)

func TestLoadBlogPost(t *testing.T) {
	t.Parallel()
	got, err := crossref.Load("testdata/crossref_10.59350_5ck9b-kjv69.json", false)
	if err != nil {
		t.Fatal(err)
	}
	if got.Type != "BlogPost" || got.Container.Type != "Blog" || got.Container.Title != "Terence Eden's Blog" {
		t.Errorf("got type %q in %q %q", got.Type, got.Container.Type, got.Container.Title)
	}
	for _, s := range got.Subjects {
		if s.Subject == "Terence Eden's Blog" {
			t.Error("the name of the blog is not a subject")
		}
	}
}

func TestVersionUnmarshalJSON(t *testing.T) {
	t.Parallel()
	for _, in := range []string{`"v1"`, `{"version":"v1"}`} {
		var v crossref.Version
		if err := json.Unmarshal([]byte(in), &v); err != nil || v != "v1" {
			t.Errorf("Unmarshal(%s) = %q, %v", in, v, err)
		}
	}
}
