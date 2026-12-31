package openalex

import (
	"encoding/json/v2"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/front-matter/commonmeta/commonmeta"
	"github.com/front-matter/commonmeta/doiutils"
	"github.com/front-matter/commonmeta/utils"
)

// CMToOAMappings maps Commonmeta types to OpenAlex types. Types that are not
// included are other in OpenAlex.
var CMToOAMappings = map[string]string{
	"BlogPost":            "article",
	"Book":                "book",
	"BookChapter":         "book-chapter",
	"BookPart":            "book-chapter",
	"BookSection":         "book-chapter",
	"Component":           "paratext",
	"Dataset":             "dataset",
	"Dissertation":        "dissertation",
	"Document":            "editorial",
	"Entry":               "reference-entry",
	"Erratum":             "erratum",
	"Grant":               "grant",
	"InteractiveResource": "libguides",
	"JournalArticle":      "article",
	"PeerReview":          "peer-review",
	"Preprint":            "preprint",
	"ProceedingsArticle":  "conference-paper",
	"Report":              "report",
	"Retraction":          "retraction",
	"Review":              "review",
	"Software":            "software",
	"Standard":            "standard",
	"StudyRegistration":   "study-registration",
}

// CMToOAContainerTypes maps Commonmeta container types to OpenAlex source
// types. Types that are not included are other in OpenAlex.
var CMToOAContainerTypes = map[string]string{
	"Book":              "ebook platform",
	"BookSeries":        "book series",
	"DataRepository":    "repository",
	"Journal":           "journal",
	"Proceedings":       "conference",
	"ProceedingsSeries": "conference",
	"Repository":        "repository",
}

// SPDXToOALicenses maps SPDX license IDs to OpenAlex licenses.
var SPDXToOALicenses = map[string]string{
	"CC-BY-3.0":       "cc-by",
	"CC-BY-4.0":       "cc-by",
	"CC-BY-NC-3.0":    "cc-by-nc",
	"CC-BY-NC-4.0":    "cc-by-nc",
	"CC-BY-NC-ND-3.0": "cc-by-nc-nd",
	"CC-BY-NC-ND-4.0": "cc-by-nc-nd",
	"CC-BY-NC-SA-3.0": "cc-by-nc-sa",
	"CC-BY-NC-SA-4.0": "cc-by-nc-sa",
	"CC-BY-ND-3.0":    "cc-by-nd",
	"CC-BY-ND-4.0":    "cc-by-nd",
	"CC-BY-SA-3.0":    "cc-by-sa",
	"CC-BY-SA-4.0":    "cc-by-sa",
	"CC0-1.0":         "cc0",
}

// The out types are a work as given by the OpenAlex API, where values that are
// not known are null. Pointers are used for these values.
type outWork struct {
	ID                    *string           `json:"id"`
	DOI                   *string           `json:"doi"`
	Title                 *string           `json:"title"`
	DisplayName           *string           `json:"display_name"`
	PublicationYear       *int              `json:"publication_year"`
	PublicationDate       *string           `json:"publication_date"`
	IDs                   outIDs            `json:"ids"`
	Language              *string           `json:"language"`
	Type                  string            `json:"type"`
	PrimaryLocation       outLocation       `json:"primary_location"`
	BestOALocation        *outOALocation    `json:"best_oa_location"`
	Authorships           []outAuthorship   `json:"authorships"`
	Biblio                outBiblio         `json:"biblio"`
	PrimaryTopic          *outTopic         `json:"primary_topic"`
	Topics                []outTopic        `json:"topics"`
	Awards                []outAward        `json:"awards"`
	Funders               []outInstitution  `json:"funders"`
	ReferencedWorks       []string          `json:"referenced_works"`
	AbstractInvertedIndex *map[string][]int `json:"abstract_inverted_index"`
}

type outIDs struct {
	OpenAlex string `json:"openalex,omitempty"`
	DOI      string `json:"doi,omitempty"`
	PMID     string `json:"pmid,omitempty"`
	PMCID    string `json:"pmcid,omitempty"`
}

type outOALocation struct {
	LandingPageURL *string `json:"landing_page_url"`
	PDFURL         *string `json:"pdf_url"`
	License        *string `json:"license"`
}

type outLocation struct {
	LandingPageURL *string    `json:"landing_page_url"`
	PDFURL         *string    `json:"pdf_url"`
	Source         *outSource `json:"source"`
	License        *string    `json:"license"`
}

