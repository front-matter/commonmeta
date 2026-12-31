// Package datacite provides function to convert DataCite metadata to/from the commonmeta metadata format.
package datacite

import (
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
	"strconv"
	"strings"
	"time"

	"github.com/front-matter/commonmeta/commonmeta"
	"github.com/front-matter/commonmeta/dateutils"
	"github.com/front-matter/commonmeta/doiutils"
	"github.com/front-matter/commonmeta/ioutils"
	"github.com/front-matter/commonmeta/jsonutils"
	"github.com/front-matter/commonmeta/ror"

	"github.com/front-matter/commonmeta/utils"
)

// Datacite represents the DataCite metadata.
type Datacite struct {
	DOI                  string                `json:"doi"`
	Identifiers          []Identifier          `json:"identifiers,omitempty"`
	AlternateIdentifiers []AlternateIdentifier `json:"alternateIdentifiers,omitempty"`
	Creators             []Contributor         `json:"creators"`
	Publisher            Publisher             `json:"publisher"`
	Container            Container             `json:"container,omitempty"`
	PublicationYear      int                   `json:"publicationYear"`
	Titles               []Title               `json:"titles"`
	URL                  string                `json:"url"`
	Subjects             []Subject             `json:"subjects,omitempty"`
	Contributors         []Contributor         `json:"contributors,omitempty"`
	Dates                []Date                `json:"dates,omitempty"`
	Language             string                `json:"language,omitempty"`
	Types                Types                 `json:"types"`
	RelatedIdentifiers   []RelatedIdentifier   `json:"relatedIdentifiers,omitempty"`
	Sizes                []string              `json:"sizes,omitempty"`
	Formats              []string              `json:"formats,omitempty"`
	Version              string                `json:"version,omitempty"`
	RightsList           []Rights              `json:"rightsList,omitempty"`
	Descriptions         []Description         `json:"descriptions,omitempty"`
	GeoLocations         []GeoLocation         `json:"geoLocations,omitempty"`
	FundingReferences    []FundingReference    `json:"fundingReferences,omitempty"`
	SchemaVersion        string                `json:"schemaVersion,omitempty"`
}

// Content represents the DataCite metadata returned from DataCite. The type is more
// flexible than the Datacite type, allowing for different formats of some metadata.
// Affiliation can be string or struct, PublicationYear can be int or string. Publisher can be string or struct.
// GeoLocationPoint can be float64 or string.
type Content struct {
	*Datacite
	Creators        []ContentContributor   `json:"creators"`
	Contributors    []ContentContributor   `json:"contributors"`
	PublicationYear interface{}            `json:"publicationYear"`
	Publisher       jsontext.Value         `json:"publisher"`
	GeoLocations    []GeoLocationInterface `json:"geoLocations,omitempty"`
}

type Data struct {
	Attributes Content `json:"attributes"`
}

// ContentContributor represents a creator or contributor in the DataCite JSONAPI response.
type ContentContributor struct {
	*Contributor
	Affiliation jsontext.Value `json:"affiliation,omitempty"`
}

type Affiliation struct {
	AffiliationIdentifier       string `json:"affiliationIdentifier,omitempty"`
	AffiliationIdentifierScheme string `json:"affiliationIdentifierScheme,omitempty"`
	SchemeURI                   string `json:"schemeUri,omitempty"`
	Name                        string `json:"name"`
}

// AlternateIdentifier represents an alternate identifier in the DataCite metadata.
type AlternateIdentifier struct {
	AlternateIdentifier     string `json:"alternateIdentifier,omitempty"`
	AlternateIdentifierType string `json:"alternateIdentifierType,omitempty"`
}

// Container represents the container of the DataCite JSONAPI response.
type Container struct {
	Type           string `json:"type,omitempty"`
	Identifier     string `json:"identifier,omitempty"`
	IdentifierType string `json:"identifierType,omitempty"`
	Title          string `json:"title,omitempty"`
	Volume         string `json:"volume,omitempty"`
	Issue          string `json:"issue,omitempty"`
	FirstPage      string `json:"firstPage,omitempty"`
	LastPage       string `json:"lastPage,omitempty"`
}

// Contributor represents the contributor of the DataCite JSONAPI response.
type Contributor struct {
	Name            string           `json:"name,omitempty"`
	GivenName       string           `json:"givenName,omitempty"`
	FamilyName      string           `json:"familyName,omitempty"`
	NameType        string           `json:"nameType"`
	Affiliation     []string         `json:"affiliation,omitempty"`
	NameIdentifiers []NameIdentifier `json:"nameIdentifiers,omitempty"`
	ContributorType string           `json:"contributorType,omitempty"`
}

type Date struct {
	Date            string `json:"date,omitempty"`
	DateType        string `json:"dateType,omitempty"`
	DateInformation string `json:"dateInformation,omitempty"`
}

