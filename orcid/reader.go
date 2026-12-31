// Package orcid converts ORCID records from and to commonmeta persons.
package orcid

import (
	"bytes"
	"cmp"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/front-matter/commonmeta/commonmeta"
	"github.com/front-matter/commonmeta/jsonutils"
	"github.com/front-matter/commonmeta/utils"
)

const (
	apiURL      = "https://pub.orcid.org/v3.0"
	contentType = "application/vnd.orcid+xml"
)

// ErrNoRecord is returned for content that is not an ORCID record, for example
// the error message that ORCID provides for a locked record.
var ErrNoRecord = errors.New("not an ORCID record")

// identifierTypes maps the types of external identifiers to commonmeta.
var identifierTypes = map[string]string{
	"ResearcherID":     "ResearcherID",
	"rid":              "ResearcherID",
	"Scopus Author ID": "ScopusID",
	"ISNI":             "ISNI",
	"Wikidata":         "Wikidata",
}

// organizationSources maps the sources of organization identifiers to
// commonmeta. Identifiers from other sources are not used.
var organizationSources = map[string]string{
	"ROR":      "ROR",
	"FUNDREF":  "FundRef",
	"OFR":      "FundRef",
	"GRID":     "GRID",
	"ISNI":     "ISNI",
	"RINGGOLD": "Ringgold",
	"WIKIDATA": "Wikidata",
}

// educationRole is the role of an affiliation that is an education. It is
// followed by the degree if that is known.
const educationRole = "Education"

// Fetch retrieves the record for an ORCID iD from the ORCID public API and
// converts it.
func Fetch(id string) (commonmeta.Person, error) {
	raw, err := FetchRaw(id)
	if err != nil {
		return commonmeta.Person{}, err
	}
	return Read(raw)
}

// FetchRaw retrieves the record for an ORCID iD as XML from the ORCID public API.
func FetchRaw(id string) ([]byte, error) {
	return fetch(apiURL, id)
}

func fetch(api string, str string) (_ []byte, err error) {
	id, ok := utils.ValidateORCID(str)
	if !ok {
		return nil, fmt.Errorf("%s: not an ORCID iD", str)
	}
	req, err := http.NewRequest(http.MethodGet, api+"/"+id+"/record", nil)
	if err != nil {
		return nil, fmt.Errorf("fetching ORCID record: %w", err)
	}
	req.Header.Set("Accept", contentType)
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetching ORCID record: %w", err)
	}
	defer func() { _ = resp.Body.Close() }() // the response has been read
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("fetching ORCID record %s: %s", id, resp.Status)
	}
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("fetching ORCID record: %w", err)
	}
	return raw, nil
}

// Load reads a record from a JSON or XML file and converts it. It returns the
// first record if the file has a list.
func Load(filename string) (commonmeta.Person, error) {
	persons, err := LoadAll(filename)
	if err != nil {
		return commonmeta.Person{}, err
	}
	if len(persons) == 0 {
		return commonmeta.Person{}, ErrNoRecord
	}
	return persons[0], nil
}

// LoadAll reads one or more records from a file and converts them. The file has
// a single record in JSON or XML, or a JSON list.
func LoadAll(filename string) ([]commonmeta.Person, error) {
	b, err := os.ReadFile(filename)
	if err != nil {
		return nil, fmt.Errorf("reading ORCID file: %w", err)
	}
	items := []jsontext.Value{b}
	if bytes.HasPrefix(bytes.TrimSpace(b), []byte("[")) {
		if err := json.Unmarshal(b, &items, jsonutils.External); err != nil {
			return nil, fmt.Errorf("parsing ORCID records: %w", err)
		}
	}
	persons := make([]commonmeta.Person, len(items))
	for i, item := range items {
		if persons[i], err = Read(item); err != nil {
			return nil, fmt.Errorf("ORCID record %d: %w", i, err)
		}
	}
	return persons, nil
}

// Read converts an ORCID record in JSON or XML format. In JSON this can also be
// the person section of a record, which has no affiliations.
func Read(raw []byte) (commonmeta.Person, error) {
	var r record
	var err error
	if bytes.HasPrefix(bytes.TrimSpace(raw), []byte("<")) {
		r, err = parseXML(raw)
	} else {
		r, err = parseJSON(raw)
	}
	if err != nil {
		return commonmeta.Person{}, err
	}
	return convert(r)
}

func parseXML(raw []byte) (record, error) {
	var doc struct {
		XMLName xml.Name
		record
	}
	if err := xml.Unmarshal(raw, &doc); err != nil {
		return record{}, fmt.Errorf("parsing ORCID XML: %w", err)
	}
	if doc.XMLName.Local != "record" {
		return record{}, fmt.Errorf("%w: found %s element", ErrNoRecord, doc.XMLName.Local)
	}
	r := doc.record
	if r.History != nil && r.History.Modified != "" {
		r.Person.Modified = r.History.Modified
	}
	return r, nil
}

