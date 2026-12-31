package commonmeta

import (
	"encoding/json/v2"
	"strings"

	"github.com/front-matter/commonmeta/jsonutils"
	"github.com/front-matter/commonmeta/utils"
)

// AddTitle adds a title. The first title without a type is the title of the
// work, all others are additional titles.
func (d *Data) AddTitle(title string, type_ string, language string) {
	if title == "" {
		return
	}
	if d.Title == "" && (type_ == "" || type_ == "MainTitle") {
		d.Title = title
		return
	}
	d.AdditionalTitles = append(d.AdditionalTitles, Title{
		Title:    title,
		Type:     oneOf(enum("work", "additional_titles", "type"), type_, "AlternativeTitle"),
		Language: language,
	})
}

// AddDescription adds a description. The first abstract is the description of
// the work, all others are additional descriptions.
func (d *Data) AddDescription(description string, type_ string, language string) {
	if description == "" {
		return
	}
	if d.Description == "" && type_ == "Abstract" {
		d.Description = description
		return
	}
	d.AdditionalDescriptions = append(d.AdditionalDescriptions, Description{
		Description: description,
		Type:        oneOf(enum("work", "additional_descriptions", "type"), type_, "Other"),
		Language:    language,
	})
}

// PromoteDescription uses the first additional description as description of
// the work if there is no abstract.
func (d *Data) PromoteDescription() {
	if d.Description == "" && len(d.AdditionalDescriptions) > 0 {
		d.Description = d.AdditionalDescriptions[0].Description
		d.AdditionalDescriptions = d.AdditionalDescriptions[1:]
	}
}

// NewIdentifier returns an identifier. Types the schema doesn't know are kept
// as scheme of an identifier with type Other.
func NewIdentifier(identifier string, type_ string) Identifier {
	switch type_ {
	case "Ark":
		type_ = "ARK"
	case "Crossref Funder ID", "CrossrefFunderID":
		type_ = "FundRef"
	}
	if t := oneOf(enum("identifier", "identifier_type"), type_, ""); t != "" {
		return Identifier{Identifier: identifier, IdentifierType: t}
	}
	return Identifier{Identifier: identifier, IdentifierType: "Other", Scheme: type_}
}

// Kind returns the type of the identifier, or its scheme if the schema has no
// type for it.
func (i Identifier) Kind() string {
	if i.IdentifierType == "Other" && i.Scheme != "" {
		return i.Scheme
	}
	return i.IdentifierType
}

// NewAffiliation returns an affiliation, with the type of its identifier. ROR
// IDs are expressed as URL.
func NewAffiliation(id string, name string, assertedBy string) Affiliation {
	a := Affiliation{Name: name, AssertedBy: NormalizeProvider(assertedBy)}
	if ror := utils.NormalizeROR(id); ror != "" {
		a.Identifier, a.IdentifierType = ror, "ROR"
	} else if id != "" {
		_, type_ := utils.ValidateID(id)
		if type_ == "Crossref Funder ID" {
			type_ = "FundRef"
		}
		a.Identifier = id
		a.IdentifierType = oneOf(enum("affiliation", "identifier_type"), type_, "Other")
	}
	return a
}

// NormalizeProvider returns the provider as spelled in the schema, e.g.
// Publisher for publisher. Unknown providers are Other.
func NormalizeProvider(provider string) string {
	if provider == "" {
		return ""
	}
	for _, p := range enum("provider") {
		if strings.EqualFold(p, provider) {
			return p
		}
	}
	return "Other"
}

// NewPerson returns a contributor that is a person. IDs other than ORCID are
// kept as identifiers.
func NewPerson(id string, givenName string, familyName string, name string, affiliations []Affiliation, roles ...string) Contributor {
	p := &Person{
		ID:           utils.NormalizeORCID(id),
		GivenName:    givenName,
		FamilyName:   familyName,
		Name:         name,
		Affiliations: affiliations,
	}
	if id != "" && p.ID == "" {
		_, type_ := utils.ValidateID(id)
		p.Identifiers = []Identifier{NewIdentifier(id, type_)}
	}
	return Contributor{Type: "Person", Person: p, Roles: roles}
}

