// Package datacitexml converts commonmeta metadata to DataCite XML.
package datacitexml

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/front-matter/commonmeta/commonmeta"
	"github.com/front-matter/commonmeta/doiutils"
	"github.com/front-matter/commonmeta/utils"
)

// ErrMissing is returned for works without a property that DataCite requires.
var ErrMissing = errors.New("missing metadata required by DataCite")

const (
	namespace      = "http://datacite.org/schema/kernel-4"
	schemaLocation = namespace + " https://schema.datacite.org/meta/kernel-4.7/metadata.xsd"
)

// CMToDCMappings maps Commonmeta types to the resourceTypeGeneral of DataCite
// schema 4.7. Types that are not included are Other in DataCite.
var CMToDCMappings = map[string]string{
	"Audiovisual":           "Audiovisual",
	"BlogPost":              "Text",
	"Book":                  "Book",
	"BookChapter":           "BookChapter",
	"Collection":            "Collection",
	"ComputationalNotebook": "ComputationalNotebook",
	"Dataset":               "Dataset",
	"Dissertation":          "Dissertation",
	"Document":              "Text",
	"Entry":                 "Text",
	"Erratum":               "JournalArticle",
	"Event":                 "Event",
	"Figure":                "Image",
	"Grant":                 "Award",
	"Image":                 "Image",
	"Instrument":            "Instrument",
	"JournalArticle":        "JournalArticle",
	"LegalDocument":         "Text",
	"Manuscript":            "Text",
	"Map":                   "Image",
	"Model":                 "Model",
	"OutputManagementPlan":  "OutputManagementPlan",
	"Patent":                "Text",
	"PeerReview":            "PeerReview",
	"Performance":           "Audiovisual",
	"PersonalCommunication": "Text",
	"PhysicalObject":        "PhysicalObject",
	"Poster":                "Poster",
	"Preprint":              "Preprint",
	"Presentation":          "Presentation",
	"Proceedings":           "ConferenceProceeding",
	"ProceedingsArticle":    "ConferencePaper",
	"Project":               "Project",
	"Report":                "Report",
	"Retraction":            "JournalArticle",
	"Review":                "PeerReview",
	"Service":               "Service",
	"Software":              "Software",
	"Sound":                 "Sound",
	"Standard":              "Standard",
	"StudyRegistration":     "StudyRegistration",
	"WebPage":               "Text",
	"Workflow":              "Workflow",
}

// containerTypes maps Commonmeta container types to the resource type of the
// item a work is published in. DataCite has no type for series, blogs and
// repositories, they are collections of works.
var containerTypes = map[string]string{
	"Blog":              "Collection",
	"Book":              "Book",
	"BookSeries":        "Collection",
	"DataRepository":    "Collection",
	"Journal":           "Journal",
	"Periodical":        "Journal",
	"Proceedings":       "ConferenceProceeding",
	"ProceedingsSeries": "Collection",
	"Repository":        "Collection",
	"Series":            "Collection",
	"igsnCatalog":       "Collection",
	"raidRegistry":      "Collection",
}

// roles are the contributor roles with the same name in DataCite.
var roles = []string{"ContactPerson", "DataCollector", "DataManager", "Distributor", "Editor",
	"HostingInstitution", "Producer", "ProjectLeader", "ProjectManager", "ProjectMember",
	"RegistrationAgency", "RegistrationAuthority", "RelatedPerson", "Researcher", "ResearchGroup",
	"RightsHolder", "Sponsor", "Translator", "WorkPackageLeader"}

// updateTypes are the relation types for retractions, corrections etc., which
// DataCite doesn't have.
var updateTypes = []string{"IsRetractedBy", "Retracts", "IsCorrectedBy", "Corrects",
	"HasExpressionOfConcern", "IsExpressionOfConcernFor", "IsWithdrawnBy", "Withdraws",
	"IsReinstatedBy", "Reinstates"}

// relationTypes are the relation types that DataCite has under a different
// name, or that are Other in DataCite.
var relationTypes = map[string]string{
	"IsReviewOf":   "Reviews",
	"HasReview":    "IsReviewedBy",
	"IsPreprintOf": "Other",
	"HasPreprint":  "Other",
}

