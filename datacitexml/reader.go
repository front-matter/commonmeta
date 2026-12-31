package datacitexml

import (
	"encoding/base64"
	"encoding/json/v2"
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/front-matter/commonmeta/authorutils"
	"github.com/front-matter/commonmeta/commonmeta"
	"github.com/front-matter/commonmeta/datacite"
	"github.com/front-matter/commonmeta/dateutils"
	"github.com/front-matter/commonmeta/doiutils"
	"github.com/front-matter/commonmeta/jsonutils"
	"github.com/front-matter/commonmeta/utils"
)

// ErrNoResource is returned for XML that is not in the DataCite format.
var ErrNoResource = errors.New("no DataCite XML resource found")

// supportedRelations are the DataCite relation types that are relations in
// commonmeta.
var supportedRelations = []string{"IsCitedBy", "IsNewVersionOf", "IsPreviousVersionOf",
	"IsVersionOf", "HasVersion", "IsPartOf", "HasPart", "IsVariantFormOf", "IsOriginalFormOf",
	"IsIdenticalTo", "IsTranslationOf", "HasTranslation", "IsReferencedBy", "IsReviewedBy",
	"Reviews", "IsPreprintOf", "HasPreprint", "IsSupplementTo", "IsCollectedBy", "Collects",
	"IsCompiledBy", "Compiles", "IsContinuedBy", "Continues", "IsDerivedFrom", "IsSourceOf",
	"IsDescribedBy", "Describes", "IsDocumentedBy", "Documents", "HasMetadata", "IsMetadataFor",
	"IsObsoletedBy", "Obsoletes", "IsPublishedIn", "IsRequiredBy", "Requires"}

// referenceRelations are the DataCite relation types that are references in
// commonmeta.
var referenceRelations = []string{"Cites", "References", "IsSupplementedBy"}

// The elements that are read. They differ from those that are written, as
// encoding/xml handles namespace prefixes differently for both.
type inResource struct {
	Identifier           string               `xml:"identifier"`
	Creators             []inContributor      `xml:"creators>creator"`
	Contributors         []inContributor      `xml:"contributors>contributor"`
	Titles               []inText             `xml:"titles>title"`
	Publisher            inPublisher          `xml:"publisher"`
	PublicationYear      string               `xml:"publicationYear"`
	ResourceType         resourceType         `xml:"resourceType"`
	Subjects             []inSubject          `xml:"subjects>subject"`
	Dates                []date               `xml:"dates>date"`
	Language             string               `xml:"language"`
	AlternateIdentifiers []alternateID        `xml:"alternateIdentifiers>alternateIdentifier"`
	RelatedIdentifiers   []relatedIdentifier  `xml:"relatedIdentifiers>relatedIdentifier"`
	RelatedItems         []inRelatedItem      `xml:"relatedItems>relatedItem"`
	Version              string               `xml:"version"`
	RightsList           []rights             `xml:"rightsList>rights"`
	Descriptions         []inText             `xml:"descriptions>description"`
	GeoLocations         []inGeoLocation      `xml:"geoLocations>geoLocation"`
	FundingReferences    []inFundingReference `xml:"fundingReferences>fundingReference"`
}

type inContributor struct {
	Type            string           `xml:"contributorType,attr"`
	CreatorName     name             `xml:"creatorName"`
	ContributorName name             `xml:"contributorName"`
	GivenName       string           `xml:"givenName"`
	FamilyName      string           `xml:"familyName"`
	NameIdentifiers []nameIdentifier `xml:"nameIdentifier"`
	Affiliations    []affiliation    `xml:"affiliation"`
}

// inText is the text of a title or description. The whitespace in XML files is
// mostly indentation, so it is collapsed, and br elements are spaces.
type inText struct {
	TitleType       string
	DescriptionType string
	Language        string
	Value           string
}

// UnmarshalXML implements xml.Unmarshaler.
func (t *inText) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	for _, a := range start.Attr {
		switch a.Name.Local {
		case "titleType":
			t.TitleType = a.Value
		case "descriptionType":
			t.DescriptionType = a.Value
		case "lang":
			t.Language = a.Value
		}
	}
	var b strings.Builder
	for depth := 1; depth > 0; {
		token, err := d.Token()
		if err != nil {
			return err
		}
		switch v := token.(type) {
		case xml.CharData:
			b.Write(v)
		case xml.StartElement:
			depth++
			if v.Name.Local == "br" {
				b.WriteString(" ")
			}
		case xml.EndElement:
			depth--
		}
	}
	t.Value = strings.Join(strings.Fields(b.String()), " ")
	return nil
}