func parseJSON(raw []byte) (record, error) {
	var r record
	var fields map[string]jsontext.Value
	if err := json.Unmarshal(raw, &fields, jsonutils.External); err != nil {
		return r, fmt.Errorf("parsing ORCID JSON: %w", err)
	}
	var target any = &r
	if fields["orcid-identifier"] == nil && fields["person"] == nil {
		if fields["name"] == nil {
			return r, ErrNoRecord
		}
		target = &r.Person
	}
	if err := json.Unmarshal(raw, target, jsonutils.External); err != nil {
		return r, fmt.Errorf("parsing ORCID JSON: %w", err)
	}
	return r, nil
}

func convert(r record) (commonmeta.Person, error) {
	// the path of a section starts with the ORCID iD
	section, _, _ := strings.Cut(strings.TrimPrefix(r.Person.Path, "/"), "/")
	id := utils.NormalizeORCID(strings.TrimSpace(cmp.Or(r.Identifier.Path, r.Identifier.URI, section)))
	if id == "" {
		return commonmeta.Person{}, fmt.Errorf("%w: no valid ORCID iD", ErrNoRecord)
	}
	p := commonmeta.Person{
		ID:          id,
		DateUpdated: strings.TrimSpace(string(r.Person.Modified)),
		AssertedBy:  "ORCID",
	}
	if n := r.Person.Name; n != nil {
		p.GivenName = n.GivenNames.text()
		p.FamilyName = n.FamilyName.text()
		p.Name = n.CreditName.text()
	}
	for _, v := range r.Person.OtherNames.Items {
		if s := strings.TrimSpace(v.Content); s != "" {
			p.AdditionalNames = append(p.AdditionalNames, s)
		}
	}
	if r.Person.Biography != nil {
		p.Description = strings.TrimSpace(r.Person.Biography.Content)
	}
	for _, v := range r.Person.ExternalIDs.Items {
		kind, identifier := strings.TrimSpace(v.Type), strings.TrimSpace(v.Value)
		if identifier != "" {
			p.Identifiers = append(p.Identifiers, commonmeta.NewIdentifier(identifier, cmp.Or(identifierTypes[kind], kind)))
		}
	}
	for _, v := range r.Person.URLs.Items {
		if u := v.URL.text(); u != "" {
			p.URLs = append(p.URLs, commonmeta.NamedURL{Name: strings.TrimSpace(v.Name), URL: u})
		}
	}
	for _, v := range r.Person.Addresses.Items {
		if p.Country == "" {
			p.Country = v.Country.text()
		}
	}
	for _, g := range r.Activities.Employments.Groups {
		for _, v := range g.Summaries {
			if v.Employment != nil {
				g.XMLEmployment = append(g.XMLEmployment, *v.Employment)
			}
		}
		for _, v := range g.XMLEmployment {
			p.Affiliations = appendAffiliation(p.Affiliations, v, strings.TrimSpace(v.Role))
		}
	}
	for _, g := range r.Activities.Educations.Groups {
		for _, v := range g.Summaries {
			if v.Education != nil {
				g.XMLEducation = append(g.XMLEducation, *v.Education)
			}
		}
		for _, v := range g.XMLEducation {
			role := educationRole
			if degree := strings.TrimSpace(v.Role); degree != "" {
				role += ": " + degree
			}
			p.Affiliations = appendAffiliation(p.Affiliations, v, role)
		}
	}
	return p, nil
}

func appendAffiliation(list []commonmeta.Affiliation, s summary, role string) []commonmeta.Affiliation {
	a := commonmeta.Affiliation{
		Name:      strings.TrimSpace(s.Organization.Name),
		Role:      role,
		StartDate: s.Start.String(),
		EndDate:   s.End.String(),
	}
	if a.Name == "" {
		return list
	}
	if department := strings.TrimSpace(s.Department); department != "" {
		a.Name += ", " + department
	}
	if d := s.Organization.Disambiguated; d != nil {
		kind := organizationSources[strings.ToUpper(strings.TrimSpace(d.Source))]
		if id := strings.TrimSpace(d.Identifier); kind != "" && id != "" {
			a.Identifier, a.IdentifierType = id, kind
		}
	}
	return append(list, a)
}

func (v value) text() string {
	return strings.TrimSpace(string(v))
}

// String returns the date in ISO 8601 format, with the precision that is known.
func (d *fuzzyDate) String() string {
	if d == nil || d.Year.text() == "" {
		return ""
	}
	date := fmt.Sprintf("%04s", d.Year.text())
	if month := d.Month.text(); month != "" {
		date += fmt.Sprintf("-%02s", month)
		if day := d.Day.text(); day != "" {
			date += fmt.Sprintf("-%02s", day)
		}
	}
	return date
}