var descriptionTypes = []string{"Abstract", "Methods", "SeriesInformation", "TableOfContents", "TechnicalInfo"}

// relatedIdentifierTypes are the identifier types of commonmeta containers
// that DataCite also has.
var relatedIdentifierTypes = []string{"DOI", "Handle", "ISBN", "ISSN", "PURL", "URL", "URN"}

type resource struct {
	XMLName              xml.Name                 `xml:"resource"`
	Xmlns                string                   `xml:"xmlns,attr"`
	XmlnsXsi             string                   `xml:"xmlns:xsi,attr"`
	SchemaLocation       string                   `xml:"xsi:schemaLocation,attr"`
	Identifier           identifier               `xml:"identifier"`
	Creators             group[creator]           `xml:"creators"`
	Titles               group[title]             `xml:"titles"`
	Publisher            publisher                `xml:"publisher"`
	PublicationYear      string                   `xml:"publicationYear"`
	ResourceType         resourceType             `xml:"resourceType"`
	Subjects             group[subject]           `xml:"subjects"`
	Contributors         group[contributor]       `xml:"contributors"`
	Dates                group[date]              `xml:"dates"`
	Language             string                   `xml:"language,omitempty"`
	AlternateIdentifiers group[alternateID]       `xml:"alternateIdentifiers"`
	RelatedIdentifiers   group[relatedIdentifier] `xml:"relatedIdentifiers"`
	RightsList           group[rights]            `xml:"rightsList"`
	Descriptions         group[description]       `xml:"descriptions"`
	GeoLocations         group[geoLocation]       `xml:"geoLocations"`
	FundingReferences    group[fundingReference]  `xml:"fundingReferences"`
	RelatedItems         group[relatedItem]       `xml:"relatedItems"`
	Version              string                   `xml:"version,omitempty"`
}

// group is a list with an element around its items, e.g. titles for title. It is
// left out if empty, which encoding/xml doesn't do for nested element names.
type group[T any] []T

// MarshalXML implements xml.Marshaler.
func (g group[T]) MarshalXML(e *xml.Encoder, start xml.StartElement) error {
	if len(g) == 0 {
		return nil
	}
	if err := e.EncodeToken(start); err != nil {
		return err
	}
	name := strings.TrimSuffix(start.Name.Local, "s")
	if v, ok := strings.CutSuffix(start.Name.Local, "List"); ok {
		name = v
	}
	for _, item := range g {
		if err := e.EncodeElement(item, xml.StartElement{Name: xml.Name{Local: name}}); err != nil {
			return err
		}
	}
	return e.EncodeToken(start.End())
}

type identifier struct {
	Type  string `xml:"identifierType,attr"`
	Value string `xml:",chardata"`
}

type name struct {
	Type  string `xml:"nameType,attr"`
	Value string `xml:",chardata"`
}

type nameIdentifier struct {
	Scheme    string `xml:"nameIdentifierScheme,attr"`
	SchemeURI string `xml:"schemeURI,attr,omitempty"`
	Value     string `xml:",chardata"`
}

type affiliation struct {
	Identifier string `xml:"affiliationIdentifier,attr,omitempty"`
	Scheme     string `xml:"affiliationIdentifierScheme,attr,omitempty"`
	SchemeURI  string `xml:"schemeURI,attr,omitempty"`
	Name       string `xml:",chardata"`
}

type creator struct {
	Name            name             `xml:"creatorName"`
	GivenName       string           `xml:"givenName,omitempty"`
	FamilyName      string           `xml:"familyName,omitempty"`
	NameIdentifiers []nameIdentifier `xml:"nameIdentifier,omitempty"`
	Affiliations    []affiliation    `xml:"affiliation,omitempty"`
}

type contributor struct {
	Type            string           `xml:"contributorType,attr"`
	Name            name             `xml:"contributorName"`
	GivenName       string           `xml:"givenName,omitempty"`
	FamilyName      string           `xml:"familyName,omitempty"`
	NameIdentifiers []nameIdentifier `xml:"nameIdentifier,omitempty"`
	Affiliations    []affiliation    `xml:"affiliation,omitempty"`
}