type inPublisher struct {
	Identifier string `xml:"publisherIdentifier,attr"`
	Name       string `xml:",chardata"`
}

type inSubject struct {
	Scheme    string `xml:"subjectScheme,attr"`
	SchemeURI string `xml:"schemeURI,attr"`
	Language  string `xml:"lang,attr"`
	Value     string `xml:",chardata"`
}

type inRelatedItem struct {
	RelationType string                `xml:"relationType,attr"`
	Type         string                `xml:"relatedItemType,attr"`
	Identifier   relatedItemIdentifier `xml:"relatedItemIdentifier"`
	Titles       []inText              `xml:"titles>title"`
	Volume       string                `xml:"volume"`
	Issue        string                `xml:"issue"`
	Number       string                `xml:"number"`
	FirstPage    string                `xml:"firstPage"`
	LastPage     string                `xml:"lastPage"`
	Edition      string                `xml:"edition"`
}

type inPoint struct {
	Longitude string `xml:"pointLongitude"`
	Latitude  string `xml:"pointLatitude"`
}

type inGeoLocation struct {
	Place string  `xml:"geoLocationPlace"`
	Point inPoint `xml:"geoLocationPoint"`
	Box   struct {
		West  string `xml:"westBoundLongitude"`
		East  string `xml:"eastBoundLongitude"`
		South string `xml:"southBoundLatitude"`
		North string `xml:"northBoundLatitude"`
	} `xml:"geoLocationBox"`
	Polygon []inPoint `xml:"geoLocationPolygon>polygonPoint"`
}

type inFundingReference struct {
	FunderName       string           `xml:"funderName"`
	FunderIdentifier funderIdentifier `xml:"funderIdentifier"`
	AwardNumber      awardNumber      `xml:"awardNumber"`
	AwardTitle       string           `xml:"awardTitle"`
}

// Fetch gets the DataCite XML for a DOI from the DataCite API, and converts it
// to Commonmeta.
func Fetch(doi string) (commonmeta.Data, error) {
	raw, err := datacite.GetRaw(doi)
	if err != nil {
		return commonmeta.Data{}, err
	}
	var content struct {
		Attributes struct {
			XML string `json:"xml"` // base64
		} `json:"attributes"`
	}
	if err := json.Unmarshal(raw, &content, jsonutils.External); err != nil {
		return commonmeta.Data{}, fmt.Errorf("parsing datacite: %w", err)
	}
	if content.Attributes.XML == "" {
		return commonmeta.Data{}, fmt.Errorf("%s: %w", doi, ErrNoResource)
	}
	input, err := base64.StdEncoding.DecodeString(content.Attributes.XML)
	if err != nil {
		return commonmeta.Data{}, fmt.Errorf("decoding datacite xml: %w", err)
	}
	data, err := Read(input)
	if err != nil {
		return data, err
	}
	// the XML for older DOIs doesn't always have the DOI
	if data.ID == "" {
		data.ID = doiutils.NormalizeDOI(doi)
	}
	return data, nil
}

// Load loads the metadata for a single work from a DataCite XML file.
func Load(filename string) (commonmeta.Data, error) {
	b, err := os.ReadFile(filename)
	if err != nil {
		return commonmeta.Data{}, fmt.Errorf("reading datacite xml file: %w", err)
	}
	return Read(b)
}

// Read converts DataCite XML to Commonmeta. This works for all versions of the
// DataCite schema since version 3, as later versions only added to it.
func Read(input []byte) (commonmeta.Data, error) {
	var r inResource
	decoder := xml.NewDecoder(strings.NewReader(string(input)))
	for {
		token, err := decoder.Token()
		if err != nil {
			return commonmeta.Data{}, fmt.Errorf("%w: %w", ErrNoResource, err)
		}
		// also finds the resource in the response of an OAI-PMH server
		start, ok := token.(xml.StartElement)
		if !ok || start.Name.Local != "resource" || !strings.HasPrefix(start.Name.Space, "http://datacite.org/schema/kernel") {
			continue
		}
		if err := decoder.DecodeElement(&r, &start); err != nil {
			return commonmeta.Data{}, fmt.Errorf("parsing datacite xml: %w", err)
		}
		return r.work(), nil
	}
}