type outSource struct {
	DisplayName          string    `json:"display_name"`
	ISSNL                *string   `json:"issn_l"`
	ISSN                 *[]string `json:"issn"`
	Type                 string    `json:"type"`
	HostOrganizationName *string   `json:"host_organization_name"`
}

type outAuthorship struct {
	AuthorPosition        string           `json:"author_position"`
	Author                outAuthor        `json:"author"`
	Institutions          []outInstitution `json:"institutions"`
	RawAuthorName         *string          `json:"raw_author_name"`
	RawAffiliationStrings []string         `json:"raw_affiliation_strings"`
}

type outAuthor struct {
	DisplayName *string `json:"display_name"`
	ORCID       *string `json:"orcid"`
}

type outInstitution struct {
	DisplayName *string `json:"display_name"`
	ROR         *string `json:"ror"`
}

type outBiblio struct {
	Volume    *string `json:"volume"`
	Issue     *string `json:"issue"`
	FirstPage *string `json:"first_page"`
	LastPage  *string `json:"last_page"`
}

type outTopic struct {
	ID          string    `json:"id"`
	DisplayName string    `json:"display_name"`
	Subfield    *outTopic `json:"subfield,omitempty"`
}

type outAward struct {
	FunderAwardID     string  `json:"funder_award_id"`
	DisplayName       *string `json:"display_name"`
	FunderDisplayName *string `json:"funder_display_name"`
}

// Write writes a work in the format of the OpenAlex API.
func Write(data commonmeta.Data) ([]byte, error) {
	return marshal(convert(data))
}

// WriteAll writes a list of works in the format of the OpenAlex API.
func WriteAll(list []commonmeta.Data) ([]byte, error) {
	works := make([]outWork, len(list))
	for i, data := range list {
		works[i] = convert(data)
	}
	return marshal(works)
}

func marshal(v any) ([]byte, error) {
	// writes the words of the abstract in the same order each time
	output, err := json.Marshal(v, json.Deterministic(true))
	if err != nil {
		return nil, fmt.Errorf("writing openalex: %w", err)
	}
	return output, nil
}

func convert(data commonmeta.Data) outWork {
	ids := outIDs{
		OpenAlex: openAlexURL(identifier(data, "OpenAlex")),
		DOI:      doiutils.NormalizeDOI(data.ID),
	}
	if ids.DOI == "" {
		ids.DOI = doiutils.NormalizeDOI(identifier(data, "DOI"))
	}
	if v := lastSegment(identifier(data, "PMID")); v != "" {
		ids.PMID = "https://pubmed.ncbi.nlm.nih.gov/" + v
	}
	if v := lastSegment(identifier(data, "PMCID")); v != "" {
		ids.PMCID = "https://www.ncbi.nlm.nih.gov/pmc/articles/" + v
	}

	type_ := CMToOAMappings[data.Type]
	if type_ == "" {
		type_ = "other"
	}
	work := outWork{
		ID:              nullable(ids.OpenAlex),
		DOI:             nullable(ids.DOI),
		Title:           nullable(data.Title),
		DisplayName:     nullable(data.Title),
		PublicationDate: nullable(data.DatePublished),
		IDs:             ids,
		Language:        nullable(data.Language),
		Type:            type_,
		Authorships:     authorships(data.Contributors),
		Biblio: outBiblio{
			Volume:    nullable(data.Container.Volume),
			Issue:     nullable(data.Container.Issue),
			FirstPage: nullable(data.Container.FirstPage),
			LastPage:  nullable(data.Container.LastPage),
		},
	}
	if len(data.DatePublished) >= 4 {
		if year, err := strconv.Atoi(data.DatePublished[:4]); err == nil {
			work.PublicationYear = &year
		}
	}
	addLocations(&work, data)
	addTopics(&work, data.Subjects)
	addFunding(&work, data.FundingReferences)
	for _, r := range data.References {
		if id := openAlexURL(r.ID); id != "" {
			work.ReferencedWorks = append(work.ReferencedWorks, id)
		}
	}
	if words := strings.Fields(data.Description); len(words) > 0 {
		index := make(map[string][]int)
		for i, word := range words {
			index[word] = append(index[word], i)
		}
		work.AbstractInvertedIndex = &index
	}
	return work
}