type Description struct {
	Description     string `json:"description,omitempty"`
	DescriptionType string `json:"descriptionType,omitempty"`
	Lang            string `json:"lang,omitempty"`
}

type FundingReference struct {
	FunderName           string `json:"funderName,omitempty"`
	FunderIdentifier     string `json:"funderIdentifier,omitempty"`
	FunderIdentifierType string `json:"funderIdentifierType,omitempty"`
	AwardNumber          string `json:"awardNumber,omitempty"`
	AwardTitle           string `json:"awardTitle,omitempty"`
	AwardURI             string `json:"awardUri,omitempty"`
}

type GeoLocation struct {
	GeoLocationPoint `json:"geoLocationPoint,omitempty"`
	GeoLocationBox   `json:"geoLocationBox,omitempty"`
	GeoLocationPlace string `json:"geoLocationPlace,omitempty"`
}

type GeoLocationBox struct {
	WestBoundLongitude float64 `json:"westBoundLongitude,string,omitzero"`
	EastBoundLongitude float64 `json:"eastBoundLongitude,string,omitzero"`
	SouthBoundLatitude float64 `json:"southBoundLatitude,string,omitzero"`
	NorthBoundLatitude float64 `json:"northBoundLatitude,string,omitzero"`
}

type GeoLocationPoint struct {
	PointLongitude float64 `json:"pointLongitude,string,omitzero"`
	PointLatitude  float64 `json:"pointLatitude,string,omitzero"`
}

type GeoLocationInterface struct {
	GeoLocationPointInterface `json:"geoLocationPoint,omitempty"`
	GeoLocationBoxInterface   `json:"geoLocationBox,omitempty"`
	GeoLocationPlace          string `json:"geoLocationPlace,omitempty"`
}

type GeoLocationBoxInterface struct {
	WestBoundLongitude interface{} `json:"westBoundLongitude,omitempty"`
	EastBoundLongitude interface{} `json:"eastBoundLongitude,omitempty"`
	SouthBoundLatitude interface{} `json:"southBoundLatitude,omitempty"`
	NorthBoundLatitude interface{} `json:"northBoundLatitude,omitempty"`
}

type GeoLocationPointInterface struct {
	PointLongitude interface{} `json:"pointLongitude,omitempty"`
	PointLatitude  interface{} `json:"pointLatitude,omitempty"`
}

type GeoCoordinate float64

type Identifier struct {
	Identifier     string `json:"identifier,omitempty"`
	IdentifierType string `json:"identifierType,omitempty"`
}

type NameIdentifier struct {
	NameIdentifier       string `json:"nameIdentifier,omitempty"`
	NameIdentifierScheme string `json:"nameIdentifierScheme,omitempty"`
	SchemeURI            string `json:"schemeUri,omitempty"`
}

type RelatedIdentifier struct {
	RelatedIdentifier     string `json:"relatedIdentifier,omitempty"`
	RelatedIdentifierType string `json:"relatedIdentifierType,omitempty"`
	RelationType          string `json:"relationType,omitempty"`
	ResourceTypeGeneral   string `json:"resourceTypeGeneral,omitempty"`
}

type Rights struct {
	Rights                 string `json:"rights,omitempty"`
	RightsURI              string `json:"rightsUri,omitempty"`
	SchemeURI              string `json:"schemeUri,omitempty"`
	RightsIdentifier       string `json:"rightsIdentifier,omitempty"`
	RightsIdentifierScheme string `json:"rightsIdentifierScheme,omitempty"`
}

type Subject struct {
	Subject string `json:"subject,omitempty"`
}

type Title struct {
	Title     string `json:"title"`
	TitleType string `json:"titleType,omitempty"`
	Lang      string `json:"lang,omitempty"`
}

type Publisher struct {
	Name                      string `json:"name"`
	PublisherIdentifier       string `json:"publisherIdentifier,omitempty"`
	PublisherIdentifierScheme string `json:"publisherIdentifierScheme,omitempty"`
	SchemeURI                 string `json:"schemeUri,omitempty"`
	Lang                      string `json:"lang,omitempty"`
}

type Types struct {
	ResourceTypeGeneral string `json:"resourceTypeGeneral"`
	ResourceType        string `json:"resourceType,omitempty"`
	Ris                 string `json:"ris,omitempty"`
	Bibtex              string `json:"bibtex,omitempty"`
	Citeproc            string `json:"citeproc,omitempty"`
	SchemaOrg           string `json:"schemaOrg,omitempty"`
}