func (r inResource) work() commonmeta.Data {
	data := commonmeta.Data{
		ID:       doiutils.NormalizeDOI(strings.TrimSpace(r.Identifier)),
		Language: strings.TrimSpace(r.Language),
		Version:  strings.TrimSpace(r.Version),
		Provider: "DataCite",
	}
	data.Type, data.AdditionalType = workType(r.ResourceType)

	for i, c := range slices.Concat(r.Creators, r.Contributors) {
		role := "Author"
		if i >= len(r.Creators) {
			role = contributorRole(c.Type)
		}
		contributor, ok := c.contributor(role)
		known := slices.ContainsFunc(data.Contributors, func(e commonmeta.Contributor) bool {
			return e.ID() != "" && e.ID() == contributor.ID()
		})
		if ok && !known {
			data.Contributors = append(data.Contributors, contributor)
		}
	}

	r.setDates(&data)

	for _, t := range r.Titles {
		data.AddTitle(t.Value, t.TitleType, t.Language)
	}
	for _, d := range r.Descriptions {
		if text := utils.Sanitize(d.Value); text != "" {
			data.AddDescription(text, d.DescriptionType, d.Language)
		}
	}
	data.PromoteDescription()

	if name := strings.TrimSpace(r.Publisher.Name); name != "" {
		data.Publisher = commonmeta.OrganizationWithID(r.Publisher.Identifier, name)
	}
	for _, s := range r.Subjects {
		subject := commonmeta.Subject{
			Subject:   strings.TrimSpace(s.Value),
			Scheme:    strings.TrimSpace(s.Scheme),
			SchemeURI: strings.TrimSpace(s.SchemeURI),
			Language:  strings.TrimSpace(s.Language),
		}
		known := slices.ContainsFunc(data.Subjects, func(e commonmeta.Subject) bool {
			return e.Subject == subject.Subject && e.Scheme == subject.Scheme
		})
		if subject.Subject != "" && !known {
			data.Subjects = append(data.Subjects, subject)
		}
	}
	if len(r.RightsList) > 0 {
		data.License = license(strings.TrimSpace(r.RightsList[0].URI))
	}
	for _, v := range r.AlternateIdentifiers {
		if value := strings.TrimSpace(v.Value); value != "" {
			data.Identifiers = append(data.Identifiers, commonmeta.NewIdentifier(value, v.Type))
		}
	}
	if data.ID != "" {
		data.Identifiers = append(data.Identifiers, commonmeta.NewIdentifier(data.ID, "DOI"))
	}
	for _, f := range r.FundingReferences {
		data.FundingReferences = append(data.FundingReferences, f.fundingReference())
	}
	for _, g := range r.GeoLocations {
		data.GeoLocations = append(data.GeoLocations, g.geoLocation())
	}
	r.setContainer(&data)
	r.setRelations(&data)
	return data
}

// workType returns the type of a work, and the resource type if it is more
// specific.
func workType(t resourceType) (string, string) {
	general := strings.TrimSpace(t.General)
	specific := strings.TrimSpace(t.Value)
	type_ := datacite.DCToCMMappings[general]
	if type_ == "" {
		type_ = "Other"
	}
	switch strings.ToLower(strings.NewReplacer(" ", "", "-", "").Replace(specific)) {
	case "blog":
		if general == "Collection" {
			return "Blog", ""
		}
	case "blogpost", "blogposting":
		return "BlogPost", ""
	}
	if v := datacite.DCToCMMappings[specific]; v != "" {
		return v, ""
	}
	if strings.EqualFold(specific, type_) {
		return type_, ""
	}
	return type_, specific
}

func contributorRole(role string) string {
	switch role {
	case "DataCurator":
		role = "DataCuration"
	case "Supervisor":
		role = "Supervision"
	}
	if slices.Contains(commonmeta.ContributorRoles, role) {
		return role
	}
	return "Other"
}

