// Package ris converts commonmeta metadata to the RIS format.
package ris

import (
	"bytes"
	"slices"
	"strings"

	"github.com/front-matter/commonmeta/commonmeta"
	"github.com/front-matter/commonmeta/doiutils"
)

// CMToRISMappings maps Commonmeta types to RIS types. Types that are not
// included are GEN (generic) in RIS.
var CMToRISMappings = map[string]string{
	"Audiovisual":           "VIDEO",
	"BlogPost":              "BLOG",
	"Book":                  "BOOK",
	"BookChapter":           "CHAP",
	"Collection":            "CTLG",
	"Dataset":               "DATA",
	"Dissertation":          "THES",
	"Document":              "GEN",
	"Entry":                 "DICT",
	"Erratum":               "JOUR",
	"Event":                 "GEN",
	"Figure":                "FIGURE",
	"Image":                 "FIGURE",
	"JournalArticle":        "JOUR",
	"LegalDocument":         "GEN",
	"Manuscript":            "GEN",
	"Map":                   "MAP",
	"Patent":                "PAT",
	"Performance":           "GEN",
	"PersonalCommunication": "PCOMM",
	"Preprint":              "RPRT",
	"Proceedings":           "CONF",
	"ProceedingsArticle":    "CPAPER",
	"Report":                "RPRT",
	"Retraction":            "JOUR",
	"Review":                "GEN",
	"Software":              "COMP",
	"Sound":                 "SOUND",
	"Standard":              "STAND",
	"WebPage":               "WEB",
}

// Write writes a work as RIS record. Lines end with CRLF, as required by the format.
func Write(data commonmeta.Data) ([]byte, error) {
	var b bytes.Buffer
	// a value is a single line, as a line break could start a new tag
	field := func(tag, value string) {
		if value = strings.Join(strings.Fields(value), " "); value != "" {
			b.WriteString(tag + "  - " + value + "\r\n")
		}
	}

	type_ := CMToRISMappings[data.Type]
	if type_ == "" {
		type_ = "GEN"
	}
	field("TY", type_)
	field("T1", data.Title)
	field("T2", data.Container.Title)
	for _, c := range data.Contributors {
		if slices.Contains(c.Roles, "Author") {
			field("AU", name(c))
		}
	}
	field("DO", doi(data))
	field("UR", data.URL)
	field("AB", data.Description)
	for _, s := range data.Subjects {
		field("KW", s.Subject)
	}
	field("PY", data.DatePublished[:min(4, len(data.DatePublished))])
	field("PB", data.Publisher.Name)
	field("LA", data.Language)
	field("VL", data.Container.Volume)
	field("IS", data.Container.Issue)
	field("SP", data.Container.FirstPage)
	field("EP", data.Container.LastPage)
	b.WriteString("ER  - \r\n")
	return b.Bytes(), nil
}

// WriteAll writes a list of works as RIS records.
func WriteAll(list []commonmeta.Data) ([]byte, error) {
	var output []byte
	for _, data := range list {
		record, err := Write(data)
		if err != nil {
			return nil, err
		}
		output = append(output, record...)
	}
	return output, nil
}

// name returns the name of a contributor, with the family name first.
func name(c commonmeta.Contributor) string {
	switch {
	case c.FamilyName() != "" && c.GivenName() != "":
		return c.FamilyName() + ", " + c.GivenName()
	case c.FamilyName() != "":
		return c.FamilyName()
	case c.GivenName() != "":
		return c.GivenName()
	}
	return c.Name()
}

// doi returns the DOI of a work without resolver.
func doi(data commonmeta.Data) string {
	for _, i := range data.Identifiers {
		if i.IdentifierType == "DOI" {
			if doi, ok := doiutils.ValidateDOI(i.Identifier); ok {
				return doi
			}
		}
	}
	doi, _ := doiutils.ValidateDOI(data.ID)
	return doi
}