// DCToCMMappings maps DataCite resource types to Commonmeta types
// source: https://github.com/datacite/schema/blob/master/source/meta/kernel-4/include/datacite-resourceType-v4.xsd
var DCToCMMappings = map[string]string{
	"Award":                 "Grant",
	"Audiovisual":           "Audiovisual",
	"BlogPosting":           "BlogPost",
	"Book":                  "Book",
	"BookChapter":           "BookChapter",
	"Collection":            "Collection",
	"ComputationalNotebook": "ComputationalNotebook",
	"ConferencePaper":       "ProceedingsArticle",
	"ConferenceProceeding":  "Proceedings",
	"DataPaper":             "JournalArticle",
	"Dataset":               "Dataset",
	"Dissertation":          "Dissertation",
	"Event":                 "Event",
	"Image":                 "Image",
	"Instrument":            "Instrument",
	"InteractiveResource":   "InteractiveResource",
	"Journal":               "Journal",
	"JournalArticle":        "JournalArticle",
	"Model":                 "Model",
	"OutputManagementPlan":  "OutputManagementPlan",
	"PeerReview":            "PeerReview",
	"PhysicalObject":        "PhysicalObject",
	"Poster":                "Poster",
	"Preprint":              "Preprint",
	"Report":                "Report",
	"Service":               "Service",
	"Software":              "Software",
	"Sound":                 "Sound",
	"Standard":              "Standard",
	"StudyRegistration":     "StudyRegistration",
	"Text":                  "Document",
	"Thesis":                "Dissertation",
	"Workflow":              "Workflow",
	"Other":                 "Other",
}

var CMToDCMappings = map[string]string{
	"Preprint":              "Preprint",
	"Audiovisual":           "Audiovisual",
	"BlogPost":              "Preprint",
	"Book":                  "Book",
	"BookChapter":           "BookChapter",
	"Collection":            "Collection",
	"Dataset":               "Dataset",
	"Document":              "Text",
	"Entry":                 "Text",
	"Event":                 "Event",
	"Figure":                "Image",
	"Image":                 "Image",
	"Instrument":            "Instrument",
	"JournalArticle":        "JournalArticle",
	"LegalDocument":         "Text",
	"Manuscript":            "Text",
	"Map":                   "Image",
	"Patent":                "Text",
	"Performance":           "Audiovisual",
	"PersonalCommunication": "Text",
	"Post":                  "Text",
	"Poster":                "Poster",
	"Presentation":          "Audiovisual",
	"ProceedingsArticle":    "ConferencePaper",
	"Proceedings":           "ConferenceProceeding",
	"Report":                "Report",
	"Review":                "PeerReview",
	"Software":              "Software",
	"Sound":                 "Sound",
	"Standard":              "Standard",
	"StudyRegistration":     "StudyRegistration",
	"WebPage":               "Text",
}

// DataciteToCMRelationTypeMappings maps Datacite relation_types to Commonmeta relation_types
var DataciteToCMRelationTypeMappings = map[string]string{
	"Reviews":      "IsReviewOf",
	"IsReviewedBy": "HasReview",
}

// CMToDataciteRelationTypeMappings maps Commonmeta relation_types to Datacite relation_types
var CMToDataciteRelationTypeMappings = map[string]string{
	"IsReviewOf": "Reviews",
	"HasReview":  "IsReviewedBy",
}

// ContainerTypes maps DataCite container types to Commonmeta container types
var ContainerTypes = map[string]string{
	"Book":           "Book",
	"BookSeries":     "BookSeries",
	"DataRepository": "DataRepository",
	"Journal":        "Journal",
	"Proceedings":    "Proceedings",
	"Repository":     "Repository",
	"Series":         "Series",
}

// Fetch fetches DataCite metadata for a given DOI and returns Commonmeta metadata.
func Fetch(str string, match bool) (commonmeta.Data, error) {
	var data commonmeta.Data
	id, ok := doiutils.ValidateDOI(str)
	if !ok {
		return data, errors.New("invalid doi")
	}
	content, err := Get(id)
	if err != nil {
		return data, err
	}
	data, err = Read(content, match)
	if err != nil {
		return data, err
	}
	return data, nil
}

// FetchAll gets the metadata for a list of works from the DataCite API and returns Commonmeta metadata.
func FetchAll(number int, page int, client_ string, type_ string, sample bool, year string, language string, orcid string, ror string, hasORCID bool, hasROR bool, hasReferences bool, hasRelation bool, hasAbstract bool, hasAward bool, hasLicense bool, match bool) ([]commonmeta.Data, error) {
	var data []commonmeta.Data

	// check format of client ID
	// In lower case, with dots separating the provider and client
	// example: "cern.zenodo"
	if client_ != "" {
		if !strings.Contains(client_, ".") {
			client_ = ""
		}
		client_ = strings.ToLower(client_)
	}

	// check type_ against the list of supported DataCite resource-type-general
	// in lower case, with the words in kebab-case
	// example: "physical-object"
	if type_ != "" {
		if DCToCMMappings[utils.KebabCaseToPascalCase(type_)] == "" {
			type_ = ""
		}
	}

	content, err := GetAll(number, page, client_, type_, sample, year, language, orcid, ror, hasORCID, hasROR, hasReferences, hasRelation, hasAbstract, hasAward, hasLicense)
	if err != nil {
		return data, err
	}
	for _, v := range content {
		d, err := Read(v, match)
		if err != nil {
			log.Println(err)
		}
		data = append(data, d)
	}
	return data, nil
}

