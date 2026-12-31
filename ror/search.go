package ror

import (
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"
	"sync"

	"github.com/front-matter/commonmeta/commonmeta"
	"github.com/front-matter/commonmeta/utils"
)

// ErrNotFound is returned if there is no organization with an ID.
var ErrNotFound = errors.New("organization not found")

// Finder finds an organization by ROR ID, Crossref Funder ID, GRID, ISNI or
// Wikidata ID. It returns [ErrNotFound] if it doesn't have the organization.
type Finder func(id string) (ROR, error)

type result struct {
	org ROR
	err error
}

var search struct {
	sync.Mutex
	finder  Finder
	results map[string]result // from the ROR API
}

// SetFinder sets where [Search] looks for organizations before it uses the ROR
// API, for example the local database.
func SetFinder(f Finder) {
	search.Lock()
	defer search.Unlock()
	search.finder = f
}

// Search finds an organization by ID, with the finder from [SetFinder], or else
// with the ROR API. It remembers the results from the API, as the same funders
// are often in many works.
func Search(id string) (ROR, error) {
	pid, type_ := utils.ValidateID(id)
	if !slices.Contains(commonmeta.OrganizationTypes, type_) {
		return ROR{}, fmt.Errorf("%s: not a supported organization id", id)
	}
	key := type_ + ":" + pid

	search.Lock()
	finder := search.finder
	known, ok := search.results[key]
	search.Unlock()
	if finder != nil {
		org, err := finder(id)
		if err == nil {
			return org, nil
		}
		if !errors.Is(err, ErrNotFound) {
			log.Println("error looking up organization in local database:", err)
		}
	}
	if ok {
		return known.org, known.err
	}
	org, err := Get(id)
	if err == nil || errors.Is(err, ErrNotFound) {
		search.Lock()
		defer search.Unlock()
		if search.results == nil {
			search.results = map[string]result{}
		}
		search.results[key] = result{org, err}
	}
	return org, err
}

// externalID returns a validated ID in the format used by ROR.
func externalID(pid string, type_ string) string {
	if type_ == "ISNI" {
		// 0000 0002 1234 5678
		return utils.SplitString(strings.NewReplacer(" ", "", "-", "").Replace(pid), 4, " ")
	}
	return pid
}

func (r ROR) hasExternalID(id string) bool {
	return slices.ContainsFunc(r.ExternalIDs, func(e ExternalID) bool { return slices.Contains(e.All, id) })
}
