package bibtex_test

import (
	"encoding/json/v2"
	"errors"
	"io/fs"
	"path"
	"strings"
	"testing"

	schema "codeberg.org/front-matter/commonmeta-schema"
	"github.com/front-matter/commonmeta/bibtex"
	"github.com/front-matter/commonmeta/commonmeta"
	"github.com/google/go-cmp/cmp"
)

func person(given, family string, roles ...string) commonmeta.Contributor {
	return commonmeta.NewPerson("", given, family, "", nil, roles...)
}

func write(t *testing.T, data commonmeta.Data) string {
	t.Helper()
	got, err := bibtex.Write(data)
	if err != nil {
		t.Fatal(err)
	}
	return string(got)
}

// value returns the line of a field, without name and trailing comma.
func value(entry, name string) string {
	for line := range strings.Lines(entry) {
		if v, ok := strings.CutPrefix(line, "    "+name+" = "); ok {
			return strings.TrimSuffix(strings.TrimSpace(v), ",")
		}
	}
	return ""
}

// TestWriteFixture compares with the entry that all commonmeta libraries write.
func TestWriteFixture(t *testing.T) {
	t.Parallel()
	b, err := schema.Fixture("commonmeta/journal_article.json")
	if err != nil {
		t.Fatal(err)
	}
	want, err := schema.Fixture("bibtex_out/journal_article.bib")
	if err != nil {
		t.Fatal(err)
	}
	var data commonmeta.Data
	if err := json.Unmarshal(b, &data); err != nil {
		t.Fatal(err)
	}
	if diff := cmp.Diff(string(want), write(t, data)); diff != "" {
		t.Errorf("Write mismatch (-want +got):\n%s", diff)
	}
}

