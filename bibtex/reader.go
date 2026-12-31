package bibtex

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	iso639_3 "github.com/barbashov/iso639-3"
	"github.com/front-matter/commonmeta/commonmeta"
	"github.com/front-matter/commonmeta/dateutils"
	"github.com/front-matter/commonmeta/doiutils"
	"github.com/front-matter/commonmeta/utils"
)

// ErrNoEntry is returned if there is no BibTeX entry.
var ErrNoEntry = errors.New("no BibTeX entry found")

// BibToCMMappings maps BibTeX and BibLaTeX entry types to Commonmeta types.
// Types that are not included are Other in Commonmeta.
var BibToCMMappings = map[string]string{
	"article":        "JournalArticle",
	"book":           "Book",
	"bookinbook":     "Book",
	"conference":     "ProceedingsArticle",
	"dataset":        "Dataset",
	"electronic":     "WebPage",
	"inbook":         "BookChapter",
	"incollection":   "BookChapter",
	"inproceedings":  "ProceedingsArticle",
	"mastersthesis":  "Dissertation",
	"misc":           "WebPage",
	"mvbook":         "Book",
	"mvproceedings":  "Proceedings",
	"online":         "WebPage",
	"patent":         "Patent",
	"periodical":     "Journal",
	"phdthesis":      "Dissertation",
	"proceedings":    "Proceedings",
	"report":         "Report",
	"software":       "Software",
	"suppbook":       "Book",
	"suppperiodical": "JournalArticle",
	"techreport":     "Report",
	"thesis":         "Dissertation",
	"unpublished":    "Manuscript",
	"www":            "WebPage",
}

// Load loads the first entry in a BibTeX file.
func Load(filename string) (commonmeta.Data, error) {
	list, err := LoadAll(filename)
	if err != nil {
		return commonmeta.Data{}, err
	}
	return list[0], nil
}

// LoadAll loads all entries in a BibTeX file.
func LoadAll(filename string) ([]commonmeta.Data, error) {
	b, err := os.ReadFile(filename)
	if err != nil {
		return nil, fmt.Errorf("reading bibtex file: %w", err)
	}
	return ReadAll(b)
}

// Read reads the first BibTeX entry.
func Read(input []byte) (commonmeta.Data, error) {
	list, err := ReadAll(input)
	if err != nil {
		return commonmeta.Data{}, err
	}
	return list[0], nil
}

// ReadAll reads all BibTeX entries.
func ReadAll(input []byte) ([]commonmeta.Data, error) {
	entries, err := parse(string(input))
	if err != nil {
		return nil, fmt.Errorf("parsing bibtex: %w", err)
	}
	if len(entries) == 0 {
		return nil, ErrNoEntry
	}
	list := make([]commonmeta.Data, len(entries))
	for i, e := range entries {
		list[i] = e.work()
	}
	return list, nil
}

// text returns the first of the fields with a value, converted from LaTeX.
func (e entry) text(names ...string) string {
	for _, name := range names {
		if value := plain(e.fields[name]); value != "" {
			return value
		}
	}
	return ""
}

func (e entry) work() commonmeta.Data {
	data := commonmeta.Data{
		Type:          cmp.Or(BibToCMMappings[e.type_], "Other"),
		ID:            doiutils.NormalizeDOI(literal(e.fields["doi"])),
		URL:           literal(e.fields["url"]),
		Title:         e.text("title"),
		Description:   e.text("abstract"),
		DatePublished: e.published(),
		Edition:       e.text("edition"),
		Version:       e.text("version"),
		Publisher:     commonmeta.Organization{Name: e.text("publisher", "institution", "school", "organization")},
	}
	if data.ID != "" {
		data.Identifiers = []commonmeta.Identifier{commonmeta.NewIdentifier(data.ID, "DOI")}
	} else {
		data.ID = cmp.Or(data.URL, e.key)
	}
	if subtitle := e.text("subtitle"); subtitle != "" {
		data.AdditionalTitles = []commonmeta.Title{{Title: subtitle, Type: "Subtitle"}}
	}
	if note := e.text("note"); note != "" {
		data.AdditionalDescriptions = []commonmeta.Description{{Description: note, Type: "Other"}}
	}
	data.Contributors = slices.Concat(contributors(e.fields["author"], "Author"), contributors(e.fields["editor"], "Editor"))
	if language := e.text("language", "langid"); language != "" {
		data.Language = languageCode(language)
	}
	if url := literal(e.fields["copyright"]); url != "" {
		if normalized, ok := utils.NormalizeCCUrl(url); ok {
			url = normalized
		}
		data.License = commonmeta.License{ID: utils.URLToSPDX(url), URL: url}
	}
	for keyword := range strings.FieldsFuncSeq(e.text("keywords"), func(r rune) bool { return r == ',' || r == ';' }) {
		if keyword = strings.TrimSpace(keyword); keyword != "" {
			data.Subjects = append(data.Subjects, commonmeta.Subject{Subject: keyword})
		}
	}
	if data.Type == "Report" {
		data.Number = e.text("number")
	}
	data.Container = e.container(data.Type)
	return data
}