// Load loads the metadata for a single work from a JSON file
func Load(filename string, match bool) (commonmeta.Data, error) {
	if path.Ext(filename) != ".json" {
		return commonmeta.Data{}, errors.New("invalid file extension")
	}
	b, err := os.ReadFile(filename)
	if err != nil {
		return commonmeta.Data{}, fmt.Errorf("reading datacite file: %w", err)
	}
	return ReadRaw(b, match)
}

// LoadAll loads a list of DataCite metadata from a JSON string and returns Commonmeta metadata.
func LoadAll(filename string, match bool) ([]commonmeta.Data, error) {
	var data []commonmeta.Data
	var content []Content
	var err error

	extension := path.Ext(filename)
	if extension == ".jsonl" || extension == ".jsonlines" {
		content, err = ReadJSONLines(filename)
		if err != nil {
			return data, err
		}
	} else if extension == ".json" {
		content, err = ReadJSONList(filename)
		if err != nil {
			return data, err
		}
	} else {
		return data, errors.New("unsupported file format")
	}
	data, err = ReadAll(content, match)
	if err != nil {
		return data, err
	}
	return data, nil
}

// Get gets DataCite metadata for a given DOI
func Get(id string) (Content, error) {
	var data Data
	raw, err := GetRaw(id)
	if err != nil {
		return data.Attributes, err
	}
	if err := json.Unmarshal(raw, &data, jsonutils.Partial); err != nil {
		return data.Attributes, fmt.Errorf("parsing datacite: %w", err)
	}
	return data.Attributes, nil
}

// GetRaw retrieves the metadata for a DOI as returned by the DataCite API,
// without the response envelope.
func GetRaw(id string) (jsontext.Value, error) {
	doi, ok := doiutils.ValidateDOI(id)
	if !ok {
		return nil, errors.New("invalid DOI")
	}
	var response struct {
		Data jsontext.Value `json:"data"`
	}
	if err := getJSON("https://api.datacite.org/dois/"+doi+"?affiliation=true", 10*time.Second, &response); err != nil {
		return nil, err
	}
	return response.Data, nil
}

// GetAllRaw retrieves a list of metadata as returned by the DataCite API for a
// query URL, see [QueryURL].
func GetAllRaw(url string) ([]jsontext.Value, error) {
	var response struct {
		Data []jsontext.Value `json:"data"`
	}
	if err := getJSON(url, 30*time.Second, &response); err != nil {
		return nil, err
	}
	return response.Data, nil
}

// getJSON reads the JSON response of the DataCite API into target.
func getJSON(url string, timeout time.Duration, target any) error {
	client := &http.Client{Timeout: timeout}
	resp, err := client.Get(url)
	if err != nil {
		return fmt.Errorf("fetching datacite: %w", err)
	}
	defer func() { _ = resp.Body.Close() }() // the response has been read
	if resp.StatusCode >= 400 {
		return errors.New(resp.Status)
	}
	if err := json.UnmarshalRead(resp.Body, target, jsonutils.External); err != nil {
		return fmt.Errorf("parsing datacite: %w", err)
	}
	return nil
}

// ReadRaw converts metadata as returned by the DataCite API, with or without
// the response envelope, or only the attributes.
func ReadRaw(raw []byte, match bool) (commonmeta.Data, error) {
	var envelope struct {
		Data       jsontext.Value `json:"data"`
		Attributes jsontext.Value `json:"attributes"`
	}
	if err := json.Unmarshal(raw, &envelope, jsonutils.External); err != nil {
		return commonmeta.Data{}, fmt.Errorf("parsing datacite: %w", err)
	}
	if envelope.Data != nil {
		return ReadRaw(envelope.Data, match)
	}
	if envelope.Attributes != nil {
		raw = envelope.Attributes
	}
	var content Content
	if err := json.Unmarshal(raw, &content, jsonutils.Partial); err != nil {
		return commonmeta.Data{}, fmt.Errorf("parsing datacite: %w", err)
	}
	return Read(content, match)
}