// NewOrganization returns a contributor that is an organization.
func NewOrganization(id string, name string, roles ...string) Contributor {
	o := OrganizationWithID(id, name)
	return Contributor{Type: "Organization", Organization: &o, Roles: roles}
}

// OrganizationWithID returns an organization. IDs other than ROR are kept as
// identifiers.
func OrganizationWithID(id string, name string) Organization {
	o := Organization{ID: utils.NormalizeROR(id), Name: name}
	if id != "" && o.ID == "" {
		_, type_ := utils.ValidateID(id)
		o.Identifiers = []Identifier{NewIdentifier(id, type_)}
	}
	return o
}

// NewContributor returns a contributor of the given type. The schema has no
// affiliations for organizations.
func NewContributor(type_ string, id string, givenName string, familyName string, name string, affiliations []Affiliation, roles ...string) Contributor {
	if type_ == "Organization" {
		return NewOrganization(id, name, roles...)
	}
	return NewPerson(id, givenName, familyName, name, affiliations, roles...)
}

// ID returns the ORCID or ROR ID of the contributor.
func (c Contributor) ID() string {
	if c.Person != nil {
		return c.Person.ID
	}
	if c.Organization != nil {
		return c.Organization.ID
	}
	return ""
}

// Name returns the name of an organization, or the display name of a person.
func (c Contributor) Name() string {
	if c.Person != nil {
		return c.Person.Name
	}
	if c.Organization != nil {
		return c.Organization.Name
	}
	return ""
}

// GivenName returns the given name of a person.
func (c Contributor) GivenName() string {
	if c.Person != nil {
		return c.Person.GivenName
	}
	return ""
}

// FamilyName returns the family name of a person.
func (c Contributor) FamilyName() string {
	if c.Person != nil {
		return c.Person.FamilyName
	}
	return ""
}

// Affiliations returns the affiliations of a person.
func (c Contributor) Affiliations() []Affiliation {
	if c.Person != nil {
		return c.Person.Affiliations
	}
	return nil
}

// ContainerIdentifiers returns the identifiers of a container with a single
// identifier, or none if it is empty.
func ContainerIdentifiers(identifier string, type_ string) []ContainerIdentifier {
	if identifier == "" {
		return nil
	}
	return []ContainerIdentifier{{
		Identifier:     identifier,
		IdentifierType: oneOf(enum("container", "identifiers", "identifier_type"), type_, "Other"),
	}}
}

// Identifier returns the first identifier of the container with the given type,
// or the first identifier if no type is given.
func (c Container) Identifier(type_ string) string {
	for _, v := range c.Identifiers {
		if type_ == "" || v.IdentifierType == type_ {
			return v.Identifier
		}
	}
	return ""
}

// FormatReference returns the title and publication year of a reference as a
// string, for references without a formatted citation.
func FormatReference(title string, year string) string {
	if title == "" || year == "" {
		return title
	}
	return title + " (" + year + ")."
}

// FunderType returns the type of the funder ID, as named by DataCite.
func (f FundingReference) FunderType() string {
	if f.FunderID == "" {
		return ""
	}
	_, type_ := utils.ValidateID(f.FunderID)
	switch type_ {
	case "ROR", "Crossref Funder ID", "GRID", "ISNI":
		return type_
	}
	return "Other"
}

// UnmarshalJSON also reads the award_* fields, the names of the grant_* fields
// before version 1.0.12 of the schema.
func (f *FundingReference) UnmarshalJSON(b []byte) error {
	type plain FundingReference
	var v struct {
		plain
		AwardID     string `json:"award_id"`
		AwardTitle  string `json:"award_title"`
		AwardNumber string `json:"award_number"`
	}
	if err := json.Unmarshal(b, &v, jsonutils.External); err != nil {
		return err
	}
	*f = FundingReference(v.plain)
	if f.GrantID == "" {
		f.GrantID = v.AwardID
	}
	if f.GrantTitle == "" {
		f.GrantTitle = v.AwardTitle
	}
	if f.GrantNumber == "" {
		f.GrantNumber = v.AwardNumber
	}
	return nil
}
