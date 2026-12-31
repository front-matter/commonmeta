package inveniordm

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"strings"

	"github.com/front-matter/commonmeta/commonmeta"
	"github.com/front-matter/commonmeta/utils"
)

// ErrNoORCID is returned for persons without ORCID, which is the ID in the
// InvenioRDM names vocabulary.
var ErrNoORCID = errors.New("person has no ORCID")

// nameEntry is an entry in the InvenioRDM names vocabulary.
type nameEntry struct {
	ID           string            `json:"id"`
	Name         string            `json:"name,omitempty"`
	GivenName    string            `json:"given_name,omitempty"`
	FamilyName   string            `json:"family_name,omitempty"`
	Identifiers  []nameIdentifier  `json:"identifiers,omitempty"`
	Affiliations []nameAffiliation `json:"affiliations,omitempty"`
	Description  string            `json:"description,omitempty"`
}

type nameIdentifier struct {
	Identifier string `json:"identifier"`
}

// nameAffiliation has the dates of an employment, which InvenioRDM moves to a
// separate list on import.
type nameAffiliation struct {
	ID        string `json:"id,omitempty"`
	Name      string `json:"name,omitempty"`
	StartDate string `json:"start_date,omitempty"`
	EndDate   string `json:"end_date,omitempty"`
}

// WriteName writes a person as entry for the InvenioRDM names vocabulary.
func WriteName(person commonmeta.Person) ([]byte, error) {
	entry, err := convertName(person)
	if err != nil {
		return nil, err
	}
	output, err := json.Marshal(entry)
	if err != nil {
		return nil, fmt.Errorf("writing inveniordm name: %w", err)
	}
	return output, nil
}

// WriteNames writes a list of persons as entries for the InvenioRDM names vocabulary.
func WriteNames(persons []commonmeta.Person) ([]byte, error) {
	list := make([]nameEntry, len(persons))
	for i, person := range persons {
		entry, err := convertName(person)
		if err != nil {
			return nil, err
		}
		list[i] = entry
	}
	output, err := json.Marshal(list)
	if err != nil {
		return nil, fmt.Errorf("writing inveniordm names: %w", err)
	}
	return output, nil
}

func convertName(person commonmeta.Person) (nameEntry, error) {
	orcid := utils.NormalizeORCID(person.ID)
	if orcid == "" {
		return nameEntry{}, fmt.Errorf("writing %q: %w", person.Name, ErrNoORCID)
	}
	entry := nameEntry{
		ID:          strings.TrimPrefix(orcid, "https://orcid.org/"),
		Name:        person.Name,
		GivenName:   person.GivenName,
		FamilyName:  person.FamilyName,
		Identifiers: []nameIdentifier{{Identifier: orcid}},
		Description: person.Description,
	}
	for _, a := range person.Affiliations {
		// InvenioRDM only links to affiliations with ROR ID
		entry.Affiliations = append(entry.Affiliations, nameAffiliation{
			ID:        strings.TrimPrefix(utils.NormalizeROR(a.Identifier), "https://ror.org/"),
			Name:      a.Name,
			StartDate: a.StartDate,
			EndDate:   a.EndDate,
		})
	}
	return entry, nil
}
