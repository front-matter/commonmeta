// Package bibtex writes commonmeta metadata as BibTeX.
package bibtex

import (
	"errors"
	"fmt"
	"html"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/front-matter/commonmeta/commonmeta"
	"github.com/front-matter/commonmeta/doiutils"
)

// ErrNoMetadata is returned for works without ID, URL and title.
var ErrNoMetadata = errors.New("no metadata for a BibTeX entry")

// field is a field of a BibTeX entry. The value is LaTeX, without the
// delimiting braces.
type field struct {
	name, value string
	// macro is true for values written without braces, such as month names.
	macro bool
}

// Write writes the metadata of a work as BibTeX entry.
func Write(data commonmeta.Data) ([]byte, error) {
	return WriteAll([]commonmeta.Data{data})
}

// WriteAll writes the metadata of works as BibTeX entries, separated by blank
// lines. BibTeX doesn't allow repeated citation keys, they get a numeric suffix.
func WriteAll(list []commonmeta.Data) ([]byte, error) {
	entries := make([]string, len(list))
	seen := make(map[string]bool, len(list))
	for i, data := range list {
		if data.ID == "" && data.URL == "" && data.Title == "" {
			return nil, fmt.Errorf("writing work %d: %w", i+1, ErrNoMetadata)
		}
		base := citationKey(data)
		key := base
		// BibTeX ignores the case of citation keys when looking for repeated ones
		for n := 2; seen[strings.ToLower(key)]; n++ {
			key = base + "-" + strconv.Itoa(n)
		}
		seen[strings.ToLower(key)] = true
		entries[i] = format(key, data)
	}
	return []byte(strings.Join(entries, "\n")), nil
}

// format formats a work as BibTeX entry, with the fields in alphabetical order.
func format(key string, data commonmeta.Data) string {
	type_, ok := CMToBibMappings[data.Type]
	if !ok {
		type_ = "misc"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "@%s{%s", type_, key)
	for _, f := range fields(type_, data) {
		if f.macro {
			fmt.Fprintf(&b, ",\n    %s = %s", f.name, f.value)
		} else {
			fmt.Fprintf(&b, ",\n    %s = {%s}", f.name, f.value)
		}
	}
	b.WriteString("\n}\n")
	return b.String()
}

// fields returns the fields of a BibTeX entry that have a value, sorted by name.
func fields(type_ string, data commonmeta.Data) []field {
	var list []field
	add := func(name, value string) {
		if value != "" {
			list = append(list, field{name: name, value: value})
		}
	}
	container := data.Container
	// chapters and conference papers are part of a book
	inBook := type_ == "inbook" || type_ == "inproceedings"

	add("abstract", latex(data.Description))
	add("author", names(data.Contributors, "Author"))
	add("copyright", verbatim(data.License.URL))
	doi, _ := doiutils.ValidateDOI(data.ID)
	add("doi", verbatim(doi))
	add("edition", latex(data.Edition))
	add("editor", names(data.Contributors, "Editor"))
	add("isbn", latex(container.Identifier("ISBN")))
	add("issn", latex(container.Identifier("ISSN")))
	add("issue", latex(container.Issue))
	add("language", latex(data.Language))
	add("pages", pages(container))
	add("title", title(data))
	add("url", verbatim(data.URL))
	add("volume", latex(container.Volume))

	series := container.Series
	switch {
	case inBook:
		add("booktitle", latex(container.Title))
	case slices.Contains([]string{"Journal", "Periodical", "Blog"}, container.Type):
		add("journal", latex(container.Title))
	case series == "" && slices.Contains([]string{"BookSeries", "ProceedingsSeries", "Series"}, container.Type):
		series = container.Title
	}
	add("series", latex(series))

	switch type_ {
	case "phdthesis":
		add("institution", latex(data.Publisher.Name))
	case "article":
	default:
		add("location", latex(container.Location))
		add("publisher", latex(data.Publisher.Name))
	}
	if type_ == "techreport" {
		add("number", latex(data.Number))
	}

	if date, year, month := published(data.DatePublished); year != "" {
		// the publication date, as in commonmeta-py and commonmeta-rs
		add("urldate", date)
		add("year", year)
		if month != "" {
			list = append(list, field{name: "month", value: month, macro: true})
		}
	}

	slices.SortFunc(list, func(a, b field) int { return strings.Compare(a.name, b.name) })
	return list
}

