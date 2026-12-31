package bibtex

import (
	"errors"
	"strings"
	"testing"

	"github.com/front-matter/commonmeta/commonmeta"
)

func TestPlain(t *testing.T) {
	t.Parallel()
	tests := map[string]string{
		`M{\"u}nster and M\"unster and M\"{u}nster`: "Münster and Münster and Münster",
		`Erd{\H o}s, {\L}ukasz, stra{\ss}e`:         "Erdős, Łukasz, straße",
		`na{\"\i}ve \v{C}ech \'{\i}`:                "naïve Čech í",
		`{CRISPR} in {\emph{E. coli}}`:              "CRISPR in <i>E. coli</i>",
		`\textbf{a} H\textsubscript{2}O`:            "<b>a</b> H<sub>2</sub>O",
		`10\% \& \$5 \_x \#1`:                       "10% & $5 _x #1",
		"pages 1--2 --- ``quoted''":                 "pages 1–2 — “quoted”",
		`$\alpha_{1}$ decay`:                        `$\alpha_{1}$ decay`,
		`a~b\\c`:                                    "a b c",
		`\unknown{kept}`:                            "kept",
		`only $ one`:                                "only $ one",
		`a } b { c`:                                 "a b c",
		`trailing \`:                                "trailing",
		`\'`:                                        "",
		`a \textless{} b`:                           "a &lt; b",
	}
	for input, want := range tests {
		t.Run(input, func(t *testing.T) {
			t.Parallel()
			if got := plain(input); got != want {
				t.Errorf("want %q, got %q", want, got)
			}
		})
	}
}

func TestNames(t *testing.T) {
	t.Parallel()
	tests := []struct{ name, input, want string }{
		{"family first", "Lovelace, Ada", "Ada|Lovelace"},
		{"given first", "Ada King Lovelace", "Ada King|Lovelace"},
		{"particle", "Ludwig van Beethoven", "Ludwig|van Beethoven"},
		{"suffix", "King, Jr., Martin Luther", "Martin Luther|King Jr."},
		{"organization", "{Barnes and Noble, Inc.} and Ada Lovelace", "Barnes and Noble, Inc.;Ada|Lovelace"},
		{"others", "Lovelace, Ada and others", "Ada|Lovelace"},
		{"line break", "Lovelace, Ada\n  and\n  Turing, Alan", "Ada|Lovelace;Alan|Turing"},
		{"accent", `M{\"u}ller, J{\"o}rg`, "Jörg|Müller"},
		{"braces in family", "{van der Berg}, Jan", "Jan|van der Berg"},
		{"single", "Aristotle", "|Aristotle"},
		{"empty", " and ", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var got []string
			for _, c := range contributors(tt.input, "Author") {
				if c.Person != nil {
					got = append(got, c.Person.GivenName+"|"+c.Person.FamilyName)
				} else {
					got = append(got, c.Organization.Name)
				}
			}
			if s := strings.Join(got, ";"); s != tt.want {
				t.Errorf("want %q, got %q", tt.want, s)
			}
		})
	}
}

func TestReadAll(t *testing.T) {
	t.Parallel()
	list, err := ReadAll([]byte(`Written by me@example.org
@comment{ignored}
@preamble{"\newcommand{\x}{y}"}
@string{jx = "Journal of " # {Examples}}
@article(one, title = "A {"}quoted{"} title", journal = jx, year = 2024, month = mar, pages={100--110}, number=3,)
@Report{two, title={Report}, number={TR-7}, date={2024-03-15/2024-04}, doi={10.5555/ABC}}
@online{three, title={Page}, url={https://example.org/a_b%20c}}`))
	if err != nil || len(list) != 3 {
		t.Fatalf("want 3 entries, got %d: %v", len(list), err)
	}
	one, two, three := list[0], list[1], list[2]
	if one.ID != "one" || one.Title != `A "quoted" title` || one.DatePublished != "2024-03" || one.Container.Title != "Journal of Examples" ||
		one.Container.Issue != "3" || one.Container.FirstPage != "100" || one.Container.LastPage != "110" {
		t.Errorf("unexpected article %+v", one)
	}
	if two.ID != "https://doi.org/10.5555/abc" || two.Number != "TR-7" || two.DatePublished != "2024-03-15" || two.Type != "Report" {
		t.Errorf("unexpected report %+v", two)
	}
	if three.ID != "https://example.org/a_b%20c" || three.Type != "WebPage" {
		t.Errorf("unexpected page %+v", three)
	}
}

func TestReadErrors(t *testing.T) {
	t.Parallel()
	for _, input := range []string{"", "no entry", "@article{a, title={x}", "@article{a, title", "@article{a, title=}", "@article{a, title={x} year=2024 =}", "@article{", `@article{a, title="x}`} {
		t.Run(input, func(t *testing.T) {
			t.Parallel()
			if _, err := Read([]byte(input)); err == nil {
				t.Error("want an error")
			}
		})
	}
	if _, err := Read(nil); !errors.Is(err, ErrNoEntry) {
		t.Errorf("want ErrNoEntry, got %v", err)
	}
}

// FuzzRead checks that no input makes the parser fail or loop.
func FuzzRead(f *testing.F) {
	f.Add(`@article{a, title = {A {\"u} $x$ \emph{b}} # jan, author="A and B, C"}`)
	f.Fuzz(func(_ *testing.T, input string) {
		_, _ = Read([]byte(input)) // only panics matter
		plain(input)
	})
}

func TestRoundTrip(t *testing.T) {
	t.Parallel()
	want := commonmeta.Data{
		ID: "https://doi.org/10.5555/12345678", Type: "JournalArticle", DatePublished: "2024-03-15",
		Title:       `50% of <i>E. coli</i> & {braces} \ ~ ^ _ # $5 – “ü”`,
		Description: "a &lt; b", Language: "en",
		Contributors: []commonmeta.Contributor{
			commonmeta.NewPerson("", "Ada", "Lovelace", "", nil, "Author"),
			commonmeta.NewOrganization("", "Barnes and Noble", "Author"),
		},
	}
	b, err := Write(want)
	if err != nil {
		t.Fatal(err)
	}
	got, err := Read(b)
	if err != nil {
		t.Fatal(err)
	}
	want.DatePublished = "2024-03" // BibTeX has no field for the day
	if got.ID != want.ID || got.Type != want.Type || got.Title != want.Title || got.Description != want.Description ||
		got.DatePublished != want.DatePublished || got.Language != want.Language || len(got.Contributors) != 2 || got.Contributors[1].Organization == nil {
		t.Errorf("want %+v, got %+v\n%s", want, got, b)
	}
}