func TestWriteTypes(t *testing.T) {
	t.Parallel()
	author := []commonmeta.Contributor{person("Ada", "Lovelace", "Author")}
	publisher := commonmeta.Organization{Name: "Acme"}
	tests := []struct {
		name string
		data commonmeta.Data
		want string
	}{
		{"conference paper", commonmeta.Data{
			ID: "https://doi.org/10.5555/a", Type: "ProceedingsArticle", Title: "T", Contributors: author, Publisher: publisher, DatePublished: "2021-06",
			Container: commonmeta.Container{Type: "Proceedings", Title: "Proc", FirstPage: "1", LastPage: "8", Location: "Xi'an", Series: "PODS '21",
				Identifiers: commonmeta.ContainerIdentifiers("9781450383431", "ISBN")},
		}, `@inproceedings{10.5555/a,
    author = {Lovelace, Ada},
    booktitle = {Proc},
    doi = {10.5555/a},
    isbn = {9781450383431},
    location = {Xi'an},
    month = jun,
    pages = {1--8},
    publisher = {Acme},
    series = {PODS '21},
    title = {T},
    urldate = {2021-06},
    year = {2021}
}
`},
		{"book in a series", commonmeta.Data{
			ID: "https://doi.org/10.5555/b", Type: "Book", Title: "T", Edition: "2", Publisher: publisher, DatePublished: "2015",
			Contributors: []commonmeta.Contributor{person("Ada", "Lovelace", "Editor")},
			Container:    commonmeta.Container{Type: "BookSeries", Title: "Lecture Notes", Volume: "7"},
		}, `@book{10.5555/b,
    doi = {10.5555/b},
    edition = {2},
    editor = {Lovelace, Ada},
    publisher = {Acme},
    series = {Lecture Notes},
    title = {T},
    urldate = {2015},
    volume = {7},
    year = {2015}
}
`},
		{"thesis", commonmeta.Data{ID: "https://doi.org/10.5555/c", Type: "Dissertation", Title: "T", Publisher: publisher}, `@phdthesis{10.5555/c,
    doi = {10.5555/c},
    institution = {Acme},
    title = {T}
}
`},
		{"report", commonmeta.Data{ID: "https://doi.org/10.5555/d", Type: "Report", Title: "T", Number: "TR-2024-017", Publisher: publisher}, `@techreport{10.5555/d,
    doi = {10.5555/d},
    number = {TR-2024-017},
    publisher = {Acme},
    title = {T}
}
`},
		{"other type without DOI", commonmeta.Data{ID: "https://example.org/a b,c", Type: "Dataset", Title: "T", URL: "https://example.org/a_b%20{c}?d=1&e=2#f"}, `@misc{https://example.org/a_b_c,
    title = {T},
    url = {https://example.org/a_b%20%7Bc%7D?d=1&e=2#f}
}
`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if diff := cmp.Diff(tt.want, write(t, tt.data)); diff != "" {
				t.Errorf("Write mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestWriteText(t *testing.T) {
	t.Parallel()
	tests := []struct{ name, title, want string }{
		{"special characters", `R&D: 50% of $5 #1 a_b`, `R\&D: 50\% of \$5 \#1 a\_b`},
		{"commands", `~ ^ \x`, `\textasciitilde{} \textasciicircum{} \textbackslash{}x`},
		{"unbalanced brace", `a { b`, `a \textbraceleft{} b`},
		{"Unicode", `Müller’s “日本”`, `Müller’s “日本”`},
		{"entities", `R&amp;D &lt;i&gt;`, `R\&D \textless{}i\textgreater{}`},
		{"markup", `<i>E. coli</i> H<sub>2</sub>O <strong>x<sup>2</sup></strong>`, `\emph{E. coli} H\textsubscript{2}O \textbf{x\textsuperscript{2}}`},
		{"other tags", `<p class="x">One<br/>two</p><p>three <a href='y'>link</a></p>`, `One two three link`},
		{"JATS and MathML", `<jats:italic>A</jats:italic> <mml:math><mml:mi>x</mml:mi></mml:math>`, `\emph{A} x`},
		{"not a tag", `a<b and c>d, p < 0.05`, `a\textless{}b and c\textgreater{}d, p \textless{} 0.05`},
		{"tag not closed", `<i>A <b>B`, `\emph{A \textbf{B}}`},
		{"tags closed in the wrong order", `<i>A <b>B</i> C</b>`, `\emph{A \textbf{B}} C`},
		{"tag not opened", `A</i>`, `A`},
		{"white space", " A\n\n  B\t", `A B`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := value(write(t, commonmeta.Data{ID: "https://doi.org/10.5555/a", Title: tt.title}), "title")
			if want := "{" + tt.want + "}"; got != want {
				t.Errorf("title = %s, want %s", got, want)
			}
		})
	}
}

func TestWriteSubtitle(t *testing.T) {
	t.Parallel()
	data := commonmeta.Data{ID: "https://doi.org/10.5555/a", Title: "Main", AdditionalTitles: []commonmeta.Title{
		{Title: "Haupttitel", Type: "TranslatedTitle"},
		{Title: "Sub", Type: "Subtitle"},
	}}
	if got, want := value(write(t, data), "title"), "{Main: Sub}"; got != want {
		t.Errorf("title = %s, want %s", got, want)
	}
}

func TestWriteNames(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		c    commonmeta.Contributor
		want string
	}{
		{"person", person("Ludwig", "van Beethoven", "Author"), "van Beethoven, Ludwig"},
		{"organization", commonmeta.NewOrganization("", "Food and R&D Office", "Author"), `{Food and R\&D Office}`},
		{"family name only", person("", "Plato", "Author"), "Plato"},
		{"family name with space only", person("", "Team Atlas", "Author"), "{Team Atlas}"},
		{"display name", commonmeta.NewPerson("", "", "", "Ada Lovelace", nil, "Author"), "Ada Lovelace"},
		{"comma in family name", person("Martin", "King, Jr.", "Author"), "{King, Jr.}, Martin"},
		{"and in given name", person("Ada and Bob", "Li", "Author"), "Li, {Ada and Bob}"},
		{"and in a word", person("Andy", "Brandt", "Author"), "Brandt, Andy"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			data := commonmeta.Data{ID: "https://doi.org/10.5555/a", Contributors: []commonmeta.Contributor{
				tt.c, person("X", "Y", "Reviewer"), person("Z", "Last", "Author")}}
			got := value(write(t, data), "author")
			if want := "{" + tt.want + " and Last, Z}"; got != want {
				t.Errorf("author = %s, want %s", got, want)
			}
		})
	}
}

func TestWriteDates(t *testing.T) {
	t.Parallel()
	tests := []struct{ date, urldate, year, month string }{
		{"2024-02-09T10:00:00Z", "{2024-02-09}", "{2024}", "feb"},
		{"2024-12", "{2024-12}", "{2024}", "dec"},
		{"0987", "{0987}", "{0987}", ""},
		{"in press", "", "", ""},
		{"", "", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.date, func(t *testing.T) {
			t.Parallel()
			entry := write(t, commonmeta.Data{ID: "https://doi.org/10.5555/a", DatePublished: tt.date})
			got := []string{value(entry, "urldate"), value(entry, "year"), value(entry, "month")}
			if diff := cmp.Diff([]string{tt.urldate, tt.year, tt.month}, got); diff != "" {
				t.Errorf("dates mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestWriteAll(t *testing.T) {
	t.Parallel()
	got, err := bibtex.WriteAll([]commonmeta.Data{
		{ID: "https://doi.org/10.5555/a", Title: "A"},
		{ID: "https://doi.org/10.5555/A", Title: "B"},
		{Title: "C"},
	})
	if err != nil {
		t.Fatal(err)
	}
	var keys []string
	for entry := range strings.SplitSeq(string(got), "\n\n") {
		first, _, _ := strings.Cut(entry, "\n")
		keys = append(keys, first)
	}
	if diff := cmp.Diff([]string{"@misc{10.5555/a,", "@misc{10.5555/A-2,", "@misc{untitled,"}, keys); diff != "" {
		t.Errorf("keys mismatch (-want +got):\n%s", diff)
	}
	if _, err := bibtex.WriteAll([]commonmeta.Data{{}}); !errors.Is(err, bibtex.ErrNoMetadata) {
		t.Errorf("WriteAll error = %v, want ErrNoMetadata", err)
	}
}

// TestWriteBalanced checks that no work in the shared fixtures breaks the entry.
func TestWriteBalanced(t *testing.T) {
	t.Parallel()
	fixtures, err := schema.Fixtures()
	if err != nil {
		t.Fatal(err)
	}
	names, err := fs.Glob(fixtures, "commonmeta/*.json")
	if err != nil || len(names) == 0 {
		t.Fatalf("no fixtures: %v", err)
	}
	for _, name := range names {
		b, err := fs.ReadFile(fixtures, name)
		if err != nil {
			t.Fatal(err)
		}
		var data commonmeta.Data
		if err := json.Unmarshal(b, &data); err != nil || data.Type == "" || data.Title == "" {
			continue // persons, organizations and lists
		}
		t.Run(path.Base(name), func(t *testing.T) {
			t.Parallel()
			entry := write(t, data)
			depth := 0
			for i, r := range entry {
				switch r {
				case '{':
					depth++
				case '}':
					depth--
				}
				if depth == 0 && r == '}' && i != len(entry)-2 {
					t.Fatalf("entry ends early at %d:\n%s", i, entry)
				}
			}
			if depth != 0 {
				t.Errorf("braces are not balanced:\n%s", entry)
			}
		})
	}
}