// Read reads DataCite JSON response and return work struct in Commonmeta format
func Read(content Content, match bool) (commonmeta.Data, error) {
	var data = commonmeta.Data{}
	var err error

	if content.Datacite == nil {
		return data, errors.New("no datacite metadata found")
	}
	data.ID = doiutils.NormalizeDOI(content.DOI)
	data.Type = DCToCMMappings[content.Types.ResourceTypeGeneral]

	// ArchiveLocations not yet supported

	// Support the additional types added in schema 4.4
	AdditionalType := DCToCMMappings[content.Types.ResourceType]
	if AdditionalType != "" {
		data.Type = AdditionalType
	} else if content.Types.ResourceType != "" && !strings.EqualFold(content.Types.ResourceType, data.Type) {
		data.AdditionalType = content.Types.ResourceType
	}

	data.Container = commonmeta.Container{
		Identifiers: commonmeta.ContainerIdentifiers(content.Container.Identifier, content.Container.IdentifierType),
		Type:        ContainerTypes[content.Container.Type],
		Title:       content.Container.Title,
		Volume:      content.Container.Volume,
		Issue:       content.Container.Issue,
		FirstPage:   content.Container.FirstPage,
		LastPage:    content.Container.LastPage,
	}

	for _, v := range content.Creators {
		if v.Name != "" || v.GivenName != "" || v.FamilyName != "" {
			contributor := GetContributor(v, match)
			containsID := slices.ContainsFunc(data.Contributors, func(e commonmeta.Contributor) bool {
				return e.ID() != "" && e.ID() == contributor.ID()
			})
			if !containsID {
				data.Contributors = append(data.Contributors, contributor)
			}
		}
	}

	// merge creators and contributors
	for _, v := range content.Contributors {
		if v.Name != "" || v.GivenName != "" || v.FamilyName != "" {
			contributor := GetContributor(v, match)
			containsID := slices.ContainsFunc(data.Contributors, func(e commonmeta.Contributor) bool {
				return e.ID() != "" && e.ID() == contributor.ID()
			})
			if !containsID {
				data.Contributors = append(data.Contributors, contributor)
			}
		}
	}

	for _, v := range content.Dates {
		if v.DateType == "Accepted" {
			data.Dates.Accepted = dateutils.ParseDateTime(v.Date)
		}
		if v.DateType == "Available" {
			data.Dates.Available = dateutils.ParseDateTime(v.Date)
		}
		if v.DateType == "Collected" {
			data.Dates.Collected = dateutils.ParseDateTime(v.Date)
		}
		if v.DateType == "Created" {
			data.Dates.Created = dateutils.ParseDateTime(v.Date)
		}
		if v.DateType == "Issued" {
			data.DatePublished = dateutils.ParseDateTime(v.Date)
		} else if v.DateType == "Published" {
			data.DatePublished = dateutils.ParseDateTime(v.Date)
		}
		if v.DateType == "Submitted" {
			data.Dates.Submitted = dateutils.ParseDateTime(v.Date)
		}
		if v.DateType == "Updated" {
			data.DateUpdated = dateutils.ParseDateTime(v.Date)
		}
		if v.DateType == "Valid" {
			data.Dates.Valid = v.Date
		}
		if v.DateType == "Withdrawn" {
			data.Dates.Withdrawn = dateutils.ParseDateTime(v.Date)
		}
		if v.DateType == "Other" {
			data.Dates.Other = dateutils.ParseDateTime(v.Date)
		}
	}
	if data.DatePublished == "" && content.PublicationYear != nil {
		switch v := content.PublicationYear.(type) {
		case string:
			data.DatePublished = v
		case float64:
			data.DatePublished = fmt.Sprintf("%v", v)
		}
	}

	for _, v := range content.Descriptions {
		data.AddDescription(utils.Sanitize(v.Description), v.DescriptionType, v.Lang)
	}

	data.PromoteDescription()

	// Files not yet supported. Sizes and formats are part of the file object,
	// but can't be mapped directly

	for _, v := range content.FundingReferences {
		var funderIdentifier, funderName string
		if v.FunderIdentifierType == "ROR" {
			funderIdentifier = utils.NormalizeROR(v.FunderIdentifier)
			if funderIdentifier == "" {
				log.Println("error validating ROR", v.FunderIdentifier)
			}
			funderName = v.FunderName
		} else if v.FunderIdentifierType == "Crossref Funder ID" || v.FunderIdentifierType == "Wikidata" || v.FunderIdentifierType == "ISNI" {
			r, err := ror.Search(v.FunderIdentifier)
			if err == nil {
				funderIdentifier = r.ID
				funderName = ror.GetDisplayName(r)
			} else {
				if !errors.Is(err, ror.ErrNotFound) && !errors.Is(err, ioutils.ErrNoNetwork) {
					log.Println("error looking up funder", err)
				}
				funderIdentifier = utils.NormalizeOrganizationID(v.FunderIdentifier)
				funderName = v.FunderName
			}
		} else {
			funderIdentifier = utils.NormalizeID(v.FunderIdentifier)
			funderName = v.FunderName
		}
		data.FundingReferences = append(data.FundingReferences, commonmeta.FundingReference{
			FunderID:    funderIdentifier,
			FunderName:  funderName,
			GrantNumber: v.AwardNumber,
			GrantTitle:  v.AwardTitle,
			GrantID:     v.AwardURI,
		})
	}

	// GeoLocationPoint can be float64 or string
	for _, v := range content.GeoLocations {
		pointLongitude := ParseGeoCoordinate(v.GeoLocationPointInterface.PointLongitude)
		pointLatitude := ParseGeoCoordinate(v.GeoLocationPointInterface.PointLatitude)
		westBoundLongitude := ParseGeoCoordinate(v.GeoLocationBoxInterface.WestBoundLongitude)
		eastBoundLongitude := ParseGeoCoordinate(v.GeoLocationBoxInterface.EastBoundLongitude)
		southBoundLatitude := ParseGeoCoordinate(v.GeoLocationBoxInterface.SouthBoundLatitude)
		northBoundLatitude := ParseGeoCoordinate(v.GeoLocationBoxInterface.NorthBoundLatitude)
		geoLocation := commonmeta.GeoLocation{Place: v.GeoLocationPlace}
		// missing coordinates are zero
		if pointLongitude != 0 || pointLatitude != 0 {
			geoLocation.PointLongitude = &pointLongitude
			geoLocation.PointLatitude = &pointLatitude
		}
		if westBoundLongitude != 0 || eastBoundLongitude != 0 || southBoundLatitude != 0 || northBoundLatitude != 0 {
			geoLocation.BoxWestLongitude = &westBoundLongitude
			geoLocation.BoxEastLongitude = &eastBoundLongitude
			geoLocation.BoxSouthLatitude = &southBoundLatitude
			geoLocation.BoxNorthLatitude = &northBoundLatitude
		}
		data.GeoLocations = append(data.GeoLocations, geoLocation)
	}

	if len(content.AlternateIdentifiers) > 0 {
		for _, v := range content.AlternateIdentifiers {
			if v.AlternateIdentifier != "" {
				data.Identifiers = append(data.Identifiers, commonmeta.NewIdentifier(v.AlternateIdentifier, v.AlternateIdentifierType))
			}
		}
	}
	data.Identifiers = append(data.Identifiers, commonmeta.NewIdentifier(data.ID, "DOI"))
	if len(data.Identifiers) > 1 {
		data.Identifiers = utils.DedupeSlice(data.Identifiers)
	}

	// parse Publisher as either string (up to schema 4.4) or struct (schema 4.5)
	var publisher Publisher
	var publisherName string
	err = json.Unmarshal(content.Publisher, &publisher, jsonutils.External)
	if err != nil {
		err = json.Unmarshal(content.Publisher, &publisherName, jsonutils.External)
	}
	if err != nil {
		log.Println(err)
	}
	if publisher.Name != "" {
		data.Publisher = commonmeta.OrganizationWithID(publisher.PublisherIdentifier, publisher.Name)
	} else if publisherName != "" {
		data.Publisher = commonmeta.Organization{
			Name: publisherName,
		}
	}

	for _, v := range content.Subjects {
		subject := commonmeta.Subject{
			Subject: v.Subject,
		}
		if !slices.Contains(data.Subjects, subject) {
			data.Subjects = append(data.Subjects, subject)
		}
	}

	data.Language = content.Language

	if len(content.RightsList) > 0 {
		url, _ := utils.NormalizeCCUrl(content.RightsList[0].RightsURI)
		id := utils.URLToSPDX(url)
		data.License = commonmeta.License{
			ID:  id,
			URL: url,
		}
	}

	data.Provider = "DataCite"

	if len(content.RelatedIdentifiers) > 0 {
		supportedRelations := []string{
			"Cites",
			"References",
		}
		for _, v := range content.RelatedIdentifiers {
			id := utils.NormalizeID(v.RelatedIdentifier)
			if id != "" && slices.Contains(supportedRelations, v.RelationType) {
				type_ := DCToCMMappings[v.ResourceTypeGeneral]
				data.References = append(data.References, commonmeta.Reference{
					ID:   id,
					Type: type_,
				})
			}
		}
	}

	if len(content.RelatedIdentifiers) > 0 {
		supportedRelations := []string{
			"IsNewVersionOf",
			"IsPreviousVersionOf",
			"IsVersionOf",
			"HasVersion",
			"IsPartOf",
			"HasPart",
			"IsVariantFormOf",
			"IsOriginalFormOf",
			"IsIdenticalTo",
			"IsTranslationOf",
			"IsReviewedBy",
			"Reviews",
			"IsPreprintOf",
			"HasPreprint",
			"IsSupplementTo",
		}
		for _, v := range content.RelatedIdentifiers {
			id := utils.NormalizeID(v.RelatedIdentifier)
			if id != "" && slices.Contains(supportedRelations, v.RelationType) {
				relationType := DataciteToCMRelationTypeMappings[v.RelationType]
				if relationType == "" {
					relationType = v.RelationType
				}
				relation := commonmeta.Relation{
					ID:   id,
					Type: relationType,
				}
				if !slices.Contains(data.Relations, relation) {
					data.Relations = append(data.Relations, relation)
				}
			}
		}
	}

	for _, v := range content.Titles {
		data.AddTitle(v.Title, v.TitleType, v.Lang)
	}

	data.URL, err = utils.NormalizeURL(content.URL, true, false)
	if err != nil {
		log.Println(err)
	}

	data.Version = content.Version

	return data, nil
}

