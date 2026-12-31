package containers

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/front-matter/commonmeta/commonmeta"
	"github.com/front-matter/commonmeta/crossref"
	"github.com/front-matter/commonmeta/jsonutils"
)

// Formats of container metadata.
const (
	FormatOpenAlex = "openalex_source"
	FormatDataCite = "datacite_client"
)

// ErrNoContainer is returned for metadata that don't describe a container.
var ErrNoContainer = errors.New("not a container")

// sourceTypes maps the types of OpenAlex sources to commonmeta.
var sourceTypes = map[string]string{
	"blog":           "Blog",
	"book series":    "BookSeries",
	"conference":     "Proceedings",
	"ebook platform": "Book",
	"journal":        "Journal",
	"metadata":       "DataRepository",
	"repository":     "Repository",
}

// clientTypes maps the types of DataCite clients to commonmeta.
var clientTypes = map[string]string{
	"igsnCatalog":  "igsnCatalog",
	"periodical":   "Periodical",
	"raidRegistry": "raidRegistry",
	"repository":   "Repository",
}

// clientSources has the OpenAlex sources of DataCite clients that have no other
// identifier in common.
var clientSources = map[string]string{
	"cern.zenodo": openAlexPrefix + "S4306400562",
}

// ReadOpenAlex converts an OpenAlex source.
func ReadOpenAlex(raw []byte) (commonmeta.Container, error) {
	var s struct {
		ID              string   `json:"id"`
		Type            string   `json:"type"`
		DisplayName     string   `json:"display_name"`
		AlternateTitles []string `json:"alternate_titles"`
		ISSNL           string   `json:"issn_l"`
		ISSN            []string `json:"issn"`
		HostID          string   `json:"host_organization"`
		HostName        string   `json:"host_organization_name"`
		Country         string   `json:"country_code"`
		Homepage        string   `json:"homepage_url"`
		Updated         string   `json:"updated_date"`
		IDs             struct {
			Wikidata string `json:"wikidata"`
		} `json:"ids"`
	}
	if err := json.Unmarshal(raw, &s, jsonutils.External); err != nil {
		return commonmeta.Container{}, fmt.Errorf("parsing openalex source: %w", err)
	}
	if _, type_ := ParseIdentifier(s.ID); type_ != OpenAlex {
		return commonmeta.Container{}, fmt.Errorf("openalex source %q: %w", s.ID, ErrNoContainer)
	}
	c := commonmeta.Container{
		Type:             sourceTypes[s.Type],
		Title:            strings.TrimSpace(s.DisplayName),
		AdditionalTitles: s.AlternateTitles,
		Country:          s.Country,
		URL:              s.Homepage,
		DateUpdated:      s.Updated,
	}
	if c.Type == "" {
		c.Type = "Other"
	}
	c.Identifiers = addIdentifier(c.Identifiers, s.ID, OpenAlex)
	for _, issn := range append(s.ISSN, s.ISSNL) {
		c.Identifiers = addIdentifier(c.Identifiers, issn, ISSN)
	}
	c.Identifiers = addIdentifier(c.Identifiers, s.IDs.Wikidata, Wikidata)
	if s.HostID != "" || s.HostName != "" {
		c.Publisher = &commonmeta.ContainerPublisher{ID: s.HostID, Name: s.HostName}
	}
	return fixType(c), nil
}

