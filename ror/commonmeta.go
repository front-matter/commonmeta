package ror

import (
	"bytes"
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/front-matter/commonmeta/commonmeta"
	"github.com/front-matter/commonmeta/jsonutils"
	"github.com/front-matter/commonmeta/utils"
)

// identifierTypes maps ROR external ID types to Commonmeta identifier types.
var identifierTypes = map[string]string{
	"fundref":  "FundRef",
	"grid":     "GRID",
	"isni":     "ISNI",
	"wikidata": "Wikidata",
}

// relationTypes maps ROR relationship types to Commonmeta relation types.
var relationTypes = map[string]string{
	"child":   "HasPart",
	"parent":  "IsPartOf",
	"related": "IsRelatedTo",
}

// Load loads the metadata for a single organization from a JSON file in ROR
// format. If the file has a list, this is the first organization.
func Load(filename string) (ROR, error) {
	if path.Ext(filename) != ".json" {
		return ROR{}, errors.New("invalid file extension")
	}
	b, err := os.ReadFile(filename)
	if err != nil {
		return ROR{}, fmt.Errorf("reading ror file: %w", err)
	}
	if bytes.HasPrefix(bytes.TrimSpace(b), []byte("[")) {
		list, err := LoadAllFromBytes(b, ".json")
		if err != nil {
			return ROR{}, err
		}
		if len(list) == 0 {
			return ROR{}, errors.New("no organization found in file")
		}
		return list[0], nil
	}
	var data ROR
	if err := json.Unmarshal(b, &data, jsonutils.External); err != nil {
		return ROR{}, fmt.Errorf("parsing ror: %w", err)
	}
	if data.ID == "" {
		return ROR{}, errors.New("no organization found in file")
	}
	return data, nil
}

// Read converts ROR metadata to a Commonmeta organization.
func Read(data ROR) commonmeta.Organization {
	org := commonmeta.Organization{
		ID:          utils.NormalizeROR(data.ID),
		Name:        GetDisplayName(data),
		Status:      data.Status,
		Established: data.Established,
		DateUpdated: data.Admin.LastModified.Date,
		AssertedBy:  "ROR",
	}
	for _, t := range data.Types {
		org.Types = append(org.Types, strings.ToLower(t))
	}
	for _, n := range data.Names {
		if n.Value == "" || n.Value == org.Name || slices.Contains(n.Types, "ror_display") {
			continue
		}
		if slices.Contains(n.Types, "acronym") && org.Acronym == "" {
			org.Acronym = n.Value
		}
		if slices.Contains(n.Types, "alias") || slices.Contains(n.Types, "label") {
			org.AdditionalNames = append(org.AdditionalNames, n.Value)
		}
	}
	for _, id := range data.ExternalIDs {
		value := id.Preferred
		if value == "" && len(id.All) > 0 {
			value = id.All[0]
		}
		if type_ := identifierTypes[strings.ToLower(id.Type)]; type_ != "" && value != "" {
			org.Identifiers = append(org.Identifiers, commonmeta.Identifier{Identifier: value, IdentifierType: type_})
		}
	}
	for _, l := range data.Links {
		if l.Value != "" {
			org.URLs = append(org.URLs, commonmeta.NamedURL{Name: l.Type, URL: l.Value})
		}
	}
	for i, l := range data.Locations {
		if i == 0 {
			org.Country = l.GeonamesDetails.CountryCode
		}
		if l.GeonamesDetails.Lat != 0 || l.GeonamesDetails.Lng != 0 {
			org.GeoLocations = append(org.GeoLocations, geoLocation(l))
		}
	}
	for _, r := range data.Relationships {
		id := utils.NormalizeROR(r.ID)
		if id == "" {
			continue
		}
		type_ := relationTypes[strings.ToLower(r.Type)]
		if type_ == "" {
			type_ = "Other"
		}
		org.Relations = append(org.Relations, commonmeta.Relation{ID: id, Type: type_, Name: r.Label})
	}
	return org
}

// ReadAll converts a list of ROR metadata to Commonmeta organizations.
func ReadAll(list []ROR) []commonmeta.Entity {
	entities := make([]commonmeta.Entity, len(list))
	for i, data := range list {
		org := Read(data)
		entities[i].Organization = &org
	}
	return entities
}

func geoLocation(l Location) commonmeta.GeoLocation {
	d := l.GeonamesDetails
	names := []string{d.Name, d.CountrySubdivisionName, d.CountryName}
	if d.CountrySubdivisionName == d.Name {
		names[1] = ""
	}
	names = slices.DeleteFunc(names, func(s string) bool { return s == "" })
	g := commonmeta.GeoLocation{
		Place:          strings.Join(names, ", "),
		PointLatitude:  &d.Lat,
		PointLongitude: &d.Lng,
	}
	if l.GeonamesID != 0 {
		g.ID = "https://www.geonames.org/" + strconv.Itoa(l.GeonamesID)
	}
	return g
}
