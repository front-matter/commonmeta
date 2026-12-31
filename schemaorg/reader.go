package schemaorg

import (
	"cmp"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/front-matter/commonmeta/commonmeta"
	"github.com/front-matter/commonmeta/crossref"
	"github.com/front-matter/commonmeta/datacite"
	"github.com/front-matter/commonmeta/dateutils"
	"github.com/front-matter/commonmeta/doiutils"
	"github.com/front-matter/commonmeta/jsonutils"
	"github.com/front-matter/commonmeta/utils"
	"github.com/samber/lo"
)

// Schemaorg represents the Schema.org metadata.
type Schemaorg struct {
	Context               string        `json:"@context"`
	ID                    string        `json:"@id"`
	Type                  string        `json:"@type"`
	AdditionalType        string        `json:"additionalType,omitempty"`
	Author                []Contributor `json:"author,omitempty"`
	Citation              []Citation    `json:"citation,omitempty"`
	CodeRepository        string        `json:"codeRepository,omitempty"`
	ContentURL            []string      `json:"contentUrl,omitempty"`
	Contributor           []Contributor `json:"contributor,omitempty"`
	Creator               []Contributor `json:"creator,omitempty"`
	DateCreated           string        `json:"dateCreated,omitempty"`
	DatePublished         string        `json:"datePublished,omitempty"`
	DateModified          string        `json:"dateModified,omitempty"`
	Description           string        `json:"description,omitempty"`
	Distribution          []MediaObject `json:"distribution,omitempty"`
	Editor                []Editor      `json:"editor,omitempty"`
	Encoding              []MediaObject `json:"encoding,omitempty"`
	Headline              string        `json:"headline,omitempty"`
	Identifier            []string      `json:"identifier,omitempty"`
	IncludedInDataCatalog DataCatalog   `json:"includedInDataCatalog,omitempty"`
	InLanguage            string        `json:"inLanguage,omitempty"`
	Keywords              string        `json:"keywords,omitempty"`
	License               string        `json:"license,omitempty"`
	Name                  string        `json:"name,omitempty"`
	PageStart             string        `json:"pageStart,omitempty"`
	PageEnd               string        `json:"pageEnd,omitempty"`
	Periodical            Periodical    `json:"periodical,omitempty"`
	Provider              Provider      `json:"provider,omitempty"`
	Publisher             Publisher     `json:"publisher,omitempty"`
	URL                   string        `json:"url,omitempty"`
	Version               string        `json:"version,omitempty"`
}

// Content represents the Schemaorg metadata returned from Schemaorg sources. The type is more
// flexible than the Schemaorg type, allowing for different formats of some metadata.
// Identifier can be string or []string.
type Content struct {
	Schemaorg
	Author       jsontext.Value `json:"author,omitempty"`
	Citation     jsontext.Value `json:"citation,omitempty"`
	Creator      jsontext.Value `json:"creator,omitempty"`
	Contributor  jsontext.Value `json:"contributor,omitempty"`
	Distribution mediaObjects   `json:"distribution,omitempty"`
	Editor       jsontext.Value `json:"editor,omitempty"`
	Encoding     mediaObjects   `json:"encoding,omitempty"`
	Identifier   jsontext.Value `json:"identifier,omitempty"`
	Image        jsontext.Value `json:"image,omitempty"`
	InLanguage   language       `json:"inLanguage,omitempty"`
	IsPartOf     jsontext.Value `json:"isPartOf,omitempty"`
	Keywords     jsontext.Value `json:"keywords,omitempty"`
	Version      interface{}    `json:"version,omitempty"`
}

// mediaObjects are files, given as a list or as a single MediaObject.
type mediaObjects []MediaObject

// UnmarshalJSON implements json.Unmarshaler.
func (m *mediaObjects) UnmarshalJSON(b []byte) error {
	*m = decodeList[MediaObject](b)
	return nil
}

// language is a language code, given as text or as Language object with the
// code as alternateName.
type language string