// GetContributor converts DataCite contributor metadata into the Commonmeta format
func GetContributor(v ContentContributor, match bool) commonmeta.Contributor {
	var t string
	if len(v.NameType) > 2 {
		t = v.NameType[:len(v.NameType)-2]
	}
	var id string
	if len(v.NameIdentifiers) > 0 {
		ni := v.NameIdentifiers[0]
		if ni.NameIdentifierScheme == "ORCID" || ni.NameIdentifierScheme == "https://orcid.org/" {
			id = utils.NormalizeORCID(ni.NameIdentifier)
			t = "Person"
		} else if ni.NameIdentifierScheme == "ROR" {
			id = ni.NameIdentifier
			t = "Organization"
		}
	}
	name := v.Name
	GivenName := v.GivenName
	FamilyName := v.FamilyName
	if t == "" && (v.GivenName != "" || v.FamilyName != "") {
		t = "Person"
	} else if t == "" {
		t = "Organization"
	}
	if t == "Person" && name != "" {
		// split name for type Person into given/family name if not already provided
		names := strings.Split(name, ",")
		if len(names) == 2 {
			GivenName = strings.TrimSpace(names[1])
			FamilyName = names[0]
			name = ""
		}
	}

	//parse Affiliation as either slice of string or slice of struct
	var affiliationStructs []Affiliation
	var affiliationNames []string
	var affiliations []commonmeta.Affiliation
	var err error
	err = json.Unmarshal(v.Affiliation, &affiliationNames, jsonutils.External)
	if err != nil {
		err = json.Unmarshal(v.Affiliation, &affiliationStructs, jsonutils.External)
	}
	if err != nil {
		log.Println(err)
	}
	if len(affiliationStructs) > 0 {
		for _, v := range affiliationStructs {
			var assertedBy string
			ID := utils.NormalizeROR(v.AffiliationIdentifier)
			if ID != "" {
				assertedBy = "publisher"
			}
			ID, name, assertedBy, err := ror.MapROR(ID, v.Name, assertedBy, match)
			if err != nil {
				log.Println("error mapping ROR:", err)
			}
			af := commonmeta.NewAffiliation(ID, name, assertedBy)
			affiliations = append(affiliations, af)
		}
	} else if len(affiliationNames) > 0 {
		af := commonmeta.NewAffiliation("", affiliationNames[0], "")
		affiliations = append(affiliations, af)
	}

	var roles []string
	if slices.Contains(commonmeta.ContributorRoles, v.ContributorType) {
		roles = append(roles, v.ContributorType)
	} else {
		roles = append(roles, "Author")
	}
	return commonmeta.NewContributor(t, id, GivenName, FamilyName, name, affiliations, roles...)
}

