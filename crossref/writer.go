package crossref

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

// CMToCRMappings maps Commonmeta types to Crossref types. Types that are not
// included are other in Crossref.
var CMToCRMappings = map[string]string{
	"Blog":               "journal",
	"BlogPost":           "posted-content",
	"Book":               "book",
	"BookChapter":        "book-chapter",
	"BookSeries":         "book-series",
	"Component":          "component",
	"Dataset":            "dataset",
	"Dissertation":       "dissertation",
	"Grant":              "grant",
	"Journal":            "journal",
	"JournalArticle":     "journal-article",
	"JournalIssue":       "journal-issue",
	"JournalVolume":      "journal-volume",
	"PeerReview":         "peer-review",
	"Poster":             "posted-content",
	"Preprint":           "posted-content",
	"Presentation":       "posted-content",
	"Proceedings":        "proceedings",
	"ProceedingsArticle": "proceedings-article",
	"ProceedingsSeries":  "proceedings-series",
	"Report":             "report",
	"ReportComponent":    "report-component",
	"ReportSeries":       "report-series",
	"Standard":           "standard",
}

// The response of the Crossref API.
type response[T any] struct {
	Status         string `json:"status"`
	MessageType    string `json:"message-type"`
	MessageVersion string `json:"message-version"`
	Message        T      `json:"message"`
}

type outList struct {
	TotalResults int       `json:"total-results"`
	Items        []outWork `json:"items"`
}

type outWork struct {
	DOI            string         `json:"DOI,omitempty"`
	Type           string         `json:"type"`
	Subtype        string         `json:"subtype,omitempty"`
	Title          []string       `json:"title,omitempty"`
	Subtitle       []string       `json:"subtitle,omitempty"`
	Author         []outAuthor    `json:"author,omitempty"`
	Editor         []outAuthor    `json:"editor,omitempty"`
	Publisher      string         `json:"publisher,omitempty"`
	ContainerTitle []string       `json:"container-title,omitempty"`
	GroupTitle     string         `json:"group-title,omitempty"`
	Volume         string         `json:"volume,omitempty"`
	Issue          string         `json:"issue,omitempty"`
	Page           string         `json:"page,omitempty"`
	ISSN           []string       `json:"ISSN,omitempty"`
	Abstract       string         `json:"abstract,omitempty"`
	Language       string         `json:"language,omitempty"`
	Subject        []string       `json:"subject,omitempty"`
	License        []outLicense   `json:"license,omitempty"`
	Funder         []outFunder    `json:"funder,omitempty"`
	Reference      []outReference `json:"reference,omitempty"`
	Posted         *outDate       `json:"posted,omitempty"`
	Issued         *outDate       `json:"issued,omitempty"`
	Version        *outVersion    `json:"version,omitempty"`
	URL            string         `json:"URL,omitempty"`
	Resource       *outResource   `json:"resource,omitempty"`
	Link           []outLink      `json:"link,omitempty"`
}

type outAuthor struct {
	Sequence           string           `json:"sequence"`
	ORCID              string           `json:"ORCID,omitempty"`
	AuthenticatedORCID *bool            `json:"authenticated-orcid,omitempty"`
	Given              string           `json:"given,omitempty"`
	Family             string           `json:"family,omitempty"`
	Name               string           `json:"name,omitempty"`
	Affiliation        []outAffiliation `json:"affiliation,omitempty"`
}

type outAffiliation struct {
	Name string  `json:"name,omitempty"`
	ID   []outID `json:"id,omitempty"`
}

type outID struct {
	ID         string `json:"id"`
	Type       string `json:"id-type"`
	AssertedBy string `json:"asserted-by"`
}

type outLicense struct {
	URL            string `json:"URL"`
	ContentVersion string `json:"content-version"`
}

type outFunder struct {
	DOI   string   `json:"DOI,omitempty"`
	Name  string   `json:"name"`
	Award []string `json:"award,omitempty"`
	ID    []outID  `json:"id,omitempty"`
}

type outReference struct {
	Key          string `json:"key"`
	DOI          string `json:"DOI,omitempty"`
	AssertedBy   string `json:"doi-asserted-by,omitempty"`
	Unstructured string `json:"unstructured,omitempty"`
}

type outDate struct {
	Parts [][]int `json:"date-parts"`
}

type outVersion struct {
	Version string `json:"version"`
}

type outResource struct {
	Primary struct {
		URL string `json:"URL"`
	} `json:"primary"`
}

type outLink struct {
	URL         string `json:"URL"`
	ContentType string `json:"content-type"`
}

// Write writes a work in the JSON format of the Crossref REST API. Use the
// crossrefxml package to register metadata with Crossref.
func Write(data commonmeta.Data) ([]byte, error) {
	return encode(response[outWork]{"ok", "work", "1.0.0", convert(data)})
}

// WriteAll writes a list of works in the JSON format of the Crossref REST API.
func WriteAll(list []commonmeta.Data) ([]byte, error) {
	items := make([]outWork, len(list))
	for i, data := range list {
		items[i] = convert(data)
	}
	return encode(response[outList]{"ok", "work-list", "1.0.0", outList{len(items), items}})
}

func encode(v any) ([]byte, error) {
	output, err := json.Marshal(v)
	if err != nil {
		return nil, fmt.Errorf("writing crossref: %w", err)
	}
	return output, nil
}