// UnmarshalJSON implements json.Unmarshaler.
func (l *language) UnmarshalJSON(b []byte) error {
	var code string
	if err := json.Unmarshal(b, &code, jsonutils.External); err == nil {
		*l = language(code)
		return nil
	}
	for _, v := range decodeList[struct {
		AlternateName string `json:"alternateName"`
		Name          string `json:"name"`
	}](b) {
		*l = language(cmp.Or(v.AlternateName, utils.GetLanguage(v.Name, "iso639-1")))
		return nil
	}
	return nil
}

// Citation represents a citation or reference to another creative work, such as another publication, web page, scholarly article, etc.
type Citation struct {
	ID   string `json:"@id,omitempty"`
	Type string `json:"@type,omitempty"`
	Name string `json:"name,omitempty"`
}

// CreativeWork represents the container of a work, e.g. a blog or periodical.
type CreativeWork struct {
	ID       string   `json:"@id,omitempty"`
	Type     string   `json:"@type,omitempty"`
	Name     string   `json:"name,omitempty"`
	ISSN     string   `json:"issn,omitempty"`
	Provider Provider `json:"provider,omitempty"`
}

// Coderepository
type CodeRepository struct {
}

// Contributor represents the author, creator or contributor of this CreativeWork.
type Contributor struct {
	ID          string       `json:"@id,omitempty"`
	Type        string       `json:"@type,omitempty"`
	GivenName   string       `json:"givenName,omitempty"`
	FamilyName  string       `json:"familyName"`
	Name        string       `json:"name,omitempty"`
	Affiliation Organization `json:"affiliation,omitempty"`
}

// Datacatalog represents a collection of datasets.
type DataCatalog struct {
	ID   string `json:"@id,omitempty"`
	Type string `json:"@type,omitempty"`
	Name string `json:"name,omitempty"`
}

type Editor struct {
	ID          string       `json:"@id,omitempty"`
	Type        string       `json:"@type,omitempty"`
	GivenName   string       `json:"givenName,omitempty"`
	FamilyName  string       `json:"familyName"`
	Name        string       `json:"name,omitempty"`
	Affiliation Organization `json:"affiliation,omitempty"`
}

// MediaObject represents a media object, such as an image, video, audio, or text object
// embedded in a web page or a downloadable dataset i.e. DataDownload.
type MediaObject struct {
	Type           string `json:"@type"`
	ContentURL     string `json:"contentUrl"`
	EncodingFormat string `json:"encodingFormat,omitempty"`
	Name           string `json:"name,omitempty"`
	SHA256         string `json:"sha256,omitempty"`
	Size           string `json:"size,omitempty"`
}

// Organization represents an organization such as a school, NGO, corporation, club, etc.
type Organization struct {
	ID     string `json:"@id,omitempty"`
	SameAs string `json:"sameAs,omitempty"`
	Name   string `json:"name"`
}

// Periodical represents a publication in any medium issued in successive parts bearing numerical or chronological designations and intended to continue indefinitely, such as a magazine, scholarly journal, or newspaper.
type Periodical struct {
	ID   string `json:"@id,omitempty"`
	Type string `json:"@type"`
	Name string `json:"name,omitempty"`
	ISSN string `json:"issn,omitempty"`
}

// Person represents a person (alive, dead, undead, or fictional).
type Person struct {
	ID         string `json:"@id,omitempty"`
	GivenName  string `json:"givenName,omitempty"`
	FamilyName string `json:"familyName"`
}

// Provider represents the provider of the metadata.
type Provider struct {
	Type string `json:"@type"`
	Name string `json:"name"`
}

// Publisher represents the publisher of the metadata.
type Publisher struct {
	Type string `json:"@type"`
	Name string `json:"name"`
}

// SOToCMMappings maps Schema.org types to Commonmeta types.
var SOToCMMappings = map[string]string{
	"Article":            "Preprint",
	"BlogPosting":        "BlogPost",
	"Book":               "Book",
	"BookChapter":        "BookChapter",
	"CreativeWork":       "Other",
	"Dataset":            "Dataset",
	"DigitalDocument":    "Document",
	"Dissertation":       "Dissertation",
	"Instrument":         "Instrument",
	"NewsArticle":        "Preprint",
	"Legislation":        "LegalDocument",
	"Report":             "Report",
	"ScholarlyArticle":   "JournalArticle",
	"SoftwareSourceCode": "Software",
}

