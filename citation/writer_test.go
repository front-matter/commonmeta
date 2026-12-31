package citation_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	schema "codeberg.org/front-matter/commonmeta-schema"
	"github.com/front-matter/citeproc"
	"github.com/front-matter/commonmeta/citation"
	"github.com/front-matter/commonmeta/commonmeta"
	"github.com/google/go-cmp/cmp"
)

// load returns the work in a shared fixture.
func load(t *testing.T, name string) commonmeta.Data {
	t.Helper()
	b, err := schema.Fixture("commonmeta/" + name + ".json")
	if err != nil {
		t.Fatal(err)
	}
	filename := filepath.Join(t.TempDir(), "work.json")
	if err := os.WriteFile(filename, b, 0o600); err != nil {
		t.Fatal(err)
	}
	data, err := commonmeta.Load(filename)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func link(url string) string {
	return `<a href="` + url + `">` + url + `</a>`
}

func TestWrite(t *testing.T) {
	t.Parallel()
	testCases := []struct {
		name    string
		fixture string
		opts    citation.Options
		want    string
	}{
		{name: "journal article", fixture: "journal_article",
			want: "Lovelace, A. (2024). A Study of Things. <i>Journal of Examples</i>, <i>12</i>(3), 100–110. " + link("https://doi.org/10.5555/12345678")},
		{name: "blog post", fixture: "blog_post_1",
			want: "Doe, J. (2025). <i>Hello World</i>. Example Blog. " + link("https://doi.org/10.59350/abcde-fghij")},
		{name: "date created", fixture: "datacite_dataset",
			want: "Ollomo, B., Durand, P., Prugnolle, F., Douzery, E. J. P., Arnathau, C., Nkoghe, D., Leroy, E., &#38; Renaud, F. (2011). <i>Data from: A new malaria agent in African hominids.</i> (Version 1) [Dataset]. Dryad. " + link("https://doi.org/10.5061/dryad.8515")},
		{name: "book in series", fixture: "csl_book",
			want: "Lovelace, A. (2023). <i>A Handbook of Things</i> (2nd ed.). Example Press. " + link("https://doi.org/10.5555/book-2e")},
		{name: "conference paper", fixture: "csl_conference_paper",
			want: "Lovelace, A., &#38; Babbage, C. (2024). Measuring Things at Scale. <i>Proceedings of the 2024 Example Conference on Things</i>, 117–128. " + link("https://doi.org/10.5555/conf-2024-17")},
		{name: "report number and organization", fixture: "csl_report",
			want: "Example Institute. (2024). <i>Annual Report on Things</i> (No. TR-2024-017). Example Institute. " + link("https://doi.org/10.5555/tr-2024-017")},
		{name: "software in repository", fixture: "inveniordm_software",
			want: "Fenner, M. (2023). <i>commonmeta-ruby</i> (Version v3.0.1) [Computer software]. Zenodo. " + link("https://doi.org/10.5281/zenodo.7752775")},
		{name: "style", fixture: "journal_article", opts: citation.Options{Style: "modern-language-association"},
			want: "Lovelace, Ada. “A Study of Things.” <i>Journal of Examples</i>, vol. 12, no. 3, Mar. 2024, pp. 100–10, " + link("https://doi.org/10.5555/12345678") + "."},
		{name: "locale", fixture: "csl_book", opts: citation.Options{Locale: "de-DE"},
			want: "Lovelace, A. (2023). <i>A Handbook of Things</i> (2. Aufl.). Example Press. " + link("https://doi.org/10.5555/book-2e")},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := citation.Write(load(t, tc.fixture), tc.opts)
			if err != nil {
				t.Fatal(err)
			}
			if diff := cmp.Diff(tc.want, string(got)); diff != "" {
				t.Errorf("mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestWriteEscaping(t *testing.T) {
	t.Parallel()
	got, err := citation.Write(commonmeta.Data{
		ID:           "https://doi.org/10.5555/1",
		Type:         "JournalArticle",
		Title:        "R&amp;D of <i>E. coli</i> <script>alert(1)</script>",
		Contributors: []commonmeta.Contributor{commonmeta.NewPerson("", "Ada", "Lovelace", "", nil, "Author")},
	}, citation.Options{})
	if err != nil {
		t.Fatal(err)
	}
	s := string(got)
	if !strings.Contains(s, "R&#38;D of <span style=\"font-style:normal;\">E. coli</span> &#60;script&#62;") || strings.Contains(s, "<script>") {
		t.Errorf("wrong escaping: %s", s)
	}
}

func TestWriteEditors(t *testing.T) {
	t.Parallel()
	got, err := citation.Write(commonmeta.Data{
		ID:            "https://doi.org/10.5555/1",
		Type:          "Book",
		Title:         "Things",
		DatePublished: "2024",
		Contributors:  []commonmeta.Contributor{commonmeta.NewPerson("", "Ada", "Lovelace", "", nil, "Editor")},
	}, citation.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if want := "Lovelace, A. (Ed.). (2024). <i>Things</i>. " + link("https://doi.org/10.5555/1"); string(got) != want {
		t.Errorf("want %s, got %s", want, got)
	}
}

func TestWriteAll(t *testing.T) {
	t.Parallel()
	article := load(t, "journal_article")
	// works with the same ID are all written
	got, err := citation.WriteAll([]commonmeta.Data{article, load(t, "blog_post_1"), article}, citation.Options{})
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(string(got), "\n")
	if len(lines) != 3 || !strings.HasPrefix(lines[0], "Doe") || !strings.HasPrefix(lines[2], "Lovelace") {
		t.Errorf("want 3 citations sorted by author, got:\n%s", got)
	}

	got, err = citation.WriteAll(nil, citation.Options{})
	if err != nil || len(got) != 0 {
		t.Errorf("want no citations, got %q, error %v", got, err)
	}
}

func TestStyleFile(t *testing.T) {
	t.Parallel()
	b, err := fs.ReadFile(citeproc.Styles(), "vancouver.csl")
	if err != nil {
		t.Fatal(err)
	}
	filename := filepath.Join(t.TempDir(), "custom.csl")
	if err := os.WriteFile(filename, b, 0o600); err != nil {
		t.Fatal(err)
	}
	data := load(t, "journal_article")
	want, err := citation.Write(data, citation.Options{Style: "vancouver"})
	if err != nil {
		t.Fatal(err)
	}
	got, err := citation.Write(data, citation.Options{Style: filename})
	if err != nil || string(got) != string(want) {
		t.Errorf("want %s, got %s, error %v", want, got, err)
	}

	if _, err := citation.Write(data, citation.Options{Style: "nope"}); !errors.Is(err, citation.ErrUnknownStyle) {
		t.Errorf("want %v, got %v", citation.ErrUnknownStyle, err)
	}
	if _, err := citation.Write(data, citation.Options{Style: filename + "x.csl"}); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("want %v, got %v", fs.ErrNotExist, err)
	}
}
