// Package containers reads journals, blogs, repositories and other containers
// of works from OpenAlex, Crossref and DataCite.
package containers

import (
	"regexp"
	"slices"
	"strings"

	"github.com/front-matter/commonmeta/commonmeta"
	"github.com/front-matter/commonmeta/doiutils"
	"github.com/front-matter/commonmeta/utils"
)

// Types of identifiers for containers.
const (
	OpenAlex = "OpenAlex"
	ISSN     = "ISSN"
	ISBN     = "ISBN"
	DOI      = "DOI"
	DataCite = "DataCite"
	Wikidata = "Wikidata"
)

const openAlexPrefix = "https://openalex.org/"

var (
	sourcePattern = regexp.MustCompile(`^S\d+$`)
	clientPattern = regexp.MustCompile(`^[a-z][a-z0-9]*(\.[a-z0-9]+)+$`)
	filePattern   = regexp.MustCompile(`\.(bib|cff|csv|gz|json|jsonl|parquet|ris|sqlite|sqlite3|txt|xml|yaml|yml|zip|zst)$`)
)

// ParseIdentifier returns the identifier as used in container metadata, and its
// type. Supported are OpenAlex source IDs (S4306400194), ISSN, ISBN, DOI and
// DataCite client IDs (cern.zenodo), as URL or with a prefix such as issn: where
// this is common. The type is empty if the identifier is not supported.
func ParseIdentifier(str string) (id string, type_ string) {
	str = strings.TrimSpace(str)
	source := strings.TrimPrefix(strings.TrimPrefix(str, openAlexPrefix), "https://api.openalex.org/sources/")
	if sourcePattern.MatchString(source) {
		return openAlexPrefix + source, OpenAlex
	}
	if issn, ok := utils.ValidateISSN(trimScheme(str, "issn:")); ok {
		return strings.ToUpper(issn), ISSN
	}
	if doi, ok := doiutils.ValidateDOI(str); ok {
		return "https://doi.org/" + strings.ToLower(doi), DOI
	}
	if isbn := normalizeISBN(trimScheme(str, "isbn:")); isbn != "" {
		return isbn, ISBN
	}
	client := trimScheme(str, "datacite:")
	if clientPattern.MatchString(client) && !filePattern.MatchString(client) {
		return client, DataCite
	}
	return "", ""
}

// IsIdentifier reports whether this is an identifier that only containers have,
// which excludes DOIs.
func IsIdentifier(str string) bool {
	_, type_ := ParseIdentifier(str)
	return type_ != "" && type_ != DOI
}

func trimScheme(str string, scheme string) string {
	if len(str) > len(scheme) && strings.EqualFold(str[:len(scheme)], scheme) {
		return strings.TrimSpace(str[len(scheme):])
	}
	return str
}

// normalizeISBN returns the ISBN without hyphens, or an empty string if it is
// not valid.
func normalizeISBN(str string) string {
	isbn := strings.ToUpper(strings.NewReplacer("-", "", " ", "").Replace(str))
	sum := 0
	for i, c := range isbn {
		digit := int(c - '0')
		if c == 'X' && len(isbn) == 10 && i == 9 {
			digit = 10
		} else if c < '0' || c > '9' {
			return ""
		}
		switch {
		case len(isbn) == 10:
			sum += digit * (10 - i)
		case i%2 == 1:
			sum += digit * 3
		default:
			sum += digit
		}
	}
	switch {
	case len(isbn) == 10 && sum%11 == 0:
		return isbn
	case len(isbn) == 13 && sum%10 == 0 && (strings.HasPrefix(isbn, "978") || strings.HasPrefix(isbn, "979")):
		return isbn
	}
	return ""
}

// IsContainer reports whether the metadata for a DOI describe a container, for
// example a journal. A single book is a work.
func IsContainer(work commonmeta.Data) bool {
	switch work.Type {
	case "Blog", "BookSeries", "Journal", "Periodical", "Proceedings", "ProceedingsSeries", "Series":
		return true
	}
	return false
}

// hasISSN reports whether the ISSN is that of the container. In books and
// proceedings it is the ISSN of the series.
func hasISSN(type_ string) bool {
	return type_ != "Book" && type_ != "Proceedings"
}