// GetAll gets the metadata for a list of works from the DataCite API
func GetAll(number int, page int, client_ string, type_ string, sample bool, year string, language string, orcid string, ror string, hasORCID bool, hasROR bool, hasReferences bool, hasRelation bool, hasAbstract bool, hasAward bool, hasLicense bool) ([]Content, error) {
	if number > 1000 {
		number = 1000
	}
	items, err := GetAllRaw(QueryURL(number, page, client_, type_, sample, year, language, orcid, ror, hasORCID, hasROR, hasReferences, hasRelation, hasAbstract, hasAward, hasLicense))
	if err != nil {
		return nil, err
	}
	content := make([]Content, len(items))
	for i, item := range items {
		var data Data
		if err := json.Unmarshal(item, &data, jsonutils.Partial); err != nil {
			log.Println("parsing datacite:", err)
		}
		content[i] = data.Attributes
	}
	return content, nil
}

// ReadAll reads a list of DataCite JSON responses and returns a list of works in Commonmeta format
func ReadAll(content []Content, match bool) ([]commonmeta.Data, error) {
	var data []commonmeta.Data
	for _, v := range content {
		d, err := Read(v, match)
		if err != nil {
			log.Println(err)
		}
		data = append(data, d)
	}
	return data, nil
}

// QueryURL returns the URL for the DataCite API query
func QueryURL(number int, page int, client_ string, type_ string, sample bool, year string, language string, orcid string, ror string, hasORCID bool, hasROR bool, hasReferences bool, hasRelation bool, hasAbstract bool, hasAward bool, hasLicense bool) string {
	if number <= 0 {
		number = 10
	}
	if page <= 0 {
		page = 1
	}
	url := "https://api.datacite.org/dois?page[size]=" + strconv.Itoa(number)
	if sample {
		url += "&random=true"
	} else {
		url += "&page[number]=" + strconv.Itoa(page)
		url += "&sort=-published"
	}

	if client_ != "" {
		url += "&client-id=" + client_
	}
	if type_ != "" {
		url += "&resource-type-id=" + type_
	}
	if ror != "" {
		r, _ := utils.ValidateROR(ror)
		if r != "" {
			url += "&affiliation-id=" + r
		}
	}
	var query []string
	if year != "" {
		query = append(query, "publicationYear:"+year)
	}
	if language != "" {
		query = append(query, "language:"+language)
	}
	if orcid != "" {
		o, _ := utils.ValidateORCID(orcid)
		if o != "" {
			query = append(query, "creators.nameIdentifiers.nameIdentifier:"+o)
		}
	}
	if hasORCID {
		query = append(query, "creators.nameIdentifiers.nameIdentifierScheme:ORCID")
	}
	if hasROR {
		query = append(query, "creators.affiliation.affiliationIdentifierScheme:ROR")
	}
	if hasReferences {
		query = append(query, "relatedIdentifiers.relationType:Cites")
	}
	if hasRelation {
		query = append(query, "relatedIdentifiers.relationType:*")
	}
	if hasAbstract {
		query = append(query, "descriptions.descriptionType:Abstract")
	}
	if hasAward {
		query = append(query, "fundingReferences.funderIdentifier:*")
	}
	if hasLicense {
		query = append(query, "rightsList.rightsIdentifierScheme:SPDX")
	}
	if len(query) > 0 {
		url += "&query=" + strings.Join(query, "%20AND%20")
		if hasROR || ror != "" {
			url += "&affiliation=true"
		}
	}
	return url
}