// Fetch fetches Schemaorg metadata for a given URL and returns Commonmeta metadata.
func Fetch(url string, match bool) (commonmeta.Data, error) {
	var data commonmeta.Data

	content, err := Get(url)
	if err != nil {
		return data, err
	}
	// if url represents (Crossref or DataCite) DOI, fetch metadata from Crossref or DataCite API
	if content.Provider.Name == "Crossref" {
		data, err = crossref.Fetch(content.ID, match)
	} else if content.Provider.Name == "DataCite" {
		data, err = datacite.Fetch(content.ID, match)
	} else {
		data, err = Read(content)
	}
	return data, err
}

// Get gets Schemaorg metadata for a given URL
func Get(url string) (Content, error) {
	var content Content
	var err error

	client := &http.Client{
		Timeout: time.Second * 10,
	}
	resp, err := client.Get(url)
	if err != nil {
		return content, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return content, fmt.Errorf("HTTP status code: %d", resp.StatusCode)
	}

	// Load the HTML document
	doc, err := goquery.NewDocumentFromReader(resp.Body)
	if err != nil {
		return content, err
	}

	// Find the Schema.org JSON-LD script
	jsonLD := doc.FindMatcher(goquery.Single("script[type='application/ld+json']"))
	if len(jsonLD.Nodes) > 0 {
		// use what can be read, the rest comes from the meta tags of the page
		_ = json.Unmarshal([]byte(jsonLD.Text()), &content, jsonutils.Partial)
	}

	// Find ID
	if content.ID == "" {
		var ids []*goquery.Selection
		ids = append(ids, doc.FindMatcher(goquery.Single("meta[name='citation_doi']")))
		ids = append(ids, doc.FindMatcher(goquery.Single("meta[name='dc.identifier']")))
		ids = append(ids, doc.FindMatcher(goquery.Single("meta[name='DC.identifier']")))
		ids = append(ids, doc.FindMatcher(goquery.Single("meta[name='bepress_citation_doi']")))
		ids = lo.Compact(ids)
		if len(ids) > 0 {
			content.ID, _ = ids[0].Attr("content")
		}
	}

	// if id represents a DOI, get metadata from Crossref or DataCite
	doi, ok := doiutils.ValidateDOI(content.ID)
	if ok {
		ra, ok := doiutils.GetDOIRA(doi)
		if ok {
			if ra == "Crossref" {
				content.Provider = Provider{
					Type: "Organization",
					Name: "Crossref",
				}
				return content, nil
			} else if ra == "DataCite" {
				content.Provider = Provider{
					Type: "Organization",
					Name: "DataCite",
				}
				return content, nil
			}
		}
	}

	if content.Type == "" {
		var types []*goquery.Selection
		types = append(types, doc.FindMatcher(goquery.Single("meta[property='og:type']")))
		types = append(types, doc.FindMatcher(goquery.Single("meta[name='dc.type']")))
		types = append(types, doc.FindMatcher(goquery.Single("meta[name='DC.type']")))
		types = lo.Compact(types)
		if len(types) > 0 {
			content.Type, _ = types[0].Attr("content")
		}
	}

	// Find name
	if content.Name == "" {
		var names []*goquery.Selection
		names = append(names, doc.FindMatcher(goquery.Single("meta[name='citation_title']")))
		names = append(names, doc.FindMatcher(goquery.Single("meta[name='dc.title']")))
		names = append(names, doc.FindMatcher(goquery.Single("meta[name='DC.title']")))
		names = append(names, doc.FindMatcher(goquery.Single("meta[property='og:title']")))
		names = append(names, doc.FindMatcher(goquery.Single("meta[name='twitter:title']")))
		if len(names) > 0 {
			content.Name = lo.Compact(names)[0].Text()
		}
	}

	// Find description// 	// Find description
	if len(content.Description) == 0 {
		var descriptions []*goquery.Selection
		descriptions = append(descriptions, doc.FindMatcher(goquery.Single("meta[name='citation_abstract']")))
		descriptions = append(descriptions, doc.FindMatcher(goquery.Single("meta[name='dc.description']")))
		descriptions = append(descriptions, doc.FindMatcher(goquery.Single("meta[property='og:description']")))
		descriptions = append(descriptions, doc.FindMatcher(goquery.Single("meta[name='twitter:description']")))
		if len(descriptions) == 0 {
			content.Description = lo.Compact(descriptions)[0].Text()
		}
	}

	// Find date published
	if content.DatePublished == "" {
		var datePublished []*goquery.Selection
		datePublished = append(datePublished, doc.FindMatcher(goquery.Single("meta[name='citation_publication_date']")))
		datePublished = append(datePublished, doc.FindMatcher(goquery.Single("meta[name='citation_date']")))
		datePublished = append(datePublished, doc.FindMatcher(goquery.Single("meta[name='dc.date']")))
		datePublished = append(datePublished, doc.FindMatcher(goquery.Single("meta[property='article:published_time']")))
		datePublished = lo.Compact(datePublished)
		if len(datePublished) == 0 {
			dp, _ := datePublished[0].Attr("content")
			content.DatePublished = dateutils.StripMilliseconds(dp)
		}
	}

	// Find date modified
	if content.DateModified == "" {
		var dateModified []*goquery.Selection
		dateModified = append(dateModified, doc.FindMatcher(goquery.Single("meta[name='og:updated_time']")))
		dateModified = append(dateModified, doc.FindMatcher(goquery.Single("meta[name='article:modified_time']")))
		dateModified = lo.Compact(dateModified)
		if len(dateModified) == 0 {
			dm, _ := dateModified[0].Attr("content")
			content.DateModified = dateutils.StripMilliseconds(dm)
		}
	}

	// 	Find language
	if content.InLanguage == "" {
		content.InLanguage = language(doc.FindMatcher(goquery.Single("html")).AttrOr("lang", ""))
	}

	// 	Find license
	if content.License == "" {
		license := doc.FindMatcher(goquery.Single("link[rel='license']"))
		if len(license.Nodes) > 0 {
			content.License = license.AttrOr("href", "")
		}
	}

	// author and creator are synonyms
	if len(content.Author) == 0 && len(content.Creator) > 0 {
		content.Author = content.Creator
	}
	return content, err
}

