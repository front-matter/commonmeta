package containers

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"net/url"
	"slices"
	"strings"

	"github.com/front-matter/commonmeta/commonmeta"
	"github.com/front-matter/commonmeta/crossref"
	"github.com/front-matter/commonmeta/datacite"
	"github.com/front-matter/commonmeta/jsonutils"
)

const (
	pageSize = 1000
	// MaxWorks is the number of works that Crossref and DataCite provide for a
	// query without cursor.
	MaxWorks = 10_000
)

// RawWork is a work in a container, as provided by Crossref or DataCite.
type RawWork struct {
	Provider string // crossref or datacite
	DOI      string // in lower case, without resolver
	Raw      jsontext.Value
}

// Read converts the work.
func (w RawWork) Read(match bool) (commonmeta.Data, error) {
	if w.Provider == "datacite" {
		return datacite.ReadRaw(w.Raw, match)
	}
	return crossref.ReadRaw(w.Raw, match)
}

// EachWork calls fn for the works in a container, newest works first, until fn
// returns false or an error. These are the DOIs registered by a DataCite client,
// the works with the ISSN, and the works that are part of the ISSN or DOI. At
// most limit works are retrieved for each of these.
func (c *Client) EachWork(ctx context.Context, container commonmeta.Container, limit int, fn func(RawWork) (bool, error)) error {
	limit = min(limit, MaxWorks)
	seen := map[string]bool{}
	var parts []string // identifiers that works can be part of
	for _, i := range container.Identifiers {
		switch i.IdentifierType {
		case ISSN:
			parts = append(parts, i.Identifier)
		case DOI:
			doi := strings.ToLower(strings.TrimPrefix(i.Identifier, "https://doi.org/"))
			parts = append(parts, doi)
			seen[doi] = true // the container itself
		}
	}

	type lookup struct {
		provider, query string
		keep            func(jsontext.Value) bool
	}
	var lookups []lookup
	if id := container.Identifier(DataCite); id != "" {
		lookups = append(lookups, lookup{"datacite", "client-id=" + url.QueryEscape(id), nil})
	}
	for _, i := range container.Identifiers {
		if i.IdentifierType == ISSN {
			lookups = append(lookups, lookup{"crossref", "filter=" + url.QueryEscape("issn:"+i.Identifier), nil})
		}
	}
	for _, id := range parts {
		lookups = append(lookups,
			lookup{"crossref", "filter=" + url.QueryEscape("relation.type:is-part-of,relation.object:"+id), nil},
			lookup{"datacite", "query=" + url.QueryEscape(`relatedIdentifiers.relatedIdentifier:"`+id+`"`), func(raw jsontext.Value) bool { return isPartOf(raw, id) }})
	}

	for _, l := range lookups {
		for start := 0; start < limit; start += pageSize {
			size := min(pageSize, limit)
			items, err := c.worksPage(ctx, l.provider, l.query, size, start/pageSize+1)
			if err != nil {
				return err
			}
			for _, raw := range items[:min(len(items), limit-start)] {
				var ids struct {
					ID  string `json:"id"`
					DOI string `json:"DOI"`
				}
				if err := json.Unmarshal(raw, &ids, jsonutils.Partial); err != nil {
					return fmt.Errorf("parsing work: %w", err)
				}
				doi := strings.ToLower(ids.ID + ids.DOI) // DataCite has only id, Crossref only DOI
				if doi == "" || seen[doi] || l.keep != nil && !l.keep(raw) {
					continue
				}
				seen[doi] = true
				if more, err := fn(RawWork{Provider: l.provider, DOI: doi, Raw: raw}); err != nil || !more {
					return err
				}
			}
			if len(items) < size {
				break
			}
			if start+pageSize < limit {
				c.progress("%s: %d works so far", container.Title, len(seen))
			}
		}
	}
	return nil
}

func (c *Client) worksPage(ctx context.Context, provider string, query string, size int, page int) ([]jsontext.Value, error) {
	if provider == "crossref" {
		var list crossrefList
		err := c.getJSON(ctx, fmt.Sprintf("%s/works?%s&rows=%d&offset=%d&sort=published&order=desc", c.CrossrefAPI, query, size, (page-1)*size), &list)
		return list.Message.Items, err
	}
	var list dataciteList
	err := c.getJSON(ctx, fmt.Sprintf("%s/dois?%s&affiliation=true&page%%5Bsize%%5D=%d&page%%5Bnumber%%5D=%d&sort=-created", c.DataCiteAPI, query, size, page), &list)
	return list.Data, err
}

// isPartOf reports whether a DataCite record is part of a container, as other
// works also have the identifier of the container, for example as reference.
func isPartOf(raw jsontext.Value, id string) bool {
	var record struct {
		Attributes struct {
			Related []struct {
				Identifier string `json:"relatedIdentifier"`
				Relation   string `json:"relationType"`
			} `json:"relatedIdentifiers"`
		} `json:"attributes"`
	}
	// identifiers with an unexpected type are not the one we are looking for
	_ = json.Unmarshal(raw, &record, jsonutils.Partial)
	for _, r := range record.Attributes.Related {
		found := strings.ToLower(strings.TrimPrefix(r.Identifier, "https://doi.org/"))
		if found == strings.ToLower(id) && slices.Contains([]string{"IsPartOf", "IsPublishedIn"}, r.Relation) {
			return true
		}
	}
	return false
}