// ReadDataCite converts a DataCite client, with or without the envelope of the
// API response.
func ReadDataCite(raw []byte) (commonmeta.Container, error) {
	var s struct {
		Data       jsontext.Value `json:"data"`
		ID         string         `json:"id"`
		Attributes *struct {
			Name          string         `json:"name"`
			AlternateName string         `json:"alternateName"`
			Description   string         `json:"description"`
			Language      []string       `json:"language"`
			ClientType    string         `json:"clientType"`
			ISSN          jsontext.Value `json:"issn"`
			URL           string         `json:"url"`
			Updated       string         `json:"updated"`
		} `json:"attributes"`
	}
	if err := json.Unmarshal(raw, &s, jsonutils.External); err != nil {
		return commonmeta.Container{}, fmt.Errorf("parsing datacite client: %w", err)
	}
	if s.Data != nil {
		return ReadDataCite(s.Data)
	}
	if s.ID == "" || s.Attributes == nil {
		return commonmeta.Container{}, fmt.Errorf("datacite client %q: %w", s.ID, ErrNoContainer)
	}
	a := s.Attributes
	c := commonmeta.Container{
		Type:        clientTypes[a.ClientType],
		Title:       strings.TrimSpace(a.Name),
		Description: strings.TrimSpace(a.Description),
		URL:         a.URL,
		DateUpdated: a.Updated,
	}
	if c.Type == "" {
		c.Type = "Other"
	}
	if a.AlternateName != "" {
		c.AdditionalTitles = []string{a.AlternateName}
	}
	if len(a.Language) > 0 {
		c.Language = a.Language[0]
	}
	c.Identifiers = addIdentifier(c.Identifiers, s.ID, DataCite)
	c.Identifiers = addIdentifier(c.Identifiers, clientSources[s.ID], OpenAlex)
	var issns struct {
		Linking    string `json:"issnl"`
		Print      string `json:"print"`
		Electronic string `json:"electronic"`
	}
	if a.ISSN.Kind() == '{' { // an empty list for some clients
		if err := json.Unmarshal(a.ISSN, &issns, jsonutils.External); err != nil {
			return commonmeta.Container{}, fmt.Errorf("parsing datacite client: %w", err)
		}
	}
	for _, issn := range []string{issns.Electronic, issns.Print, issns.Linking} {
		c.Identifiers = addIdentifier(c.Identifiers, issn, ISSN)
	}
	return fixType(c), nil
}

// ReadCrossref converts the Crossref metadata for the DOI of a journal or other
// container. Books are supported as they are the container of their chapters.
func ReadCrossref(raw []byte) (commonmeta.Container, error) {
	work, err := crossref.ReadRaw(raw, false)
	if err != nil {
		return commonmeta.Container{}, err
	}
	if !IsContainer(work) && work.Type != "Book" {
		return commonmeta.Container{}, fmt.Errorf("%s %s: %w", work.Type, work.ID, ErrNoContainer)
	}
	var ids struct {
		ISSN []string `json:"ISSN"`
		ISBN []string `json:"ISBN"`
	}
	if err := json.Unmarshal(raw, &ids, jsonutils.Partial); err != nil {
		return commonmeta.Container{}, fmt.Errorf("parsing crossref: %w", err)
	}
	c := FromWork(work)
	if hasISSN(work.Type) {
		for _, issn := range ids.ISSN {
			c.Identifiers = addIdentifier(c.Identifiers, issn, ISSN)
		}
	}
	for _, isbn := range ids.ISBN {
		if normalized := normalizeISBN(isbn); normalized != "" {
			c.Identifiers = addIdentifier(c.Identifiers, normalized, ISBN)
		}
	}
	return c, nil
}

// Load reads containers from a JSON file with one or more OpenAlex sources or
// DataCite clients, which can be a response of their API.
func Load(filename string, format string) ([]commonmeta.Container, error) {
	b, err := os.ReadFile(filename)
	if err != nil {
		return nil, fmt.Errorf("reading containers: %w", err)
	}
	read := ReadOpenAlex
	if format == FormatDataCite {
		read = ReadDataCite
	}
	var items []jsontext.Value
	if bytes.HasPrefix(bytes.TrimSpace(b), []byte("[")) {
		err = json.Unmarshal(b, &items, jsonutils.External)
	} else {
		var list struct {
			Results jsontext.Value `json:"results"`
			Data    jsontext.Value `json:"data"`
		}
		err = json.Unmarshal(b, &list, jsonutils.External)
		switch {
		case err != nil:
		case list.Results.Kind() == '[':
			err = json.Unmarshal(list.Results, &items, jsonutils.External)
		case list.Data.Kind() == '[':
			err = json.Unmarshal(list.Data, &items, jsonutils.External)
		default:
			items = []jsontext.Value{b}
		}
	}
	if err != nil {
		return nil, fmt.Errorf("parsing %s: %w", filename, err)
	}
	list := make([]commonmeta.Container, len(items))
	for i, item := range items {
		if list[i], err = read(item); err != nil {
			return nil, fmt.Errorf("container %d: %w", i, err)
		}
	}
	return list, nil
}
