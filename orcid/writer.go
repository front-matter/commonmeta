package orcid

import (
	"encoding/json/v2"
	"fmt"
	"strings"

	"github.com/front-matter/commonmeta/commonmeta"
	"github.com/front-matter/commonmeta/utils"
)

const public = "public"

// outIdentifierTypes maps identifier types to the names used by ORCID.
var outIdentifierTypes = map[string]string{
	"ScopusID": "Scopus Author ID",
}

// Write writes a person as ORCID record, in the JSON format of the ORCID API
// version 3.0. The record only has information that is supported by commonmeta.
func Write(p commonmeta.Person) ([]byte, error) {
	r, err := newRecord(p)
	if err != nil {
		return nil, err
	}
	output, err := json.Marshal(r)
	if err != nil {
		return nil, fmt.Errorf("writing ORCID record: %w", err)
	}
	return output, nil
}

// WriteAll writes a list of persons as ORCID records.
func WriteAll(persons []commonmeta.Person) ([]byte, error) {
	list := make([]record, len(persons))
	for i, p := range persons {
		var err error
		if list[i], err = newRecord(p); err != nil {
			return nil, fmt.Errorf("person %d: %w", i, err)
		}
	}
	output, err := json.Marshal(list)
	if err != nil {
		return nil, fmt.Errorf("writing ORCID records: %w", err)
	}
	return output, nil
}

func newRecord(p commonmeta.Person) (record, error) {
	var r record
	id, ok := utils.ValidateORCID(p.ID)
	if !ok {
		return r, fmt.Errorf("writing ORCID record: person %q has no ORCID iD", p.ID)
	}
	path := "/" + id
	r.Identifier.URI = "https://orcid.org/" + id
	r.Identifier.Path = id
	r.Identifier.Host = "orcid.org"
	r.Path = path

	v := &r.Person
	v.Path = path + "/person"
	v.OtherNames.Path = path + "/other-names"
	v.URLs.Path = path + "/researcher-urls"
	v.Addresses.Path = path + "/address"
	v.ExternalIDs.Path = path + "/external-identifiers"
	v.Modified = timestamp(p.DateUpdated)
	v.Name = &name{
		GivenNames: value(p.GivenName),
		FamilyName: value(p.FamilyName),
		CreditName: value(p.Name),
		Visibility: public,
		Path:       id,
	}
	for _, s := range p.AdditionalNames {
		v.OtherNames.Items = append(v.OtherNames.Items, content{Content: s, Visibility: public})
	}
	if p.Description != "" {
		v.Biography = &content{Content: p.Description, Visibility: public}
	}
	for _, u := range p.URLs {
		v.URLs.Items = append(v.URLs.Items, researcherURL{Name: u.Name, URL: value(u.URL), Visibility: public})
	}
	if p.Country != "" {
		v.Addresses.Items = []address{{Country: value(p.Country), Visibility: public}}
	}
	for _, i := range p.Identifiers {
		kind := i.Kind()
		if s, ok := outIdentifierTypes[kind]; ok {
			kind = s
		}
		v.ExternalIDs.Items = append(v.ExternalIDs.Items, externalID{Type: kind, Value: i.Identifier, Relationship: "self", Visibility: public})
	}

	r.Activities.Path = path + "/activities"
	r.Activities.Employments.Path = path + "/employments"
	r.Activities.Educations.Path = path + "/educations"
	for _, a := range p.Affiliations {
		if a.Name == "" {
			continue // the name is required by ORCID
		}
		s := newSummary(a)
		degree, hasDegree := strings.CutPrefix(a.Role, educationRole+": ")
		if hasDegree || a.Role == educationRole {
			s.Role = ""
			if hasDegree {
				s.Role = degree
			}
			r.Activities.Educations.Groups = append(r.Activities.Educations.Groups, group{Summaries: []groupItem{{Education: &s}}})
		} else {
			r.Activities.Employments.Groups = append(r.Activities.Employments.Groups, group{Summaries: []groupItem{{Employment: &s}}})
		}
	}
	return r, nil
}

func newSummary(a commonmeta.Affiliation) summary {
	s := summary{
		Role:         a.Role,
		Start:        newDate(a.StartDate),
		End:          newDate(a.EndDate),
		Organization: organization{Name: a.Name},
		Visibility:   public,
	}
	source := strings.ToUpper(a.IdentifierType)
	if a.Identifier != "" && organizationSources[source] != "" {
		s.Organization.Disambiguated = &disambiguated{Identifier: a.Identifier, Source: source}
	}
	return s
}

func newDate(str string) *fuzzyDate {
	if str == "" {
		return nil
	}
	date, _, _ := strings.Cut(str, "T")
	parts := append(strings.SplitN(date, "-", 3), "", "")
	return &fuzzyDate{Year: value(parts[0]), Month: value(parts[1]), Day: value(parts[2])}
}
