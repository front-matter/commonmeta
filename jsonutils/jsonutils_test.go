package jsonutils_test

import (
	"encoding/json/v2"
	"testing"

	"github.com/front-matter/commonmeta/jsonutils"
)

type work struct {
	Title string `json:"title"`
	Year  int    `json:"year"`
	DOI   string `json:"doi"`
}

func TestExternal(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, in, want string }{
		{name: "duplicate name", in: `{"title":"a","title":"b"}`, want: "b"},
		{name: "invalid UTF-8", in: "{\"title\":\"a\xff\"}", want: "a\ufffd"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var got work
			if err := json.Unmarshal([]byte(tc.in), &got, jsonutils.External); err != nil || got.Title != tc.want {
				t.Errorf("want %q, got %q, error %v", tc.want, got.Title, err)
			}
		})
	}
}

func TestPartial(t *testing.T) {
	t.Parallel()
	var got work
	err := json.Unmarshal([]byte(`{"title":"a","year":"unknown","doi":"10.5555/1"}`), &got, jsonutils.Partial)
	if err == nil {
		t.Error("want error for year")
	}
	if want := (work{Title: "a", DOI: "10.5555/1"}); got != want {
		t.Errorf("want %v, got %v", want, got)
	}
}

func TestIndent(t *testing.T) {
	t.Parallel()
	in := []byte(`{"a":[1]}`)
	got, err := jsonutils.Indent(in)
	if want := "{\n  \"a\": [\n    1\n  ]\n}"; err != nil || string(got) != want {
		t.Errorf("want %s, got %s, error %v", want, got, err)
	}
	if string(in) != `{"a":[1]}` {
		t.Error("Indent changed its input")
	}
	if got, err := jsonutils.Indent(nil); err != nil || len(got) != 0 {
		t.Errorf("want empty output, got %q, error %v", got, err)
	}
	if _, err := jsonutils.Indent([]byte("not JSON")); err == nil {
		t.Error("want error for invalid JSON")
	}
}