func convert(data commonmeta.Data) outWork {
	doi, _ := doiutils.ValidateDOI(data.ID) // empty if the work has no DOI
	w := outWork{
		DOI:       doi,
		Type:      CMToCRMappings[data.Type],
		Subtype:   data.AdditionalType,
		Publisher: data.Publisher.Name,
		Volume:    data.Container.Volume,
		Issue:     data.Container.Issue,
		Page:      data.Container.FirstPage,
		Language:  data.Language,
		Issued:    dateParts(data.DatePublished),
		URL:       doiutils.NormalizeDOI(doi),
	}
	if w.Type == "" {
		w.Type = "other"
	}
	switch data.Type {
	case "BlogPost":
		w.Subtype = "blog"
	case "Poster":
		w.Subtype = "poster"
	case "Presentation":
		w.Subtype = "other"
	}
	if data.Title != "" {
		w.Title = []string{data.Title}
	}
	for _, t := range data.AdditionalTitles {
		if t.Type == "Subtitle" {
			w.Subtitle = append(w.Subtitle, t.Title)
		} else {
			w.Title = append(w.Title, t.Title)
		}
	}
	for _, c := range data.Contributors {
		if slices.Contains(c.Roles, "Editor") {
			w.Editor = append(w.Editor, author(c, len(w.Editor)))
		} else {
			w.Author = append(w.Author, author(c, len(w.Author)))
		}
	}
	// posted content has no container
	if w.Type == "posted-content" {
		w.GroupTitle = data.Container.Title
		w.Posted = w.Issued
	} else if data.Container.Title != "" {
		w.ContainerTitle = []string{data.Container.Title}
	}
	if w.Page != "" && data.Container.LastPage != "" {
		w.Page += "-" + data.Container.LastPage
	}
	if issn := data.Container.Identifier("ISSN"); issn != "" {
		w.ISSN = []string{issn}
	}
	if data.Description != "" {
		w.Abstract = "<jats:p>" + ampersands.Replace(data.Description) + "</jats:p>"
	}
	for _, s := range data.Subjects {
		w.Subject = append(w.Subject, s.Subject)
	}
	if data.License.URL != "" {
		w.License = []outLicense{{data.License.URL, "vor"}, {data.License.URL, "tdm"}}
	}
	w.Funder = funders(data.FundingReferences)
	for _, r := range data.References {
		ref := outReference{Key: r.Key, Unstructured: r.Reference}
		if ref.DOI, _ = doiutils.ValidateDOI(r.ID); ref.DOI != "" {
			ref.AssertedBy = strings.ToLower(r.AssertedBy)
		} else if ref.Unstructured == "" {
			ref.Unstructured = r.ID // a URL
		}
		w.Reference = append(w.Reference, ref)
	}
	if data.Version != "" {
		w.Version = &outVersion{data.Version}
	}
	if data.URL != "" {
		w.Resource = &outResource{}
		w.Resource.Primary.URL = data.URL
	}
	for _, f := range data.Files {
		w.Link = append(w.Link, outLink{f.URL, f.MimeType})
	}
	return w
}

// ampersands escapes ampersands in text that has markup and escaped angle
// brackets.
var ampersands = strings.NewReplacer("&lt;", "&lt;", "&gt;", "&gt;", "&amp;", "&amp;", "&", "&amp;")

func author(c commonmeta.Contributor, position int) outAuthor {
	a := outAuthor{Sequence: "additional", Given: c.GivenName(), Family: c.FamilyName()}
	if position == 0 {
		a.Sequence = "first"
	}
	if a.Given == "" && a.Family == "" {
		a.Name = c.Name()
	}
	if c.Person == nil {
		return a
	}
	if c.Person.ID != "" {
		a.ORCID = c.Person.ID
		authenticated := c.Person.AssertedBy == "Author"
		a.AuthenticatedORCID = &authenticated
	}
	for _, v := range c.Person.Affiliations {
		affiliation := outAffiliation{Name: v.Name}
		if v.Identifier != "" {
			affiliation.ID = []outID{{v.Identifier, v.IdentifierType, strings.ToLower(v.AssertedBy)}}
		}
		a.Affiliation = append(a.Affiliation, affiliation)
	}
	return a
}

// funders returns the funders, each with all of its awards.
func funders(list []commonmeta.FundingReference) []outFunder {
	type key struct{ id, name string }
	var out []outFunder
	index := make(map[key]int)
	for _, f := range list {
		k := key{f.FunderID, f.FunderName}
		i, ok := index[k]
		if !ok {
			funder := outFunder{Name: f.FunderName}
			if ror := utils.NormalizeROR(f.FunderID); ror != "" {
				funder.ID = []outID{{ror, "ROR", "publisher"}}
			} else {
				funder.DOI, _ = doiutils.ValidateDOI(f.FunderID)
			}
			i = len(out)
			index[k] = i
			out = append(out, funder)
		}
		if f.GrantNumber != "" {
			out[i].Award = append(out[i].Award, f.GrantNumber)
		}
	}
	return out
}

// dateParts returns the year, month and day of an ISO 8601 date, or nil if it
// is not valid.
func dateParts(date string) *outDate {
	date, _, _ = strings.Cut(date, "T")
	if date == "" {
		return nil
	}
	var parts []int
	for part := range strings.SplitSeq(date, "-") {
		n, err := strconv.Atoi(part)
		if err != nil {
			return nil
		}
		parts = append(parts, n)
	}
	return &outDate{[][]int{parts}}
}