// contributor returns false if the contributor has no name.
func (c inContributor) contributor(role string) (commonmeta.Contributor, bool) {
	n := c.CreatorName
	if n.Value == "" {
		n = c.ContributorName
	}
	fullName := strings.Join(strings.Fields(n.Value), " ")
	given, family := strings.TrimSpace(c.GivenName), strings.TrimSpace(c.FamilyName)
	if fullName == "" && given == "" && family == "" {
		return commonmeta.Contributor{}, false
	}

	var orcid, ror string
	for _, id := range c.NameIdentifiers {
		value := strings.TrimSpace(id.Value)
		if orcid == "" && (id.Scheme == "ORCID" || strings.Contains(id.SchemeURI, "orcid.org")) {
			orcid = utils.NormalizeORCID(value)
		} else if ror == "" && (id.Scheme == "ROR" || strings.Contains(id.SchemeURI, "ror.org")) {
			ror = utils.NormalizeROR(value)
		}
	}
	person := given != "" || family != ""
	if !person {
		switch {
		case n.Type == "Organizational" || ror != "":
		case n.Type == "Personal" || orcid != "" || authorutils.IsPersonalName(fullName):
			person = true
			var rest string
			if given, family, rest = authorutils.ParseName(fullName); rest != "" {
				family, given, _ = strings.Cut(rest, ",")
				given = strings.TrimSpace(given)
			}
		}
	}
	if !person || n.Type == "Organizational" {
		return commonmeta.NewOrganization(ror, fullName, role), true
	}

	var affiliations []commonmeta.Affiliation
	for _, a := range c.Affiliations {
		name := strings.TrimSpace(a.Name)
		if name == "" && a.Identifier == "" {
			continue
		}
		affiliations = append(affiliations, commonmeta.NewAffiliation(strings.TrimSpace(a.Identifier), name, ""))
	}
	return commonmeta.NewPerson(orcid, given, family, "", affiliations, role), true
}

func (r inResource) setDates(data *commonmeta.Data) {
	targets := map[string]*string{
		"Accepted":    &data.Dates.Accepted,
		"Available":   &data.Dates.Available,
		"Collected":   &data.Dates.Collected,
		"Copyrighted": &data.Dates.Copyrighted,
		"Created":     &data.Dates.Created,
		"Issued":      &data.DatePublished,
		"Other":       &data.Dates.Other,
		"Submitted":   &data.Dates.Submitted,
		"Updated":     &data.DateUpdated,
		"Withdrawn":   &data.Dates.Withdrawn,
	}
	for _, d := range r.Dates {
		value := strings.TrimSpace(d.Value)
		if d.Type == "Valid" {
			data.Dates.Valid = value // can be a range
		} else if target := targets[d.Type]; target != nil {
			*target = dateutils.ParseDateTime(value)
		}
	}
	if data.DatePublished == "" {
		data.DatePublished = strings.TrimSpace(r.PublicationYear)
	}
}

func license(uri string) commonmeta.License {
	if uri == "" {
		return commonmeta.License{}
	}
	url, ok := utils.NormalizeCCUrl(uri)
	if !ok {
		var err error
		if url, err = utils.NormalizeURL(uri, true, false); err != nil {
			return commonmeta.License{}
		}
	}
	return commonmeta.License{ID: utils.URLToSPDX(url), URL: url}
}

func (f inFundingReference) fundingReference() commonmeta.FundingReference {
	id := strings.TrimSpace(f.FunderIdentifier.Value)
	if f.FunderIdentifier.Type == "ROR" {
		id = utils.NormalizeROR(id)
	} else {
		id = utils.NormalizeID(id)
	}
	return commonmeta.FundingReference{
		FunderID:    id,
		FunderName:  strings.TrimSpace(f.FunderName),
		GrantNumber: strings.TrimSpace(f.AwardNumber.Value),
		GrantTitle:  strings.TrimSpace(f.AwardTitle),
		GrantID:     strings.TrimSpace(f.AwardNumber.URI),
	}
}

func (g inGeoLocation) geoLocation() commonmeta.GeoLocation {
	location := commonmeta.GeoLocation{
		Place:            strings.TrimSpace(g.Place),
		PointLongitude:   coordinate(g.Point.Longitude),
		PointLatitude:    coordinate(g.Point.Latitude),
		BoxWestLongitude: coordinate(g.Box.West),
		BoxEastLongitude: coordinate(g.Box.East),
		BoxSouthLatitude: coordinate(g.Box.South),
		BoxNorthLatitude: coordinate(g.Box.North),
	}
	if len(g.Polygon) > 0 {
		points := make([]string, len(g.Polygon))
		for i, p := range g.Polygon {
			points[i] = strings.TrimSpace(p.Longitude) + " " + strings.TrimSpace(p.Latitude)
		}
		location.Polygon = "POLYGON((" + strings.Join(points, ", ") + "))"
	}
	return location
}

