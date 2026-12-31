package commonmeta

import (
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/front-matter/commonmeta/dateutils"
	"github.com/front-matter/commonmeta/utils"
)

// datePattern is the pattern for dates in the commonmeta schema.
var datePattern = regexp.MustCompile(`^\d{4}(-\d{2}(-\d{2}(T\d{2}:\d{2}:\d{2}(\.\d+)?(Z|[+-]\d{2}:\d{2})?)?)?)?$`)

// relationTypes maps relation types used by other formats to the types in the
// commonmeta schema.
var relationTypes = map[string]string{
	"Reviews":           "IsReviewOf",
	"IsReviewedBy":      "HasReview",
	"IsCitedBy":         "IsReferencedBy",
	"IsPreviousVersion": "IsPreviousVersionOf",
}

// Normalize returns a copy of the work that conforms to the commonmeta schema.
// Optional values from the source that the schema doesn't allow, e.g. links that
// are not a valid URI, are left out, as they would invalidate the whole record.
func Normalize(d Data) Data {
	d.SchemaVersion = SchemaVersion
	d.Type = oneOf(enum("type"), d.Type, "Other")
	d.URL = uri(d.URL)
	d.Image = uri(d.Image)
	d.License.URL = uri(d.License.URL)
	d.Provider = NormalizeProvider(d.Provider)

	d.DatePublished = date(d.DatePublished)
	d.DateUpdated = date(d.DateUpdated)
	for _, v := range []*string{&d.Dates.Created, &d.Dates.Submitted, &d.Dates.Accepted,
		&d.Dates.Accessed, &d.Dates.Available, &d.Dates.Withdrawn, &d.Dates.Collected,
		&d.Dates.Valid, &d.Dates.Copyrighted, &d.Dates.Other, &d.Dates.Start, &d.Dates.End} {
		*v = date(*v)
	}

	d.ArchiveLocations = filter(d.ArchiveLocations, func(v *string) bool {
		return slices.Contains(enum("work", "archive_locations"), *v)
	})
	d.Container = normalizeContainer(d.Container)
	d.Contributors = filter(d.Contributors, normalizeContributor)
	d.Files = filter(d.Files, func(v *File) bool {
		v.URL = uri(v.URL)
		return v.URL != ""
	})
	d.FundingReferences = filter(d.FundingReferences, func(v *FundingReference) bool {
		v.FunderID = idURI(v.FunderID)
		v.GrantID = idURI(v.GrantID)
		return v.FunderID != "" || v.FunderName != "" || v.GrantNumber != "" || v.GrantTitle != ""
	})
	// the DOI of the work is already its id
	d.Identifiers = filter(d.Identifiers, func(v *Identifier) bool {
		if v.Scheme == "" {
			assertedBy := v.AssertedBy
			*v = NewIdentifier(v.Identifier, v.IdentifierType)
			v.AssertedBy = assertedBy
		}
		return v.Identifier != "" && (v.Identifier != d.ID || v.IdentifierType != "DOI")
	})
	d.Subjects = filter(d.Subjects, func(v *Subject) bool { return v.Subject != "" })

	// works that are cited are references, the schema has no relation type for them
	references := slices.Clone(d.References)
	d.Relations = filter(d.Relations, func(v *Relation) bool {
		v.ID = idURI(v.ID)
		if v.ID == "" {
			return false
		}
		if v.Type == "Cites" || v.Type == "References" {
			if !slices.ContainsFunc(references, func(r Reference) bool { return r.ID == v.ID }) {
				references = append(references, Reference{ID: v.ID})
			}
			return false
		}
		if t := relationTypes[v.Type]; t != "" {
			v.Type = t
		}
		v.Type = oneOf(enum("work", "relations", "type"), v.Type, "Other")
		return true
	})
	d.References = filter(references, func(v *Reference) bool {
		v.ID = idURI(v.ID)
		v.Type = oneOf(enum("type"), v.Type, "")
		v.AssertedBy = NormalizeProvider(v.AssertedBy)
		return v.ID != "" || v.Key != "" || v.Reference != ""
	})
	return d
}

func normalizeContainer(c Container) Container {
	if c.Type != "" {
		c.Type = oneOf(enum("container", "type"), c.Type, "Other")
	}
	c.Image = uri(c.Image)
	c.URL = uri(c.URL)
	if c.License != nil {
		license := *c.License
		license.URL = uri(license.URL)
		c.License = &license
		if license == (License{}) {
			c.License = nil
		}
	}
	c.Identifiers = filter(c.Identifiers, func(v *ContainerIdentifier) bool {
		v.IdentifierType = oneOf(enum("container", "identifiers", "identifier_type"), v.IdentifierType, "Other")
		return v.Identifier != ""
	})
	return c
}

func normalizeContributor(c *Contributor) bool {
	var roles []string
	for _, v := range c.Roles {
		roles = append(roles, oneOf(enum("contributor_role"), v, "Other"))
	}
	c.Roles = utils.DedupeSlice(roles)
	switch {
	case c.Type == "Person" && c.Person != nil:
		p := *c.Person
		p.Affiliations = filter(p.Affiliations, func(a *Affiliation) bool {
			return a.Identifier != "" || a.Name != ""
		})
		c.Person = &p
		c.Organization = nil
		return p.ID != "" || p.Name != "" || p.GivenName != "" || p.FamilyName != ""
	case c.Type == "Organization" && c.Organization != nil:
		c.Person = nil
		return c.Organization.ID != "" || c.Organization.Name != ""
	}
	return false
}

// filter returns a new slice with the items that keep reports true for. The
// items are copies that keep may change.
func filter[T any](items []T, keep func(*T) bool) []T {
	var result []T
	for _, v := range items {
		if keep(&v) {
			result = append(result, v)
		}
	}
	return result
}

// uriEscaper escapes characters that links often contain, but a URI can't.
var uriEscaper = strings.NewReplacer(" ", "%20", `"`, "%22", `\`, "%5C", "<", "%3C", ">", "%3E")

// uri returns the value if it is a valid absolute URI, otherwise an empty string.
func uri(value string) string {
	value = uriEscaper.Replace(strings.TrimSpace(value))
	u, err := url.Parse(value)
	if err != nil || u.Scheme == "" {
		return ""
	}
	return value
}

// idURI returns an identifier as URI, e.g. for a DOI without resolver.
func idURI(id string) string {
	if v := uri(id); v != "" {
		return v
	}
	if v := uri(utils.NormalizeID(id)); v != "" {
		return v
	}
	return uri(utils.NormalizeOrganizationID(id))
}

// date returns the date in a format allowed by the schema, or an empty string.
func date(value string) string {
	if value == "" || datePattern.MatchString(value) {
		return value
	}
	if parsed := dateutils.ParseDateTime(value); datePattern.MatchString(parsed) {
		return parsed
	}
	return ""
}
