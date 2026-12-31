package ris

import (
	"errors"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"

	"github.com/front-matter/commonmeta/authorutils"
	"github.com/front-matter/commonmeta/commonmeta"
	"github.com/front-matter/commonmeta/dateutils"
	"github.com/front-matter/commonmeta/doiutils"
)

// ErrNoRecord is returned if there is no RIS record.
var ErrNoRecord = errors.New("no RIS record found")

// RISToCMMappings maps RIS types to Commonmeta types. Types that are not
// included are Other in Commonmeta.
var RISToCMMappings = map[string]string{
	"ABST":    "Document",
	"BLOG":    "BlogPost",
	"BOOK":    "Book",
	"CHAP":    "BookChapter",
	"COMP":    "Software",
	"CONF":    "Proceedings",
	"CPAPER":  "ProceedingsArticle",
	"CTLG":    "Collection",
	"DATA":    "Dataset",
	"DBASE":   "Dataset",
	"DICT":    "Entry",
	"EBOOK":   "Book",
	"ECHAP":   "BookChapter",
	"EDBOOK":  "Book",
	"EJOUR":   "JournalArticle",
	"ELEC":    "WebPage",
	"ENCYC":   "Entry",
	"FIGURE":  "Image",
	"GRANT":   "Grant",
	"INPR":    "JournalArticle",
	"JFULL":   "JournalArticle",
	"JOUR":    "JournalArticle",
	"LEGAL":   "LegalDocument",
	"MANSCPT": "Manuscript",
	"MAP":     "Map",
	"MPCT":    "Audiovisual",
	"MULTI":   "Audiovisual",
	"PAT":     "Patent",
	"PCOMM":   "PersonalCommunication",
	"RPRT":    "Report",
	"SLIDE":   "Presentation",
	"SOUND":   "Sound",
	"STAND":   "Standard",
	"THES":    "Dissertation",
	"UNPB":    "Manuscript",
	"VIDEO":   "Audiovisual",
	"WEB":     "WebPage",
}

// line matches a line with a tag. Values can be empty, also without the space
// after the hyphen.
var line = regexp.MustCompile(`^\s*([A-Z][A-Z0-9])  ?-(?: (.*))?$`)

// record has the values for each tag of a RIS record.
type record map[string][]string

// first returns the first value of the first tag that has one.
func (r record) first(tags ...string) string {
	for _, tag := range tags {
		if len(r[tag]) > 0 {
			return r[tag][0]
		}
	}
	return ""
}

// Load loads the first record in a RIS file.
func Load(filename string) (commonmeta.Data, error) {
	list, err := LoadAll(filename)
	if err != nil {
		return commonmeta.Data{}, err
	}
	return list[0], nil
}

// LoadAll loads all records in a RIS file.
func LoadAll(filename string) ([]commonmeta.Data, error) {
	b, err := os.ReadFile(filename)
	if err != nil {
		return nil, fmt.Errorf("reading ris file: %w", err)
	}
	return ReadAll(b)
}

// Read reads the first RIS record.
func Read(input []byte) (commonmeta.Data, error) {
	list, err := ReadAll(input)
	if err != nil {
		return commonmeta.Data{}, err
	}
	return list[0], nil
}

// ReadAll reads all RIS records.
func ReadAll(input []byte) ([]commonmeta.Data, error) {
	records := parse(string(input))
	if len(records) == 0 {
		return nil, ErrNoRecord
	}
	list := make([]commonmeta.Data, len(records))
	for i, r := range records {
		list[i] = r.work()
	}
	return list, nil
}

// parse splits the input into records. A record starts with TY, and lines
// without a tag continue the value of the line before.
func parse(input string) []record {
	var records []record
	var r record
	tag := ""
	input = strings.TrimPrefix(strings.ToValidUTF8(input, "\uFFFD"), "\uFEFF")
	input = strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(input)
	for text := range strings.SplitSeq(input, "\n") {
		m := line.FindStringSubmatch(text)
		switch {
		case m == nil:
			text = strings.TrimSpace(text)
			if values := r[tag]; text != "" && len(values) > 0 {
				values[len(values)-1] += " " + text
			}
		case m[1] == "TY":
			r = record{"TY": {strings.TrimSpace(m[2])}}
			records = append(records, r)
			tag = ""
		case m[1] == "ER":
			r, tag = nil, ""
		case r != nil:
			tag = ""
			if value := strings.TrimSpace(m[2]); value != "" {
				tag = m[1]
				r[tag] = append(r[tag], value)
			}
		}
	}
	return records
}

func (r record) work() commonmeta.Data {
	data := commonmeta.Data{
		ID:            doiutils.NormalizeDOI(r.first("DO")),
		Type:          RISToCMMappings[strings.ToUpper(r.first("TY"))],
		Title:         r.first("T1", "TI"),
		URL:           r.first("UR"),
		DatePublished: date(r.first("PY", "DA")),
		Description:   r.first("AB", "N2"),
		Language:      r.first("LA"),
		Publisher:     commonmeta.Organization{Name: r.first("PB")},
	}
	if data.Type == "" {
		data.Type = "Other"
	}
	if data.ID != "" {
		data.Identifiers = []commonmeta.Identifier{commonmeta.NewIdentifier(data.ID, "DOI")}
	} else {
		data.ID = data.URL
	}
	if created := date(r.first("Y1")); data.DatePublished == "" {
		data.DatePublished = created
	} else {
		data.Dates.Created = created
	}
	for _, role := range []struct{ tags, role string }{{"AU A1", "Author"}, {"ED", "Editor"}} {
		for tag := range strings.FieldsSeq(role.tags) {
			for _, name := range r[tag] {
				data.Contributors = append(data.Contributors, contributor(name, role.role))
			}
		}
	}
	if title := r.first("T2", "JO", "JF"); title != "" {
		data.Container = commonmeta.Container{
			Title:     title,
			Volume:    r.first("VL"),
			Issue:     r.first("IS"),
			FirstPage: r.first("SP"),
			LastPage:  r.first("EP"),
		}
		if data.Type == "JournalArticle" {
			data.Container.Type = "Journal"
		}
	}
	for _, keyword := range r["KW"] {
		data.Subjects = append(data.Subjects, commonmeta.Subject{Subject: keyword})
	}
	return data
}

// contributor parses a name. Names of persons are "family, given, suffix".
func contributor(name string, role string) commonmeta.Contributor {
	if family, given, ok := strings.Cut(name, ","); ok && authorutils.IsPersonalName(name) {
		given, _, _ = strings.Cut(given, ",")
		return commonmeta.NewPerson("", strings.TrimSpace(given), strings.TrimSpace(family), "", nil, role)
	}
	given, family, organization := authorutils.ParseName(name)
	if organization != "" {
		return commonmeta.NewOrganization("", organization, role)
	}
	return commonmeta.NewPerson("", given, family, "", nil, role)
}

// date converts a date in the format YYYY/MM/DD/other to ISO 8601. All parts
// but the year are optional.
func date(value string) string {
	if strings.Contains(value, "-") {
		return dateutils.ParseDate(value)
	}
	parts := strings.Split(value, "/")
	for i, part := range parts {
		parts[i] = strings.TrimSpace(part)
		if n, err := strconv.Atoi(parts[i]); err != nil || n < 1 || i == 3 {
			parts = parts[:i]
			break
		}
	}
	if len(parts) == 0 {
		return ""
	}
	return dateutils.GetDateFromCrossrefParts(parts...)
}
