package cmd

import (
	"errors"
	"fmt"

	"github.com/front-matter/commonmeta/commonmeta"
	"github.com/front-matter/commonmeta/inveniordm"
	"github.com/front-matter/commonmeta/orcid"
	"github.com/front-matter/commonmeta/schemaorg"
)

// errEntityFormat is returned for output formats that only support works.
var errEntityFormat = errors.New("format doesn't support persons, organizations or containers")

// cslAgencies are the sources that are read as CSL from the DOI resolver. These
// are the DOI registration agencies without their own reader, in lower case.
var cslAgencies = []string{"csl", "jalc", "medra", "op"}

// loadEntity loads the first work in a commonmeta file, or the first person,
// organization or container if there is no work.
func loadEntity(filename string) (commonmeta.Data, commonmeta.Entity, error) {
	entities, err := commonmeta.LoadEntities(filename)
	if err != nil {
		return commonmeta.Data{}, commonmeta.Entity{}, err
	}
	if works := commonmeta.Works(entities); len(works) > 0 {
		return works[0], commonmeta.Entity{}, nil
	}
	if len(entities) == 0 {
		return commonmeta.Data{}, commonmeta.Entity{}, errors.New("no metadata found in file")
	}
	return commonmeta.Data{}, entities[0], nil
}

// isORCID reports whether the input format has persons from ORCID.
func isORCID(from string) bool {
	return from == "orcid" || from == "orcid_xml"
}

// loadPersons loads persons from a file with ORCID records.
func loadPersons(filename string) ([]commonmeta.Entity, error) {
	persons, err := orcid.LoadAll(filename)
	if err != nil {
		return nil, err
	}
	entities := make([]commonmeta.Entity, len(persons))
	for i := range persons {
		entities[i].Person = &persons[i]
	}
	return entities, nil
}

// writeEntity writes a person, organization or container.
func writeEntity(e commonmeta.Entity, to string) ([]byte, error) {
	switch {
	case to == "commonmeta":
		return commonmeta.WriteEntity(e)
	case to == "schemaorg":
		return schemaorg.WriteEntity(e)
	case to == "inveniordm" && e.Person != nil:
		return inveniordm.WriteName(*e.Person)
	case to == "orcid" && e.Person != nil:
		return orcid.Write(*e.Person)
	}
	return nil, fmt.Errorf("%s: %w", to, errEntityFormat)
}

// canWriteEntities reports whether the output format supports all entities.
func canWriteEntities(entities []commonmeta.Entity, to string) bool {
	switch to {
	case "commonmeta", "schemaorg":
		return true
	case "inveniordm", "orcid":
		for _, e := range entities {
			if e.Person == nil {
				return false
			}
		}
		return true
	}
	return false
}

// writeEntities writes a list of works, persons, organizations and containers.
func writeEntities(entities []commonmeta.Entity, to string, extension string) ([]byte, error) {
	switch to {
	case "commonmeta":
		return commonmeta.WriteEntities(entities, extension)
	case "schemaorg":
		return schemaorg.WriteEntities(entities)
	case "inveniordm", "orcid":
		var persons []commonmeta.Person
		for _, e := range entities {
			persons = append(persons, *e.Person)
		}
		if to == "orcid" {
			return orcid.WriteAll(persons)
		}
		return inveniordm.WriteNames(persons)
	}
	return nil, fmt.Errorf("%s: %w", to, errEntityFormat)
}
