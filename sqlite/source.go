package sqlite

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/front-matter/commonmeta/commonmeta"
	"github.com/front-matter/commonmeta/crossref"
	"github.com/front-matter/commonmeta/csl"
	"github.com/front-matter/commonmeta/datacite"
	"github.com/front-matter/commonmeta/jsonutils"
	"github.com/front-matter/commonmeta/orcid"
	"github.com/front-matter/commonmeta/ror"
	"github.com/front-matter/commonmeta/utils"

	"encoding/json/v2"
)

// ErrUnsupportedSource is returned for records from a source without a reader.
var ErrUnsupportedSource = errors.New("records from this source can't be converted")

// Source is where a record comes from. The numbers are part of the database
// format and shared with commonmeta-rs.
type Source int64

// Sources of records.
const (
	Crossref  Source = 1
	DataCite  Source = 2
	ROR       Source = 3
	ORCID     Source = 4
	Container Source = 5
	CSL       Source = 6
	ONIX      Source = 7
	JaLC      Source = 8
)

var sourceNames = []string{"", "crossref", "datacite", "ror", "orcid", "container", "csl", "onix", "jalc"}

// String returns the name of the source.
func (s Source) String() string {
	if s > 0 && int(s) < len(sourceNames) {
		return sourceNames[s]
	}
	return fmt.Sprintf("source %d", int64(s))
}

// ParseSource returns the source with this name. Names that are empty or
// commonmeta stand for all sources, which is 0.
func ParseSource(name string) (Source, error) {
	if name == "" || name == "commonmeta" {
		return 0, nil
	}
	if i := slices.Index(sourceNames, strings.TrimSuffix(name, "s")); i > 0 {
		return Source(i), nil
	}
	return 0, fmt.Errorf("unknown source %q, use one of %s", name, strings.Join(sourceNames[1:], ", "))
}

// mime is the media type of the metadata from the source.
func (s Source) mime() string {
	switch s {
	case ORCID:
		return "application/xml"
	case Container:
		return "application/vnd.commonmeta+json"
	case CSL:
		return "application/vnd.citationstyles.csl+json"
	}
	return "application/json"
}

// Entity converts the record to commonmeta. Affiliation names are matched with
// ROR if match is true, which needs network access.
func (r Record) Entity(match bool) (commonmeta.Entity, error) {
	var e commonmeta.Entity
	var work commonmeta.Data
	var err error
	switch r.Source {
	case Crossref:
		work, err = crossref.ReadRaw(r.Raw, match)
		e.Work = &work
	case DataCite:
		work, err = datacite.ReadRaw(r.Raw, match)
		e.Work = &work
	case CSL:
		work, err = csl.ReadRaw(r.Raw)
		e.Work = &work
	case ROR:
		var content ror.ROR
		if err = json.Unmarshal(r.Raw, &content, jsonutils.External); err == nil {
			org := ror.Read(content)
			e.Organization = &org
		}
	case ORCID:
		var person commonmeta.Person
		person, err = orcid.Read(r.Raw)
		e.Person = &person
	case Container:
		e, err = commonmeta.ReadEntity(r.Raw)
	default:
		err = fmt.Errorf("%s: %w", r.Source, ErrUnsupportedSource)
	}
	if err != nil {
		return commonmeta.Entity{}, fmt.Errorf("record %s: %w", r.PID, err)
	}
	return e, nil
}

// pid returns the identifier as used in the database, without resolver. It is
// empty if the identifier is not supported.
func pid(str string) string {
	id, kind := utils.ValidateID(str)
	switch kind {
	case "DOI", "Crossref Funder ID", "ROR":
		return strings.ToLower(id)
	case "ORCID":
		return id
	}
	return ""
}