// citationKey returns the DOI of a work, or its ID or URL, without the
// characters that BibTeX or LaTeX don't allow in citation keys.
func citationKey(data commonmeta.Data) string {
	key, _ := doiutils.ValidateDOI(data.ID)
	for _, v := range []string{data.ID, data.URL, "untitled"} {
		if key == "" {
			key = v
		}
	}
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) || unicode.IsControl(r) || strings.ContainsRune(`{},%#~\"`, r) {
			return '_'
		}
		return r
	}, key)
}

// title returns the title of a work, followed by the subtitle.
func title(data commonmeta.Data) string {
	t := latex(data.Title)
	for _, v := range data.AdditionalTitles {
		if v.Type == "Subtitle" && t != "" && v.Title != "" {
			return t + ": " + latex(v.Title)
		}
	}
	return t
}

// pages returns the page range, with the double hyphen used by BibTeX.
func pages(c commonmeta.Container) string {
	if c.FirstPage != "" && c.LastPage != "" {
		return latex(c.FirstPage) + "--" + latex(c.LastPage)
	}
	return latex(c.FirstPage + c.LastPage)
}

// published returns the date in ISO 8601 format, the year, and the BibTeX macro
// for the month. Year and month are empty if they are not known.
func published(s string) (date, year, month string) {
	date, _, _ = strings.Cut(s, "T")
	for _, layout := range []string{time.DateOnly, "2006-01", "2006"} {
		t, err := time.Parse(layout, date)
		if err != nil {
			continue
		}
		if layout != "2006" {
			month = strings.ToLower(t.Format("Jan"))
		}
		return date, t.Format("2006"), month
	}
	return "", "", ""
}

// names returns the names of the contributors with the given role.
func names(contributors []commonmeta.Contributor, role string) string {
	var list []string
	for _, c := range contributors {
		if !slices.Contains(c.Roles, role) {
			continue
		}
		if n := name(c); n != "" {
			list = append(list, n)
		}
	}
	return strings.Join(list, " and ")
}

// name returns the name of a contributor as "family, given". Names of
// organizations are in braces, as BibTeX would split them into given and family
// name otherwise.
func name(c commonmeta.Contributor) string {
	family, given := latex(c.FamilyName()), latex(c.GivenName())
	switch {
	case family != "" && given != "":
		return protect(family) + ", " + protect(given)
	case family != "" && strings.Contains(family, " "):
		return "{" + family + "}"
	case family != "":
		return protect(family)
	}
	n := latex(c.Name())
	if n != "" && c.Type == "Organization" {
		return "{" + n + "}"
	}
	return protect(n)
}

// nameSyntax matches what separates names, or the parts of a name, in BibTeX.
var nameSyntax = regexp.MustCompile(`(?i),|(^|\s)and(\s|$)`)

// protect puts a name in braces if BibTeX would split it.
func protect(name string) string {
	if nameSyntax.MatchString(name) {
		return "{" + name + "}"
	}
	return name
}

// verbatim returns a DOI or URL, which are not LaTeX and must not be escaped.
// Characters that would break the entry are percent-encoded.
func verbatim(s string) string {
	return unsafe.ReplaceAllStringFunc(strings.TrimSpace(s), url.PathEscape)
}

var unsafe = regexp.MustCompile(`[{}\\\s]`)