// FromWork returns the container that is described by the metadata for a DOI.
func FromWork(work commonmeta.Data) commonmeta.Container {
	c := commonmeta.Container{
		Type:        work.Type,
		Title:       work.Title,
		Description: work.Description,
		Language:    work.Language,
		URL:         work.URL,
	}
	c.Identifiers = addIdentifier(c.Identifiers, work.ID, DOI)
	for _, i := range work.Identifiers {
		if i.IdentifierType != "Other" && (i.IdentifierType != ISSN || hasISSN(work.Type)) {
			c.Identifiers = addIdentifier(c.Identifiers, i.Identifier, i.IdentifierType)
		}
	}
	if hasISSN(work.Type) {
		// the Crossref reader has the ISSN of a journal here
		c.Identifiers = addIdentifier(c.Identifiers, work.Container.Identifier(ISSN), ISSN)
	}
	if work.Publisher.ID != "" || work.Publisher.Name != "" {
		c.Publisher = &commonmeta.ContainerPublisher{ID: work.Publisher.ID, Name: work.Publisher.Name}
	}
	return fixType(c)
}

func addIdentifier(list []commonmeta.ContainerIdentifier, id string, type_ string) []commonmeta.ContainerIdentifier {
	id = strings.TrimSpace(id)
	if type_ == ISSN {
		id = strings.ToUpper(id)
	}
	if id == "" || slices.ContainsFunc(list, func(i commonmeta.ContainerIdentifier) bool { return strings.EqualFold(i.Identifier, id) }) {
		return list
	}
	return append(list, commonmeta.ContainerIdentifier{Identifier: id, IdentifierType: type_})
}

// fixType corrects the type of the Front Matter blog, which is registered as
// journal with Crossref and OpenAlex.
func fixType(c commonmeta.Container) commonmeta.Container {
	if c.Publisher != nil && c.Publisher.Name == "Front Matter" {
		c.Type = "Blog"
	}
	return c
}

// Different reports whether two containers are not the same, even if they have
// an ISSN or DOI in common: they have other IDs from OpenAlex or DataCite.
func Different(a commonmeta.Container, b commonmeta.Container) bool {
	for _, type_ := range []string{OpenAlex, DataCite} {
		if a.Identifier(type_) != "" && b.Identifier(type_) != "" && shared(a, b, type_) == 0 {
			return true
		}
	}
	return false
}

// Shared returns the number of identifiers that two containers have in common.
func Shared(a commonmeta.Container, b commonmeta.Container) int {
	return shared(a, b, "")
}

func shared(a commonmeta.Container, b commonmeta.Container, type_ string) int {
	count := 0
	for _, i := range a.Identifiers {
		if type_ != "" && i.IdentifierType != type_ {
			continue
		}
		if slices.ContainsFunc(b.Identifiers, func(j commonmeta.ContainerIdentifier) bool { return strings.EqualFold(i.Identifier, j.Identifier) }) {
			count++
		}
	}
	return count
}

// Merge combines the metadata for the same container from two sources. All
// identifiers are kept, other metadata from the second source are only used if
// the first source doesn't have them.
func Merge(c commonmeta.Container, other commonmeta.Container) commonmeta.Container {
	c.Identifiers = slices.Clone(c.Identifiers)
	for _, i := range other.Identifiers {
		c.Identifiers = addIdentifier(c.Identifiers, i.Identifier, i.IdentifierType)
	}
	for _, v := range []struct {
		to   *string
		from string
	}{
		{&c.Type, other.Type},
		{&c.Title, other.Title},
		{&c.Description, other.Description},
		{&c.Language, other.Language},
		{&c.Country, other.Country},
		{&c.Platform, other.Platform},
		{&c.Image, other.Image},
		{&c.URL, other.URL},
		{&c.DateUpdated, other.DateUpdated},
	} {
		if *v.to == "" {
			*v.to = v.from
		}
	}
	if len(c.AdditionalTitles) == 0 {
		c.AdditionalTitles = other.AdditionalTitles
	}
	if c.Publisher == nil {
		c.Publisher = other.Publisher
	}
	if c.License == nil {
		c.License = other.License
	}
	return fixType(c)
}