// Load loads the metadata for a single work from a JSON file, or from the
// JSON-LD embedded in an HTML file.
func Load(filename string, match bool) (commonmeta.Data, error) {
	var data commonmeta.Data
	var content Content

	extension := path.Ext(filename)
	if !slices.Contains([]string{".json", ".html", ".htm"}, extension) {
		return data, errors.New("invalid file extension")
	}
	file, err := os.Open(filename)
	if err != nil {
		return data, errors.New("error reading file")
	}
	defer file.Close()

	if extension == ".json" {
		err = json.UnmarshalRead(file, &content, jsonutils.External)
	} else {
		content, err = readHTML(file)
	}
	if err != nil {
		return data, err
	}
	data, err = Read(content)
	if err != nil {
		return data, err
	}
	return data, nil
}

// LoadAll loads the metadata for a list of works from a JSON file.
func LoadAll(filename string) ([]commonmeta.Data, error) {
	if path.Ext(filename) != ".json" {
		return nil, errors.New("invalid file extension")
	}
	b, err := os.ReadFile(filename)
	if err != nil {
		return nil, fmt.Errorf("reading schemaorg file: %w", err)
	}
	var list []Content
	if err := json.Unmarshal(b, &list, jsonutils.External); err != nil {
		return nil, fmt.Errorf("parsing schemaorg: %w", err)
	}
	data := make([]commonmeta.Data, len(list))
	for i, content := range list {
		if data[i], err = Read(content); err != nil {
			return nil, fmt.Errorf("reading schemaorg item %d: %w", i, err)
		}
	}
	return data, nil
}