type title struct {
	Type     string `xml:"titleType,attr,omitempty"`
	Language string `xml:"xml:lang,attr,omitempty"`
	Value    string `xml:",chardata"`
}

type publisher struct {
	Identifier string `xml:"publisherIdentifier,attr,omitempty"`
	Scheme     string `xml:"publisherIdentifierScheme,attr,omitempty"`
	SchemeURI  string `xml:"schemeURI,attr,omitempty"`
	Name       string `xml:",chardata"`
}

type resourceType struct {
	General string `xml:"resourceTypeGeneral,attr"`
	Value   string `xml:",chardata"`
}

type subject struct {
	Scheme    string `xml:"subjectScheme,attr,omitempty"`
	SchemeURI string `xml:"schemeURI,attr,omitempty"`
	Language  string `xml:"xml:lang,attr,omitempty"`
	Value     string `xml:",chardata"`
}

type date struct {
	Type  string `xml:"dateType,attr"`
	Value string `xml:",chardata"`
}

type alternateID struct {
	Type  string `xml:"alternateIdentifierType,attr"`
	Value string `xml:",chardata"`
}

type relatedIdentifier struct {
	IdentifierType  string `xml:"relatedIdentifierType,attr"`
	RelationType    string `xml:"relationType,attr"`
	RelationInfo    string `xml:"relationTypeInformation,attr,omitempty"`
	ResourceGeneral string `xml:"resourceTypeGeneral,attr,omitempty"`
	Value           string `xml:",chardata"`
}

type rights struct {
	URI        string `xml:"rightsURI,attr,omitempty"`
	Identifier string `xml:"rightsIdentifier,attr,omitempty"`
	Scheme     string `xml:"rightsIdentifierScheme,attr,omitempty"`
	SchemeURI  string `xml:"schemeURI,attr,omitempty"`
}

type description struct {
	Type     string `xml:"descriptionType,attr"`
	Language string `xml:"xml:lang,attr,omitempty"`
	Value    string `xml:",chardata"`
}

type geoLocation struct {
	Place string    `xml:"geoLocationPlace,omitempty"`
	Point *geoPoint `xml:"geoLocationPoint"`
	Box   *geoBox   `xml:"geoLocationBox"`
}

type geoPoint struct {
	Longitude float64 `xml:"pointLongitude"`
	Latitude  float64 `xml:"pointLatitude"`
}

type geoBox struct {
	West  float64 `xml:"westBoundLongitude"`
	East  float64 `xml:"eastBoundLongitude"`
	South float64 `xml:"southBoundLatitude"`
	North float64 `xml:"northBoundLatitude"`
}

type funderIdentifier struct {
	Type  string `xml:"funderIdentifierType,attr"`
	Value string `xml:",chardata"`
}

type awardNumber struct {
	URI   string `xml:"awardURI,attr,omitempty"`
	Value string `xml:",chardata"`
}

type fundingReference struct {
	FunderName       string            `xml:"funderName"`
	FunderIdentifier *funderIdentifier `xml:"funderIdentifier"`
	AwardNumber      *awardNumber      `xml:"awardNumber"`
	AwardTitle       string            `xml:"awardTitle,omitempty"`
}

type relatedItemIdentifier struct {
	Type  string `xml:"relatedItemIdentifierType,attr"`
	Value string `xml:",chardata"`
}

type relatedItem struct {
	RelationType string                 `xml:"relationType,attr"`
	Type         string                 `xml:"relatedItemType,attr"`
	Identifier   *relatedItemIdentifier `xml:"relatedItemIdentifier"`
	Titles       group[title]           `xml:"titles"`
	Volume       string                 `xml:"volume,omitempty"`
	Issue        string                 `xml:"issue,omitempty"`
	FirstPage    string                 `xml:"firstPage,omitempty"`
	LastPage     string                 `xml:"lastPage,omitempty"`
}

// Write writes a work as DataCite XML, using version 4.7 of the DataCite schema.
func Write(data commonmeta.Data) ([]byte, error) {
	r := convert(data)
	if err := r.check(); err != nil {
		return nil, fmt.Errorf("writing %s: %w", data.ID, err)
	}
	output, err := xml.MarshalIndent(r, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("writing datacite xml: %w", err)
	}
	return append([]byte(xml.Header), output...), nil
}

