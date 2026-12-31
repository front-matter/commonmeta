package schemaorg

import (
	"encoding/json/v2"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/front-matter/commonmeta/commonmeta"
	"github.com/front-matter/commonmeta/utils"
)

const entityContext = "https://schema.org"

// organizationTypes maps ROR organization types to Schema.org types.
var organizationTypes = map[string]string{
	"archive":    "ArchiveOrganization",
	"company":    "Corporation",
	"education":  "EducationalOrganization",
	"facility":   "ResearchOrganization",
	"funder":     "FundingAgency",
	"government": "GovernmentOrganization",
	"healthcare": "MedicalOrganization",
	"nonprofit":  "NGO",
}

// containerTypes maps Commonmeta container types to Schema.org types. Types
// that are not included are Periodical in Schema.org.
var containerTypes = map[string]string{
	"Blog":           "Blog",
	"Book":           "Book",
	"BookSeries":     "BookSeries",
	"DataRepository": "WebSite",
	"Proceedings":    "Book",
	"Repository":     "WebSite",
	"Series":         "CreativeWorkSeries",
}

type outOrganization struct {
	ID   string `json:"@id,omitempty"`
	Type string `json:"@type"`
	Name string `json:"name,omitempty"`
}

type outPerson struct {
	Context       string            `json:"@context"`
	ID            string            `json:"@id,omitempty"`
	Type          string            `json:"@type"`
	Name          string            `json:"name,omitempty"`
	GivenName     string            `json:"givenName,omitempty"`
	FamilyName    string            `json:"familyName,omitempty"`
	AlternateName []string          `json:"alternateName,omitempty"`
	Description   string            `json:"description,omitempty"`
	Affiliation   []outOrganization `json:"affiliation,omitempty"`
	SameAs        []string          `json:"sameAs,omitempty"`
	Identifier    []string          `json:"identifier,omitempty"`
}

type outAddress struct {
	Type           string `json:"@type"`
	AddressCountry string `json:"addressCountry"`
}

type outGeo struct {
	Type      string  `json:"@type"`
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
}

type outPlace struct {
	Type string  `json:"@type"`
	ID   string  `json:"@id,omitempty"`
	Name string  `json:"name,omitempty"`
	Geo  *outGeo `json:"geo,omitempty"`
}

type outOrganizationRecord struct {
	Context            string            `json:"@context"`
	ID                 string            `json:"@id,omitempty"`
	Type               string            `json:"@type"`
	Name               string            `json:"name,omitempty"`
	AlternateName      []string          `json:"alternateName,omitempty"`
	URL                string            `json:"url,omitempty"`
	FoundingDate       string            `json:"foundingDate,omitempty"`
	Address            *outAddress       `json:"address,omitempty"`
	Location           *outPlace         `json:"location,omitempty"`
	ParentOrganization []outOrganization `json:"parentOrganization,omitempty"`
	SubOrganization    []outOrganization `json:"subOrganization,omitempty"`
	SameAs             []string          `json:"sameAs,omitempty"`
	Identifier         []string          `json:"identifier,omitempty"`
}

type outContainer struct {
	Context       string           `json:"@context"`
	ID            string           `json:"@id,omitempty"`
	Type          string           `json:"@type"`
	Name          string           `json:"name,omitempty"`
	AlternateName []string         `json:"alternateName,omitempty"`
	Description   string           `json:"description,omitempty"`
	InLanguage    string           `json:"inLanguage,omitempty"`
	ISSN          []string         `json:"issn,omitempty"`
	URL           string           `json:"url,omitempty"`
	Publisher     *outOrganization `json:"publisher,omitempty"`
	SameAs        []string         `json:"sameAs,omitempty"`
	Identifier    []string         `json:"identifier,omitempty"`
}

// WriteEntity writes a work, person, organization or container as Schema.org metadata.
func WriteEntity(e commonmeta.Entity) ([]byte, error) {
	v, err := convertEntity(e)
	if err != nil {
		return nil, err
	}
	output, err := json.Marshal(v)
	if err != nil {
		return nil, fmt.Errorf("writing schemaorg: %w", err)
	}
	return output, nil
}

// WriteEntities writes a list of works, persons, organizations and containers
// as Schema.org metadata.
func WriteEntities(entities []commonmeta.Entity) ([]byte, error) {
	list := make([]any, len(entities))
	for i, e := range entities {
		v, err := convertEntity(e)
		if err != nil {
			return nil, err
		}
		list[i] = v
	}
	output, err := json.Marshal(list)
	if err != nil {
		return nil, fmt.Errorf("writing schemaorg: %w", err)
	}
	return output, nil
}

func convertEntity(e commonmeta.Entity) (any, error) {
	switch {
	case e.Work != nil:
		return Convert(*e.Work)
	case e.Person != nil:
		return convertPerson(*e.Person), nil
	case e.Organization != nil:
		return convertOrganization(*e.Organization), nil
	case e.Container != nil:
		return convertContainer(*e.Container), nil
	}
	return nil, commonmeta.ErrUnknownEntity
}