func authorships(contributors []commonmeta.Contributor) []outAuthorship {
	var list []outAuthorship
	for i, c := range contributors {
		name := strings.TrimSpace(c.GivenName() + " " + c.FamilyName())
		if name == "" {
			name = c.Name()
		}
		a := outAuthorship{AuthorPosition: "middle", RawAuthorName: nullable(name)}
		if i == 0 {
			a.AuthorPosition = "first"
		} else if i == len(contributors)-1 {
			a.AuthorPosition = "last"
		}
		a.Author.DisplayName = nullable(name)
		if c.Type == "Person" {
			a.Author.ORCID = nullable(utils.NormalizeORCID(c.ID()))
		}
		for _, v := range c.Affiliations() {
			a.Institutions = append(a.Institutions, outInstitution{
				DisplayName: nullable(v.Name),
				ROR:         nullable(utils.NormalizeROR(v.Identifier)),
			})
			if v.Name != "" {
				a.RawAffiliationStrings = append(a.RawAffiliationStrings, v.Name)
			}
		}
		list = append(list, a)
	}
	return list
}

func addLocations(work *outWork, data commonmeta.Data) {
	var pdfURL string
	for _, f := range data.Files {
		if f.MimeType == "application/pdf" && f.URL != "" {
			pdfURL = f.URL
			break
		}
	}
	license := SPDXToOALicenses[strings.ToUpper(data.License.ID)]
	work.PrimaryLocation = outLocation{
		LandingPageURL: nullable(data.URL),
		PDFURL:         nullable(pdfURL),
		License:        nullable(license),
	}
	if pdfURL != "" || license != "" {
		work.BestOALocation = &outOALocation{
			LandingPageURL: nullable(data.URL),
			PDFURL:         nullable(pdfURL),
			License:        nullable(license),
		}
	}
	if data.Container.Title == "" {
		return
	}
	source := &outSource{
		DisplayName:          data.Container.Title,
		Type:                 CMToOAContainerTypes[data.Container.Type],
		HostOrganizationName: nullable(data.Publisher.Name),
	}
	if source.Type == "" {
		source.Type = "other"
	}
	var issns []string
	for _, i := range data.Container.Identifiers {
		if i.IdentifierType == "ISSN" {
			issns = append(issns, i.Identifier)
		}
	}
	if len(issns) > 0 {
		source.ISSNL = &issns[0]
		source.ISSN = &issns
	}
	work.PrimaryLocation.Source = source
}

func addTopics(work *outWork, subjects []commonmeta.Subject) {
	var subfield *outTopic
	for _, s := range subjects {
		topic := outTopic{ID: s.ID, DisplayName: s.Subject}
		if strings.HasPrefix(s.ID, "https://openalex.org/T") {
			work.Topics = append(work.Topics, topic)
		} else if subfield == nil && strings.HasPrefix(s.ID, "https://openalex.org/subfields/") {
			subfield = &topic
		}
	}
	if len(work.Topics) > 0 {
		primary := work.Topics[0]
		primary.Subfield = subfield
		work.PrimaryTopic = &primary
	}
}

func addFunding(work *outWork, references []commonmeta.FundingReference) {
	var names []string
	for _, f := range references {
		if f.GrantNumber != "" {
			work.Awards = append(work.Awards, outAward{
				FunderAwardID:     f.GrantNumber,
				DisplayName:       nullable(f.GrantTitle),
				FunderDisplayName: nullable(f.FunderName),
			})
		}
		// a funder can have several awards
		if f.FunderName == "" || slices.Contains(names, f.FunderName) {
			continue
		}
		names = append(names, f.FunderName)
		work.Funders = append(work.Funders, outInstitution{
			DisplayName: nullable(f.FunderName),
			ROR:         nullable(utils.NormalizeROR(f.FunderID)),
		})
	}
}

// identifier returns the first identifier of the given type.
func identifier(data commonmeta.Data, type_ string) string {
	for _, i := range data.Identifiers {
		if i.Identifier != "" && strings.EqualFold(i.IdentifierType, type_) {
			return i.Identifier
		}
	}
	return ""
}

// openAlexURL returns an OpenAlex ID as URL, or an empty string for other IDs.
func openAlexURL(id string) string {
	if v, ok := utils.ValidateOpenalex(id); ok {
		return "https://openalex.org/" + v
	}
	return ""
}

// lastSegment returns the part of a URL after the last slash.
func lastSegment(s string) string {
	s = strings.TrimSuffix(s, "/")
	return s[strings.LastIndex(s, "/")+1:]
}

// nullable returns nil for an empty string, which is written as null.
func nullable(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