// escaper escapes the characters that have a meaning in LaTeX. Braces are
// written as commands, as BibTeX also counts escaped braces.
var escaper = strings.NewReplacer(
	`\`, `\textbackslash{}`,
	`{`, `\textbraceleft{}`,
	`}`, `\textbraceright{}`,
	`~`, `\textasciitilde{}`,
	`^`, `\textasciicircum{}`,
	`<`, `\textless{}`,
	`>`, `\textgreater{}`,
	`&`, `\&`,
	`%`, `\%`,
	`$`, `\$`,
	`#`, `\#`,
	`_`, `\_`,
)

// tag matches the HTML, JATS and MathML tags found in titles and abstracts.
// Other text in angle brackets is not a tag, e.g. in "a<b and c>d".
var tag = regexp.MustCompile(`(?i)<(/?)((?:mml|jats):[a-z-]+|a|b|blockquote|br|code|div|em|h[1-6]|i|li|ol|p|pre|scp|span|strong|sub|sup|tt|u|ul)(?:\s+[\w:-]+\s*=\s*(?:"[^"]*"|'[^']*'))*\s*(/?)>`)

// commands are the LaTeX commands for HTML tags. Other tags are dropped.
var commands = map[string]string{
	"i":           `\emph{`,
	"em":          `\emph{`,
	"jats:italic": `\emph{`,
	"b":           `\textbf{`,
	"strong":      `\textbf{`,
	"jats:bold":   `\textbf{`,
	"code":        `\texttt{`,
	"tt":          `\texttt{`,
	"sub":         `\textsubscript{`,
	"jats:sub":    `\textsubscript{`,
	"sup":         `\textsuperscript{`,
	"jats:sup":    `\textsuperscript{`,
}

// blocks are the tags that separate words.
var blocks = []string{"blockquote", "br", "div", "h1", "h2", "h3", "h4", "h5", "h6", "li", "ol", "p", "pre", "ul", "jats:p", "jats:title", "jats:sec"}

// latex converts text with HTML markup to LaTeX. The braces in the result are
// always balanced, also if the tags are not.
func latex(s string) string {
	var b strings.Builder
	var open []string
	text := func(s string) {
		b.WriteString(escaper.Replace(html.UnescapeString(s)))
	}
	pos := 0
	for _, m := range tag.FindAllStringSubmatchIndex(s, -1) {
		text(s[pos:m[0]])
		pos = m[1]
		name := strings.ToLower(s[m[4]:m[5]])
		closing, empty := m[2] != m[3], m[6] != m[7]
		command, ok := commands[name]
		switch {
		case slices.Contains(blocks, name):
			b.WriteString(" ")
		case !ok || empty:
		case !closing:
			b.WriteString(command)
			open = append(open, name)
		default:
			// also closes tags that were opened later and not closed
			if i := lastIndex(open, name); i >= 0 {
				b.WriteString(strings.Repeat("}", len(open)-i))
				open = open[:i]
			}
		}
	}
	text(s[pos:])
	b.WriteString(strings.Repeat("}", len(open)))
	return strings.Join(strings.Fields(b.String()), " ")
}

// lastIndex returns the index of the last v in list, or -1.
func lastIndex(list []string, v string) int {
	for i := len(list) - 1; i >= 0; i-- {
		if list[i] == v {
			return i
		}
	}
	return -1
}

// CMToBibMappings maps Commonmeta types to BibTeX entry types. Other types are
// misc.
var CMToBibMappings = map[string]string{
	"Preprint":           "article",
	"BlogPost":           "article",
	"Book":               "book",
	"BookChapter":        "inbook",
	"Dissertation":       "phdthesis",
	"Erratum":            "article",
	"JournalArticle":     "article",
	"Manuscript":         "unpublished",
	"Other":              "misc",
	"Proceedings":        "proceedings",
	"ProceedingsArticle": "inproceedings",
	"Report":             "techreport",
	"Retraction":         "article",
}