func convertPerson(p commonmeta.Person) outPerson {
	out := outPerson{
		Context:       entityContext,
		ID:            p.ID,
		Type:          "Person",
		Name:          p.Name,
		GivenName:     p.GivenName,
		FamilyName:    p.FamilyName,
		AlternateName: p.AdditionalNames,
		Description:   p.Description,
	}
	if out.Name == "" {
		out.Name = strings.TrimSpace(p.GivenName + " " + p.FamilyName)
	}
	for _, a := range p.Affiliations {
		// only current affiliations
		if a.EndDate == "" && a.Name != "" {
			out.Affiliation = append(out.Affiliation, outOrganization{ID: utils.NormalizeROR(a.Identifier), Type: "Organization", Name: a.Name})
		}
	}
	out.SameAs, out.Identifier = splitIdentifiers(p.Identifiers, p.ID)
	for _, u := range p.URLs {
		if u.URL != "" && !slices.Contains(out.SameAs, u.URL) {
			out.SameAs = append(out.SameAs, u.URL)
		}
	}
	return out
}

func convertOrganization(o commonmeta.Organization) outOrganizationRecord {
	out := outOrganizationRecord{
		Context: entityContext,
		ID:      o.ID,
		Type:    "Organization",
		Name:    o.Name,
	}
	if len(o.Types) > 0 {
		if t := organizationTypes[strings.ToLower(o.Types[0])]; t != "" {
			out.Type = t
		}
	}
	if o.Acronym != "" {
		out.AlternateName = append(out.AlternateName, o.Acronym)
	}
	out.AlternateName = append(out.AlternateName, o.AdditionalNames...)
	if len(o.URLs) > 0 {
		out.URL = o.URLs[0].URL
	}
	if o.Established != 0 {
		out.FoundingDate = strconv.Itoa(o.Established)
	}
	if o.Country != "" {
		out.Address = &outAddress{Type: "PostalAddress", AddressCountry: o.Country}
	}
	if len(o.GeoLocations) > 0 {
		g := o.GeoLocations[0]
		out.Location = &outPlace{Type: "Place", ID: g.ID, Name: g.Place}
		if g.PointLatitude != nil && g.PointLongitude != nil {
			out.Location.Geo = &outGeo{Type: "GeoCoordinates", Latitude: *g.PointLatitude, Longitude: *g.PointLongitude}
		}
	}
	for _, r := range o.Relations {
		related := outOrganization{ID: r.ID, Type: "Organization", Name: r.Name}
		switch r.Type {
		case "IsPartOf":
			out.ParentOrganization = append(out.ParentOrganization, related)
		case "HasPart":
			out.SubOrganization = append(out.SubOrganization, related)
		}
	}
	out.SameAs, out.Identifier = splitIdentifiers(o.Identifiers, o.ID)
	return out
}

func convertContainer(c commonmeta.Container) outContainer {
	out := outContainer{
		Context:       entityContext,
		ID:            c.URL,
		Type:          containerTypes[c.Type],
		Name:          c.Title,
		AlternateName: c.AdditionalTitles,
		Description:   c.Description,
		InLanguage:    c.Language,
		URL:           c.URL,
	}
	if out.Type == "" {
		out.Type = "Periodical"
	}
	if c.Publisher != nil && c.Publisher.Name != "" {
		out.Publisher = &outOrganization{ID: c.Publisher.ID, Type: "Organization", Name: c.Publisher.Name}
	}
	var identifiers []commonmeta.Identifier
	for _, i := range c.Identifiers {
		if i.IdentifierType == "ISSN" && i.Identifier != "" {
			out.ISSN = append(out.ISSN, i.Identifier)
		}
		identifiers = append(identifiers, commonmeta.Identifier{Identifier: i.Identifier, IdentifierType: i.IdentifierType})
	}
	out.SameAs, out.Identifier = splitIdentifiers(identifiers, c.URL)
	return out
}

// splitIdentifiers returns the identifiers that are links as sameAs, and all
// others as identifier. The entity's own ID is left out.
func splitIdentifiers(identifiers []commonmeta.Identifier, own string) (sameAs []string, identifier []string) {
	for _, i := range identifiers {
		value := strings.TrimSpace(i.Identifier)
		if value == "" || value == own {
			continue
		}
		if !strings.HasPrefix(value, "https://") && !strings.HasPrefix(value, "http://") {
			switch i.IdentifierType {
			case "Wikidata":
				value = "https://www.wikidata.org/wiki/" + value
			case "ISNI":
				value = "https://isni.org/isni/" + strings.ReplaceAll(value, " ", "")
			case "FundRef":
				value = "https://doi.org/10.13039/" + value
			case "ORCID":
				value = "https://orcid.org/" + value
			default:
				identifier = append(identifier, value)
				continue
			}
		}
		sameAs = append(sameAs, value)
	}
	return sameAs, identifier
}
