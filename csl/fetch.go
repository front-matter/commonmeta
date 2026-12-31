package csl

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/front-matter/commonmeta/commonmeta"
	"github.com/front-matter/commonmeta/doiutils"
	"github.com/front-matter/commonmeta/jsonutils"
)

// contentType is the media type for CSL in DOI content negotiation.
const contentType = "application/vnd.citationstyles.csl+json"

// resolver is the DOI resolver that provides content negotiation.
const resolver = "https://doi.org"

// Fetch gets CSL metadata for a DOI via DOI content negotiation, and converts
// it to Commonmeta. This works for all DOI registration agencies that support
// content negotiation, including those without their own reader.
func Fetch(doi string) (commonmeta.Data, error) {
	return fetch(resolver, doi)
}

// FetchRaw gets the CSL metadata for a DOI as returned by the DOI resolver.
func FetchRaw(doi string) (jsontext.Value, error) {
	return fetchRaw(resolver, doi)
}

func fetch(resolver string, str string) (commonmeta.Data, error) {
	raw, err := fetchRaw(resolver, str)
	if err != nil {
		return commonmeta.Data{}, err
	}
	data, err := ReadRaw(raw)
	if err != nil {
		return data, fmt.Errorf("metadata for %s: %w", str, err)
	}
	doi, _ := doiutils.ValidateDOI(str) // valid, or there were no metadata
	data.ID = doiutils.NormalizeDOI(doi)
	return data, nil
}

// ReadRaw converts CSL metadata for a single work.
func ReadRaw(raw []byte) (commonmeta.Data, error) {
	var content Content
	if err := json.Unmarshal(raw, &content, jsonutils.External); err != nil {
		return commonmeta.Data{}, fmt.Errorf("parsing csl: %w", err)
	}
	if content.CSL == nil {
		return commonmeta.Data{}, errors.New("no csl metadata")
	}
	return Read(content)
}

func fetchRaw(resolver string, str string) (jsontext.Value, error) {
	doi, ok := doiutils.ValidateDOI(str)
	if !ok {
		return nil, errors.New("invalid doi")
	}
	u, err := url.Parse(resolver)
	if err != nil {
		return nil, fmt.Errorf("parsing resolver: %w", err)
	}
	u.Path = "/" + doi
	req, err := http.NewRequest(http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("fetching csl: %w", err)
	}
	req.Header.Set("Accept", contentType)
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetching csl: %w", err)
	}
	defer func() { _ = resp.Body.Close() }() // the response has been read
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("fetching csl for %s: %s", doi, resp.Status)
	}
	var raw jsontext.Value
	if err := json.UnmarshalRead(resp.Body, &raw, jsonutils.External); err != nil {
		// without support for content negotiation this is the landing page
		return nil, fmt.Errorf("no csl metadata for %s: %w", doi, err)
	}
	return raw, nil
}