// languageCode returns the ISO 639-1 code for a language code or name, or an
// empty string if the language is not known.
func languageCode(language string) string {
	switch language = strings.ToLower(language); language {
	case "american", "british", "usenglish", "ukenglish": // names in LaTeX
		return "en"
	case "ngerman", "nngerman", "austrian":
		return "de"
	}
	if code := utils.GetLanguage(language, ""); code != "" {
		return code
	}
	if l := iso639_3.FromName(strings.ToUpper(language[:1]) + language[1:]); l != nil {
		return l.Part1
	}
	return ""
}

func (e entry) container(workType string) commonmeta.Container {
	c := commonmeta.Container{
		Title:  e.text("journal", "journaltitle", "booktitle"),
		Series: e.text("series"),
		Volume: e.text("volume"),
		Issue:  e.text("issue"),
	}
	if c.Issue == "" && workType == "JournalArticle" {
		c.Issue = e.text("number") // the name in BibTeX, issue is from BibLaTeX
	}
	if issn := e.text("issn"); issn != "" {
		c.Identifiers = commonmeta.ContainerIdentifiers(issn, "ISSN")
	} else if isbn := e.text("isbn"); isbn != "" {
		c.Identifiers = commonmeta.ContainerIdentifiers(isbn, "ISBN")
	}
	// plain converts the double hyphen in page ranges to an en dash
	first, last, ok := strings.Cut(e.text("pages"), "–")
	if !ok {
		if f, l, ok := strings.Cut(first, "-"); ok && isNumber(f) && isNumber(l) {
			first, last = f, l
		}
	}
	c.FirstPage, c.LastPage = strings.TrimSpace(first), strings.TrimSpace(last)
	if c.Title == "" && c.Series == "" && c.Volume == "" && c.Issue == "" && c.FirstPage == "" && len(c.Identifiers) == 0 {
		return commonmeta.Container{}
	}
	switch workType {
	case "JournalArticle", "Journal":
		c.Type = "Journal"
	case "BookChapter":
		c.Type = "Book"
	case "ProceedingsArticle":
		c.Type = "Proceedings"
	default:
		c.Type = "Periodical"
	}
	return c
}

func isNumber(s string) bool {
	_, err := strconv.Atoi(strings.TrimSpace(s))
	return err == nil
}

// published returns the date of publication in ISO 8601 format.
func (e entry) published() string {
	if value := e.text("date"); value != "" {
		value, _, _ = strings.Cut(value, "/") // the start of a range
		if date := dateutils.ParseDate(value); date != "" {
			return date
		}
	}
	year := e.text("year")
	if len(year) != 4 || !isNumber(year) {
		return ""
	}
	month := monthNumber(e.text("month"))
	if month == 0 {
		return year
	}
	day, err := strconv.Atoi(e.text("day"))
	if err != nil || day < 1 || day > 31 {
		return fmt.Sprintf("%s-%02d", year, month)
	}
	return fmt.Sprintf("%s-%02d-%02d", year, month, day)
}

// monthNumber returns 0 if the month is not known.
func monthNumber(s string) int {
	if n, err := strconv.Atoi(s); err == nil && n >= 1 && n <= 12 {
		return n
	}
	for m := time.January; m <= time.December; m++ {
		if len(s) >= 3 && strings.HasPrefix(strings.ToLower(s), strings.ToLower(m.String()[:3])) {
			return int(m)
		}
	}
	return 0
}

// contributors parses a list of names, which are separated by "and".
func contributors(value string, role string) []commonmeta.Contributor {
	var list []commonmeta.Contributor
	for _, name := range splitNames(value) {
		if c, ok := contributor(name, role); ok {
			list = append(list, c)
		}
	}
	return list
}

// contributor parses a name in LaTeX, see [splitNames]. It returns false for
// "others", and for empty names.
func contributor(name string, role string) (commonmeta.Contributor, bool) {
	if plain(name) == "" || strings.EqualFold(name, "others") {
		return commonmeta.Contributor{}, false
	}
	person := func(given, family string) (commonmeta.Contributor, bool) {
		return commonmeta.NewPerson("", plain(given), plain(family), "", nil, role), true
	}
	parts := split(name, func(s string) int { return prefixLength(s, ",") })
	switch len(parts) {
	case 1:
	case 2: // family, given
		return person(parts[1], parts[0])
	default: // family, suffix, given
		return person(parts[2], parts[0]+" "+parts[1])
	}

	// braces around the full name keep BibTeX from splitting the name of an organization
	if words := splitWords(name); len(words) > 1 {
		// given von family, where the first word in lower case starts the family name
		i := slices.IndexFunc(words[:len(words)-1], func(w string) bool {
			return w[0] >= 'a' && w[0] <= 'z'
		})
		if i < 0 {
			i = len(words) - 1
		}
		return person(strings.Join(words[:i], " "), strings.Join(words[i:], " "))
	}
	if strings.HasPrefix(name, "{") && strings.HasSuffix(name, "}") {
		return commonmeta.NewOrganization("", plain(name), role), true
	}
	return person("", name)
}
