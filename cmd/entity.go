package cmd

import (
	"context"
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/front-matter/commonmeta/commonmeta"
	"github.com/front-matter/commonmeta/containers"
	"github.com/front-matter/commonmeta/inveniordm"
	"github.com/front-matter/commonmeta/orcid"
	"github.com/front-matter/commonmeta/schemaorg"
	"github.com/front-matter/commonmeta/sqlite"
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

// isContainer reports whether the input format has containers.
func isContainer(from string) bool {
	return from == containers.FormatOpenAlex || from == containers.FormatDataCite
}

// containersClient returns a client that reports problems.
func containersClient(cmd *cobra.Command) *containers.Client {
	client := containers.NewClient()
	client.Progress = func(message string) { cmd.PrintErrln(message) }
	return client
}

// loadContainers loads containers from a file with OpenAlex sources or DataCite
// clients.
func loadContainers(filename string, from string) ([]commonmeta.Entity, error) {
	list, err := containers.Load(filename, from)
	if err != nil {
		return nil, err
	}
	entities := make([]commonmeta.Entity, len(list))
	for i := range list {
		entities[i].Container = &list[i]
	}
	return entities, nil
}

// findContainer looks up a container in the local database, and then with the
// APIs of OpenAlex, Crossref and DataCite.
func findContainer(cmd *cobra.Command, id string) (commonmeta.Container, error) {
	force, _ := cmd.Flags().GetBool("force")
	noNetwork, _ := cmd.Flags().GetBool("no-network")
	if !force {
		c, err := storedContainer(cmd.Context(), id)
		switch {
		case err == nil:
			return c, nil
		case errors.Is(err, sqlite.ErrNoDatabase), errors.Is(err, sqlite.ErrNotFound), errors.Is(err, sqlite.ErrNoRecords):
		case noNetwork:
			return c, err
		default:
			cmd.PrintErrln("Not using the local database:", err)
		}
	}
	if noNetwork {
		return commonmeta.Container{}, fmt.Errorf("%s is not in the local database, and --no-network is used", id)
	}
	return containersClient(cmd).Fetch(cmd.Context(), id)
}

func storedContainer(ctx context.Context, id string) (commonmeta.Container, error) {
	s, err := sqlite.Open(ctx, sqlite.Path(""))
	if err != nil {
		return commonmeta.Container{}, err
	}
	defer func() { _ = s.Close() }() // only read
	r, err := s.Container(ctx, id)
	if err != nil {
		return commonmeta.Container{}, err
	}
	e, err := r.Entity(false)
	if err != nil {
		return commonmeta.Container{}, err
	}
	return *e.Container, nil
}

// listContainer returns a container and its works. Works need network access.
func listContainer(cmd *cobra.Command, id string, number int, page int, match bool) ([]commonmeta.Entity, error) {
	c, err := findContainer(cmd, id)
	if err != nil {
		return nil, err
	}
	entities := []commonmeta.Entity{{Container: &c}}
	if noNetwork, _ := cmd.Flags().GetBool("no-network"); noNetwork {
		cmd.PrintErrln("Works in the container are left out, as --no-network is used")
		return entities, nil
	}
	if number < 1 {
		number = 10
	}
	skip := number * (max(page, 1) - 1)
	if skip+number > containers.MaxWorks {
		return nil, fmt.Errorf("only the first %d works in a container are available", containers.MaxWorks)
	}
	err = containersClient(cmd).EachWork(cmd.Context(), c, skip+number, func(raw containers.RawWork) (bool, error) {
		if skip > 0 {
			skip--
			return true, nil
		}
		work, err := raw.Read(match)
		if err != nil {
			return false, fmt.Errorf("reading %s: %w", raw.DOI, err)
		}
		entities = append(entities, commonmeta.Entity{Work: &work})
		return len(entities) <= number, nil
	})
	return entities, err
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