// WriteAll writes a list of works. DataCite has no XML format for lists, this
// is one XML document after the other.
func WriteAll(list []commonmeta.Data) ([]byte, error) {
	documents := make([][]byte, len(list))
	for i, data := range list {
		document, err := Write(data)
		if err != nil {
			return nil, err
		}
		documents[i] = document
	}
	return bytes.Join(documents, []byte("\n")), nil
}

// check returns an error if required properties are missing.
func (r resource) check() error {
	var missing []string
	for _, v := range []struct {
		name string
		ok   bool
	}{
		{"DOI", r.Identifier.Value != ""},
		{"creator", len(r.Creators) > 0},
		{"title", len(r.Titles) > 0},
		{"publisher", r.Publisher.Name != ""},
		{"publication year", len(r.PublicationYear) == 4},
	} {
		if !v.ok {
			missing = append(missing, v.name)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("%w: %s", ErrMissing, strings.Join(missing, ", "))
	}
	return nil
}

func convert(data commonmeta.Data) resource {
	doi, _ := doiutils.ValidateDOI(data.ID)
	r := resource{
		Xmlns:           namespace,
		XmlnsXsi:        "http://www.w3.org/2001/XMLSchema-instance",
		SchemaLocation:  schemaLocation,
		Identifier:      identifier{Type: "DOI", Value: doi},
		Publisher:       publisher{Name: data.Publisher.Name},
		PublicationYear: data.DatePublished[:min(4, len(data.DatePublished))],
		ResourceType:    resourceType{General: resourceTypeGeneral(data.Type), Value: data.AdditionalType},
		Dates:           dates(data),
		Language:        data.Language,
		GeoLocations:    geoLocations(data.GeoLocations),
		RelatedItems:    relatedItems(data.Container),
		Version:         data.Version,
	}
	if data.Type == "BlogPost" {
		r.ResourceType.Value = "blogpost"
	}
	if ror := utils.NormalizeROR(data.Publisher.ID); ror != "" {
		r.Publisher.Identifier, r.Publisher.Scheme, r.Publisher.SchemeURI = ror, "ROR", "https://ror.org"
	}
	addContributors(&r, data)

	if data.Title != "" {
		r.Titles = append(r.Titles, title{Value: data.Title})
	}
	for _, t := range data.AdditionalTitles {
		r.Titles = append(r.Titles, title{Type: t.Type, Language: t.Language, Value: t.Title})
	}
	for _, s := range data.Subjects {
		if s.Subject != "" {
			r.Subjects = append(r.Subjects, subject{Scheme: s.Scheme, SchemeURI: s.SchemeURI, Language: s.Language, Value: s.Subject})
		}
	}
	for _, i := range data.Identifiers {
		if v, ok := doiutils.ValidateDOI(i.Identifier); i.Identifier == "" || ok && v == doi {
			continue
		}
		r.AlternateIdentifiers = append(r.AlternateIdentifiers, alternateID{Type: i.Kind(), Value: i.Identifier})
	}
	addRelatedIdentifiers(&r, data)

	if data.License.URL != "" {
		v := rights{URI: data.License.URL}
		if data.License.ID != "" {
			v.Identifier = strings.ToLower(data.License.ID)
			v.Scheme = "SPDX"
			v.SchemeURI = "https://spdx.org/licenses/"
		}
		r.RightsList = append(r.RightsList, v)
	}
	if data.Description != "" {
		r.Descriptions = append(r.Descriptions, description{Type: "Abstract", Value: data.Description})
	}
	for _, d := range data.AdditionalDescriptions {
		type_ := d.Type
		if !slices.Contains(descriptionTypes, type_) {
			type_ = "Other"
		}
		r.Descriptions = append(r.Descriptions, description{Type: type_, Language: d.Language, Value: d.Description})
	}
	for _, f := range data.FundingReferences {
		if f.FunderName == "" {
			continue // required by DataCite
		}
		v := fundingReference{FunderName: f.FunderName, AwardTitle: f.GrantTitle}
		if f.FunderID != "" {
			v.FunderIdentifier = &funderIdentifier{Type: f.FunderType(), Value: f.FunderID}
		}
		if f.GrantNumber != "" {
			v.AwardNumber = &awardNumber{URI: f.GrantID, Value: f.GrantNumber}
		}
		r.FundingReferences = append(r.FundingReferences, v)
	}
	return r
}

func resourceTypeGeneral(type_ string) string {
	if v := CMToDCMappings[type_]; v != "" {
		return v
	}
	return "Other"
}

func isAuthor(c commonmeta.Contributor) bool {
	return slices.Contains(c.Roles, "Author")
}

// addContributors adds the authors as creators, and all others as contributors.
func addContributors(r *resource, data commonmeta.Data) {
	contributors := data.Contributors
	// DataCite requires a creator, for grants this is the funder
	if data.Type == "Grant" && !slices.ContainsFunc(contributors, isAuthor) {
		var funders []commonmeta.Contributor
		var names []string
		for _, f := range data.FundingReferences {
			if f.FunderName != "" && !slices.Contains(names, f.FunderName) {
				names = append(names, f.FunderName)
				funders = append(funders, commonmeta.NewOrganization(f.FunderID, f.FunderName, "Author"))
			}
		}
		contributors = slices.Concat(funders, contributors)
	}

	for _, c := range contributors {
		v := creator{
			Name:            name{Type: "Personal", Value: c.Name()},
			GivenName:       c.GivenName(),
			FamilyName:      c.FamilyName(),
			NameIdentifiers: nameIdentifiers(c.ID()),
		}
		if c.Type == "Organization" {
			v.Name.Type = "Organizational"
		}
		switch {
		case v.FamilyName != "" && v.GivenName != "":
			v.Name.Value = v.FamilyName + ", " + v.GivenName
		case v.FamilyName != "" || v.GivenName != "":
			v.Name.Value = v.FamilyName + v.GivenName
		}
		if v.Name.Value == "" {
			continue // required by DataCite
		}
		for _, a := range c.Affiliations() {
			if a.Name == "" {
				continue
			}
			out := affiliation{Name: a.Name}
			if ror := utils.NormalizeROR(a.Identifier); ror != "" {
				out.Identifier, out.Scheme, out.SchemeURI = ror, "ROR", "https://ror.org"
			}
			v.Affiliations = append(v.Affiliations, out)
		}
		if isAuthor(c) {
			r.Creators = append(r.Creators, v)
			continue
		}
		r.Contributors = append(r.Contributors, contributor{
			Type:            contributorType(c.Roles),
			Name:            v.Name,
			GivenName:       v.GivenName,
			FamilyName:      v.FamilyName,
			NameIdentifiers: v.NameIdentifiers,
			Affiliations:    v.Affiliations,
		})
	}
}

// contributorType returns the DataCite contributor type for the first role.
func contributorType(list []string) string {
	if len(list) == 0 {
		return "Other"
	}
	switch role := list[0]; {
	case role == "DataCuration":
		return "DataCurator"
	case role == "Supervision":
		return "Supervisor"
	case slices.Contains(roles, role):
		return role
	}
	return "Other"
}

func nameIdentifiers(id string) []nameIdentifier {
	if id == "" {
		return nil
	}
	if orcid := utils.NormalizeORCID(id); orcid != "" {
		return []nameIdentifier{{Scheme: "ORCID", SchemeURI: "https://orcid.org", Value: orcid}}
	}
	if ror := utils.NormalizeROR(id); ror != "" {
		return []nameIdentifier{{Scheme: "ROR", SchemeURI: "https://ror.org", Value: ror}}
	}
	return []nameIdentifier{{Scheme: "URL", Value: id}}
}

func dates(data commonmeta.Data) []date {
	list := []date{
		{"Created", data.Dates.Created},
		{"Submitted", data.Dates.Submitted},
		{"Accepted", data.Dates.Accepted},
		{"Issued", data.DatePublished},
		{"Updated", data.DateUpdated},
		{"Available", data.Dates.Available},
		{"Collected", data.Dates.Collected},
		{"Copyrighted", data.Dates.Copyrighted},
		{"Valid", data.Dates.Valid},
		{"Withdrawn", data.Dates.Withdrawn},
		{"Other", data.Dates.Other},
	}
	// the time a grant or project runs, the end might not be known yet
	if (data.Type == "Grant" || data.Type == "Project") && data.Dates.Start != "" {
		span := data.Dates.Start
		if data.Dates.End != "" {
			span += "/" + data.Dates.End
		}
		list = append(list, date{"Coverage", span})
	}
	return slices.DeleteFunc(list, func(d date) bool { return d.Value == "" })
}

// addRelatedIdentifiers adds the relations and references of a work.
func addRelatedIdentifiers(r *resource, data commonmeta.Data) {
	for _, v := range data.Relations {
		id, type_ := relatedID(v.ID)
		if id == "" || slices.Contains(updateTypes, v.Type) {
			continue
		}
		out := relatedIdentifier{IdentifierType: type_, RelationType: v.Type, Value: id}
		if t := relationTypes[v.Type]; t != "" {
			out.RelationType = t
			if t == "Other" {
				out.RelationInfo = v.Type
			}
		}
		r.RelatedIdentifiers = append(r.RelatedIdentifiers, out)
	}
	for _, v := range data.References {
		id, type_ := relatedID(v.ID)
		if id == "" {
			continue
		}
		out := relatedIdentifier{IdentifierType: type_, RelationType: "References", Value: id}
		if v.Type != "" {
			out.ResourceGeneral = resourceTypeGeneral(v.Type)
		}
		r.RelatedIdentifiers = append(r.RelatedIdentifiers, out)
	}
}

// relatedID returns an identifier and its type in DataCite, which has fewer
// types than commonmeta. Identifiers it has no type for are given as URL, or
// left out if they aren't one.
func relatedID(id string) (string, string) {
	value, type_ := utils.ValidateID(id)
	switch type_ {
	case "DOI", "ISSN", "PMID", "URL":
		return value, type_
	case "UUID":
		return "urn:uuid:" + value, "URN"
	case "Crossref Funder ID":
		return "10.13039/" + value, "DOI"
	}
	if strings.HasPrefix(id, "https://") || strings.HasPrefix(id, "http://") {
		return id, "URL"
	}
	return "", ""
}

func geoLocations(list []commonmeta.GeoLocation) []geoLocation {
	var result []geoLocation
	for _, g := range list {
		out := geoLocation{Place: g.Place}
		if g.PointLongitude != nil && g.PointLatitude != nil {
			out.Point = &geoPoint{Longitude: *g.PointLongitude, Latitude: *g.PointLatitude}
		}
		if g.BoxWestLongitude != nil && g.BoxEastLongitude != nil && g.BoxSouthLatitude != nil && g.BoxNorthLatitude != nil {
			out.Box = &geoBox{West: *g.BoxWestLongitude, East: *g.BoxEastLongitude, South: *g.BoxSouthLatitude, North: *g.BoxNorthLatitude}
		}
		if out != (geoLocation{}) {
			result = append(result, out)
		}
	}
	return result
}

// relatedItems returns the container a work is published in. Containers only
// known by their DataCite or OpenAlex ID are the repository that registered
// the work, and not part of its DataCite metadata.
func relatedItems(c commonmeta.Container) []relatedItem {
	identifiers := slices.DeleteFunc(slices.Clone(c.Identifiers), func(i commonmeta.ContainerIdentifier) bool {
		return i.IdentifierType == "DataCite" || i.IdentifierType == "OpenAlex"
	})
	if c.Title == "" || len(c.Identifiers) > 0 && len(identifiers) == 0 {
		return nil
	}
	item := relatedItem{
		RelationType: "IsPublishedIn",
		Type:         containerTypes[c.Type],
		Titles:       []title{{Value: c.Title}},
		Volume:       c.Volume,
		Issue:        c.Issue,
		FirstPage:    c.FirstPage,
		LastPage:     c.LastPage,
	}
	if item.Type == "" {
		item.Type = "Other"
	}
	for _, i := range identifiers {
		value, type_ := i.Identifier, i.IdentifierType
		if !slices.Contains(relatedIdentifierTypes, type_) {
			value, type_ = relatedID(value)
		}
		if value != "" {
			item.Identifier = &relatedItemIdentifier{Type: type_, Value: value}
			break
		}
	}
	return []relatedItem{item}
}
