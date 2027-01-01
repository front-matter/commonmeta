// Package schemaorg converts Schema.org metadata to/from the commonmeta metadata format.
package schemaorg

import (
	"cmp"
	"encoding/json/v2"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/front-matter/commonmeta/commonmeta"
	"github.com/front-matter/commonmeta/doiutils"
)

// Convert converts commonmeta metadata to Schema.org metadata.
func Convert(data commonmeta.Data) (Schemaorg, error) {
	var schemaorg Schemaorg

	schemaorg.Context = "https://schema.org"
	schemaorg.ID = data.ID
	schemaorg.Type = cmp.Or(commonmeta.CMToSOMappings[data.Type], "CreativeWork")

	schemaorg.AdditionalType = data.AdditionalType
	if len(data.Contributors) > 0 {
		for _, c := range data.Contributors {
			if slices.Contains(c.Roles, "Author") {
				if c.Type == "Person" {
					schemaorg.Author = append(schemaorg.Author, Contributor{
						ID:          c.ID(),
						Type:        "Person",
						GivenName:   c.GivenName(),
						FamilyName:  c.FamilyName(),
						Affiliation: affiliation(c),
					})
				} else if c.Type == "Organization" {
					schemaorg.Author = append(schemaorg.Author, Contributor{
						ID:   c.ID(),
						Type: "Organization",
						Name: c.Name(),
					})
				}
			} else if slices.Contains(c.Roles, "Editor") {
				if c.Type == "Person" {
					schemaorg.Editor = append(schemaorg.Editor, Editor{
						ID:          c.ID(),
						Type:        "Person",
						GivenName:   c.GivenName(),
						FamilyName:  c.FamilyName(),
						Affiliation: affiliation(c),
					})
				} else if c.Type == "Organization" {
					schemaorg.Editor = append(schemaorg.Editor, Editor{
						ID:   c.ID(),
						Type: "Organization",
						Name: c.Name(),
					})
				}
			}
		}
	}

	if len(data.References) > 0 {
		for _, reference := range data.References {
			if reference.ID != "" {
				t := "CreativeWork"
				if reference.Type == "JournalArticle" {
					t = "ScholarlyArticle"
				}
				schemaorg.Citation = append(schemaorg.Citation, Citation{
					ID:   reference.ID,
					Type: t,
					Name: reference.Reference,
				})
			}
		}
	}

	if data.Type != "Dataset" {
		schemaorg.IsPartOf = isPartOf(data.Container)
	} else if id := data.Container.Identifier(""); id != "" || data.Container.Title != "" {
		schemaorg.IncludedInDataCatalog = DataCatalog{
			ID:   id,
			Type: "DataCatalog",
			Name: data.Container.Title,
		}
	}

	schemaorg.DateCreated = data.Dates.Created
	schemaorg.DatePublished = data.DatePublished
	schemaorg.DateModified = data.DateUpdated
	schemaorg.Description = data.Description
	var mediaObjects []MediaObject
	if len(data.Files) > 0 {
		for _, file := range data.Files {
			var size string
			if file.Size > 0 {
				size = strconv.Itoa(file.Size)
			}
			mediaObjects = append(mediaObjects, MediaObject{
				Type:           "MediaObject",
				ContentURL:     file.URL,
				EncodingFormat: file.MimeType,
				Name:           file.Key,
				SHA256:         file.Checksum,
				Size:           size,
			})
		}
	}
	if data.Type == "Dataset" {
		schemaorg.Distribution = mediaObjects
	} else {
		schemaorg.Encoding = mediaObjects
	}

	if len(data.Identifiers) > 0 {
		for _, identifier := range data.Identifiers {
			schemaorg.Identifier = append(schemaorg.Identifier, identifier.Identifier)
		}
	}
	schemaorg.Image = data.Image
	schemaorg.InLanguage = data.Language
	if len(data.Subjects) > 0 {
		var keywords []string
		for _, subject := range data.Subjects {
			if subject.Subject != "" {
				keywords = append(keywords, subject.Subject)
			}
		}
		schemaorg.Keywords = strings.Join(keywords[:], ", ")
	}
	schemaorg.License = data.License.URL
	schemaorg.Name = data.Title
	schemaorg.PageStart = data.Container.FirstPage
	schemaorg.PageEnd = data.Container.LastPage
	if data.Provider != "" {
		schemaorg.Provider = Provider{Type: "Organization", Name: data.Provider}
	}
	if data.Publisher.Name != "" {
		schemaorg.Publisher = Publisher{Type: "Organization", Name: data.Publisher.Name}
	}
	schemaorg.URL = data.URL
	schemaorg.Version = data.Version

	return schemaorg, nil
}

// affiliation returns the first affiliation of a contributor, or the zero value
// if there is none.
func affiliation(c commonmeta.Contributor) Organization {
	affiliations := c.Affiliations()
	if len(affiliations) == 0 || affiliations[0].Name == "" && affiliations[0].Identifier == "" {
		return Organization{}
	}
	return Organization{
		ID:   affiliations[0].Identifier,
		Type: "Organization",
		Name: affiliations[0].Name,
	}
}

// isPartOf returns the journal, blog or other container of a work, or the zero
// value if there is none. Schema.org has types for journals and blogs, the
// additionalType names the others.
func isPartOf(container commonmeta.Container) CreativeWork {
	work := CreativeWork{
		ID:   doiutils.NormalizeDOI(container.Identifier("DOI")),
		Name: container.Title,
		ISSN: container.Identifier("ISSN"),
		URL:  container.URL,
	}
	if work == (CreativeWork{}) {
		return work
	}
	switch container.Type {
	case "Journal", "Periodical":
		work.Type = "Periodical"
	case "Blog":
		work.Type = "Blog"
	default:
		work.Type = "CreativeWork"
		work.AdditionalType = container.Type
	}
	// the platform of a blog is the service behind it
	if container.Platform != "" {
		work.Provider = Provider{Type: "Organization", Name: container.Platform}
	}
	return work
}

// Write writes schemaorg metadata.
func Write(data commonmeta.Data) ([]byte, error) {
	schemaorg, err := Convert(data)
	if err != nil {
		fmt.Println(err)
	}
	output, err := json.Marshal(schemaorg)
	return output, err
}

// WriteAll writes a list of schemaorg metadata.
func WriteAll(list []commonmeta.Data) ([]byte, error) {
	var schemaorgList []Schemaorg
	for _, data := range list {
		csl, err := Convert(data)
		if err != nil {
			fmt.Println(err)
		}
		schemaorgList = append(schemaorgList, csl)
	}
	output, err := json.Marshal(schemaorgList)
	return output, err
}