// readHTML reads the first Schema.org JSON-LD script in an HTML document.
func readHTML(r io.Reader) (Content, error) {
	var content Content
	doc, err := goquery.NewDocumentFromReader(r)
	if err != nil {
		return content, fmt.Errorf("parsing html: %w", err)
	}
	jsonLD := doc.FindMatcher(goquery.Single("script[type='application/ld+json']"))
	if jsonLD.Length() == 0 {
		return content, errors.New("no JSON-LD found in html")
	}
	if err := json.Unmarshal([]byte(jsonLD.Text()), &content, jsonutils.External); err != nil {
		return content, fmt.Errorf("parsing JSON-LD: %w", err)
	}
	return content, nil
}

// decodeList decodes a Schema.org property that is a single value or a list.
// Values of another type are left out.
func decodeList[T any](raw jsontext.Value) []T {
	var items []jsontext.Value
	if err := json.Unmarshal(raw, &items, jsonutils.External); err != nil {
		items = []jsontext.Value{raw}
	}
	var list []T
	for _, item := range items {
		var v T
		if err := json.Unmarshal(item, &v, jsonutils.External); err == nil {
			list = append(list, v)
		}
	}
	return list
}

// Read reads Schema.org metadata and converts it to commonmeta.
func Read(content Content) (commonmeta.Data, error) {
	var data commonmeta.Data

	data.ID = utils.NormalizeID(content.ID)
	data.Type = SOToCMMappings[content.Type]
	if data.Type == "" {
		data.Type = "WebPage"
	}
	data.AdditionalType = content.AdditionalType

	if containers := decodeList[CreativeWork](content.IsPartOf); len(containers) > 0 {
		container := containers[0]
		data.Container = commonmeta.Container{
			Type:     commonmeta.ContainerTypes[data.Type],
			Title:    container.Name,
			Platform: container.Provider.Name,
		}
		if container.ISSN != "" {
			data.Container.Identifiers = commonmeta.ContainerIdentifiers(container.ISSN, "ISSN")
		}
	}

	var contributor Contributor
	var contributors []Contributor
	err := json.Unmarshal(content.Author, &contributor, jsonutils.External)
	if err != nil {
		err = json.Unmarshal(content.Author, &contributors, jsonutils.Partial)
		if err != nil && len(content.Author) > 0 {
			log.Println("reading schemaorg:", err)
		}
	}
	if len(contributors) == 0 {
		contributors = append(contributors, contributor)
	}
	for _, v := range contributors {
		if v.Name != "" || v.GivenName != "" || v.FamilyName != "" {
			contributor := GetContributor(v)
			containsID := slices.ContainsFunc(data.Contributors, func(e commonmeta.Contributor) bool {
				return e.ID() != "" && e.ID() == contributor.ID()
			})
			if !containsID {
				data.Contributors = append(data.Contributors, contributor)
			}
		}
	}

	if content.DatePublished != "" {
		data.DatePublished = content.DatePublished
	}
	if content.DateModified != "" {
		data.DateUpdated = content.DateModified
	}
	if content.DateCreated != "" {
		data.Dates.Created = content.DateCreated
	}

	if len(content.Description) > 0 {
		data.AddDescription(utils.Sanitize(content.Description), "Abstract", "")
	}

	var identifier string
	var identifiers []string
	err = json.Unmarshal(content.Identifier, &identifier, jsonutils.External)
	if err != nil {
		err = json.Unmarshal(content.Identifier, &identifiers, jsonutils.Partial)
		if err != nil && len(content.Identifier) > 0 {
			log.Println("reading schemaorg:", err)
		}
	}
	if identifier != "" {
		identifiers = append(identifiers, identifier)
	}
	if len(identifiers) > 0 {
		for _, id := range identifiers {
			if id != data.ID {
				identifier, identifierType := utils.ValidateID(id)
				if identifierType == "DOI" {
					identifier = doiutils.NormalizeDOI(identifier)
				}
				data.Identifiers = append(data.Identifiers, commonmeta.NewIdentifier(identifier, identifierType))
			}
		}
	}

	// image is a URL or an ImageObject
	if urls := decodeList[string](content.Image); len(urls) > 0 {
		data.Image = urls[0]
	} else if images := decodeList[struct {
		URL        string `json:"url"`
		ContentURL string `json:"contentUrl"`
	}](content.Image); len(images) > 0 {
		data.Image = cmp.Or(images[0].URL, images[0].ContentURL)
	}

	for _, citation := range decodeList[Citation](content.Citation) {
		id := utils.NormalizeID(citation.ID)
		if id == "" && citation.Name == "" {
			continue
		}
		data.References = append(data.References, commonmeta.Reference{
			Key:       fmt.Sprintf("ref%d", len(data.References)+1),
			ID:        id,
			Type:      SOToCMMappings[citation.Type],
			Reference: utils.Sanitize(citation.Name),
		})
	}

	data.Language = string(content.InLanguage)

	if content.License != "" {
		licenseURL, ok := utils.NormalizeCCUrl(content.License)
		if ok {
			licenseID := utils.URLToSPDX(licenseURL)
			data.License = commonmeta.License{
				ID:  licenseID,
				URL: licenseURL,
			}
		}
	}

	doi, ok := doiutils.ValidateDOI(data.ID)
	if ok {
		if content.Provider.Name == "Crossref" || content.Provider.Name == "DataCite" {
			data.Provider = content.Provider.Name
		} else {
			data.Provider, _ = doiutils.GetDOIRA(doi)
		}
	}

	if content.Publisher.Name != "" {
		data.Publisher = commonmeta.Organization{
			Name: content.Publisher.Name,
		}
	}

	var keyword string
	var keywords []string
	err = json.Unmarshal(content.Keywords, &keyword, jsonutils.External)
	if err != nil {
		_ = json.Unmarshal(content.Keywords, &keywords, jsonutils.External)
	}
	if keyword != "" {
		keywords = strings.Split(keyword, ",")
	}
	if len(keywords) > 0 {
		for _, subject := range keywords {
			data.Subjects = append(data.Subjects, commonmeta.Subject{
				Subject: subject,
			})
		}
	}

	if content.Name != "" {
		data.AddTitle(content.Name, "", "")
	} else if content.Headline != "" {
		data.AddTitle(content.Headline, "", "")
	}

	data.URL, _ = utils.NormalizeURL(content.URL, true, false)

	// version can be a string or a number
	if content.Version != nil {
		switch v := content.Version.(type) {
		case string:
			data.Version = v
		case float64:
			data.Version = fmt.Sprintf("%v", v)
		}
	}

	return data, nil
}