// coordinate returns nil if there is no valid coordinate.
func coordinate(value string) *float64 {
	v, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
	if err != nil {
		return nil
	}
	return &v
}

// setContainer uses the item the work is published in, and prefers the DOI of
// the work it is a part of as identifier.
func (r inResource) setContainer(data *commonmeta.Data) {
	i := slices.IndexFunc(r.RelatedItems, func(v inRelatedItem) bool { return v.RelationType == "IsPublishedIn" })
	if i >= 0 {
		item := r.RelatedItems[i]
		type_ := datacite.ContainerTypes[item.Type]
		switch item.Type {
		case "ConferenceProceeding":
			type_ = "Proceedings"
		case "Collection":
			type_ = "Series"
		}
		data.Container = commonmeta.Container{
			Identifiers: commonmeta.ContainerIdentifiers(strings.TrimSpace(item.Identifier.Value), item.Identifier.Type),
			Type:        type_,
			Volume:      strings.TrimSpace(item.Volume),
			Issue:       strings.TrimSpace(item.Issue),
			FirstPage:   strings.TrimSpace(item.FirstPage),
			LastPage:    strings.TrimSpace(item.LastPage),
		}
		if len(item.Titles) > 0 {
			data.Container.Title = item.Titles[0].Value
		}
		data.Edition = strings.TrimSpace(item.Edition)
		data.Number = strings.TrimSpace(item.Number)
	}
	for _, v := range r.RelatedIdentifiers {
		if v.RelationType == "IsPartOf" && strings.EqualFold(v.IdentifierType, "DOI") {
			if doi := doiutils.NormalizeDOI(strings.TrimSpace(v.Value)); doi != "" {
				data.Container.Identifiers = commonmeta.ContainerIdentifiers(doi, "DOI")
				return
			}
		}
	}
}

func (r inResource) setRelations(data *commonmeta.Data) {
	for _, v := range r.RelatedIdentifiers {
		id := relatedURI(strings.TrimSpace(v.Value), v.IdentifierType)
		if id == "" {
			continue
		}
		if slices.Contains(referenceRelations, v.RelationType) {
			data.References = append(data.References, commonmeta.Reference{ID: id, Type: datacite.DCToCMMappings[v.ResourceGeneral]})
			continue
		}
		relation := commonmeta.Relation{ID: id, Type: v.RelationType}
		// types that DataCite doesn't have are written as Other
		if v.RelationType == "Other" && v.RelationInfo != "" {
			relation.Type = v.RelationInfo
		} else if !slices.Contains(supportedRelations, v.RelationType) {
			continue
		}
		switch relation.Type {
		case "IsCitedBy":
			relation.Type = "IsReferencedBy"
		case "Reviews", "IsReviewedBy":
			relation.Type = datacite.DataciteToCMRelationTypeMappings[relation.Type]
		case "IsPartOf":
			// the periodical, or the work with this DOI, is the container
			if strings.EqualFold(v.IdentifierType, "ISSN") || id == data.Container.Identifier("DOI") {
				continue
			}
		case "IsVersionOf":
			if id == data.ID {
				continue
			}
		}
		if !slices.Contains(data.Relations, relation) {
			data.Relations = append(data.Relations, relation)
		}
	}
}

// relatedURI returns the identifier of a related work as URI.
func relatedURI(id string, type_ string) string {
	switch strings.ToUpper(type_) {
	case "ISSN":
		if issn, ok := utils.ValidateISSN(id); ok {
			return utils.ISSNAsURL(issn)
		}
		return ""
	case "ISBN":
		if isbn := strings.NewReplacer("-", "", " ", "").Replace(id); isbn != "" {
			return "urn:isbn:" + isbn
		}
		return ""
	case "ARXIV":
		if number := strings.TrimPrefix(strings.ToLower(id), "arxiv:"); !strings.Contains(number, "://") {
			return "https://arxiv.org/abs/" + number
		}
	}
	return utils.NormalizeID(id)
}