// ReadJSON reads JSON from a file and unmarshals it
func ReadJSON(filename string) (Content, error) {
	type Response struct {
		Data Data `json:"data"`
	}
	var content Content
	var response Response

	extension := path.Ext(filename)
	if extension != ".json" {
		return content, errors.New("invalid file extension")
	}
	file, err := os.Open(filename)
	if err != nil {
		return content, errors.New("error reading file")
	}
	defer file.Close()

	err = json.UnmarshalRead(file, &response, jsonutils.External)
	if err != nil {
		return content, err
	}
	content = response.Data.Attributes
	return content, nil
}

// ReadJSONList reads JSON list from a file and unmarshals it
func ReadJSONList(filename string) ([]Content, error) {
	type Response struct {
		Data []Data `json:"data"`
	}
	var response Response
	var content []Content

	extension := path.Ext(filename)
	if extension != ".json" {
		return content, errors.New("invalid file extension")
	}
	file, err := os.Open(filename)
	if err != nil {
		return content, errors.New("error reading file")
	}
	defer file.Close()
	err = json.UnmarshalRead(file, &response, jsonutils.External)
	if err != nil {
		return content, err
	}
	for _, v := range response.Data {
		content = append(content, v.Attributes)
	}
	return content, nil
}

// ReadJSONLines reads JSON lines from a file and unmarshals them
func ReadJSONLines(filename string) ([]Content, error) {
	var response []Content

	extension := path.Ext(filename)
	if extension != ".jsonl" && extension != ".jsonlines" {
		return nil, errors.New("invalid file extension")
	}
	file, err := os.Open(filename)
	if err != nil {
		return nil, errors.New("error reading file")
	}
	defer file.Close()

	decoder := jsontext.NewDecoder(file, jsonutils.External)
	for {
		var datacite Content
		if err := json.UnmarshalDecode(decoder, &datacite); err == io.EOF {
			break
		} else if err != nil {
			log.Fatal(err)
		}
		response = append(response, datacite)
	}

	return response, nil
}

func ParseGeoCoordinate(gc interface{}) float64 {
	// type GeoCoordinate float64
	// var geoCoordinate GeoCoordinate
	// switch g := gc.(type) {
	// case float64:
	// 	geoCoordinate = g
	// case string:
	// 	geoCoordinate, _ = strconv.ParseFloat(g, 64)
	// }
	// return geoCoordinate
	return 0
}