// GetContributor converts Schemaorg contributor metadata into the Commonmeta format
func GetContributor(v Contributor) commonmeta.Contributor {
	var t string
	if v.Type != "" {
		t = v.Type
	}
	var id string
	if v.ID != "" {
		id = utils.NormalizeORCID(v.ID)
		if id != "" {
			t = "Person"
		} else {
			id = utils.NormalizeROR(v.ID)
			t = "Organization"
		}
	}
	name := v.Name
	givenName := v.GivenName
	familyName := v.FamilyName
	if t == "" && (v.GivenName != "" || v.FamilyName != "") {
		t = "Person"
	} else if t == "" {
		t = "Organization"
	}
	if t == "Person" && name != "" {
		// split name for type Person into given/family name if not already provided
		names := strings.Split(name, ",")
		l := len(names)
		if l == 2 {
			givenName = strings.TrimSpace(names[1])
			familyName = names[0]
		} else if l == 1 {
			names = strings.Split(name, " ")
			l = len(names)
			givenName = names[0]
			if l > 1 {
				familyName = strings.Join(names[1:l], " ")
			}
		}
		name = ""
	}

	var affiliations []commonmeta.Affiliation
	if v.Affiliation.Name != "" {
		id := utils.NormalizeROR(v.Affiliation.ID)
		if id == "" {
			id = utils.NormalizeROR(v.Affiliation.SameAs)
		}
		af := commonmeta.NewAffiliation(id, v.Affiliation.Name, "")
		affiliations = append(affiliations, af)
	}

	var roles []string
	if slices.Contains(commonmeta.ContributorRoles, v.Type) {
		roles = append(roles, v.Type)
	} else {
		roles = append(roles, "Author")
	}

	return commonmeta.NewContributor(t, id, givenName, familyName, name, affiliations, roles...)
}
