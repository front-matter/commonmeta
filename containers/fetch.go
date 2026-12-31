package containers

import (
	"bufio"
	"compress/gzip"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/front-matter/commonmeta/commonmeta"
	"github.com/front-matter/commonmeta/crossref"
	"github.com/front-matter/commonmeta/datacite"
	"github.com/front-matter/commonmeta/doiutils"
	"github.com/front-matter/commonmeta/ioutils"
	"github.com/front-matter/commonmeta/jsonutils"
)

// ErrNotFound is returned if there are no metadata for an identifier.
var ErrNotFound = errors.New("container not found")

// serialTypes are the Crossref types of containers with an ISSN.
const serialTypes = "type:journal,type:book-series,type:proceedings-series"

// bookTypes are the Crossref types of books, as chapters have the same ISBN.
const bookTypes = "type:book,type:monograph,type:edited-book,type:reference-book,type:proceedings"

// maxLine is the maximum size of an OpenAlex source in the snapshot.
const maxLine = 64 << 20

// Client retrieves containers from the APIs of OpenAlex, Crossref and DataCite.
type Client struct {
	// OpenAlexAPI, CrossrefAPI and DataCiteAPI are the URLs of the APIs, and
	// Snapshot is the URL of the OpenAlex data snapshot.
	OpenAlexAPI, CrossrefAPI, DataCiteAPI, Snapshot string
	// Progress is called with messages about what is retrieved, if set.
	Progress func(string)

	http    http.Client
	backoff time.Duration
}

// NewClient returns a client for the public APIs.
func NewClient() *Client {
	return &Client{
		OpenAlexAPI: "https://api.openalex.org",
		CrossrefAPI: "https://api.crossref.org",
		DataCiteAPI: "https://api.datacite.org",
		Snapshot:    "https://openalex.s3.amazonaws.com",
		backoff:     2 * time.Second,
	}
}

func (c *Client) progress(format string, args ...any) {
	if c.Progress != nil {
		c.Progress(fmt.Sprintf(format, args...))
	}
}

// open requests a URL. It tries again a few times if the server is busy, as
// retrieving all containers takes many requests.
func (c *Client) open(ctx context.Context, u string) (io.ReadCloser, error) {
	const attempts = 6
	wait := c.backoff
	for attempt := 1; ; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			return nil, fmt.Errorf("fetching container: %w", err)
		}
		req.Header.Set("User-Agent", "commonmeta/"+commonmeta.Version+" (https://commonmeta.org/)")
		resp, err := c.http.Do(req)
		if err == nil && resp.StatusCode == http.StatusOK {
			return resp.Body, nil
		}
		retry := !errors.Is(err, ioutils.ErrNoNetwork)
		delay := wait
		if err == nil {
			_ = resp.Body.Close() // the status is the error
			err = fmt.Errorf("%s: %s", req.URL.Host, resp.Status)
			if resp.StatusCode == http.StatusNotFound {
				err = fmt.Errorf("%s: %w", req.URL.Host, ErrNotFound)
			}
			retry = resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500
			if s, parseErr := strconv.Atoi(resp.Header.Get("Retry-After")); parseErr == nil && s > 0 {
				delay = time.Duration(s) * time.Second
			}
		}
		// a long delay means that the daily limit is reached
		if !retry || attempt == attempts || delay > 2*time.Minute {
			return nil, fmt.Errorf("fetching container: %w", err)
		}
		c.progress("%v, trying again in %s", err, delay)
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, fmt.Errorf("fetching container: %w", ctx.Err())
		case <-timer.C:
		}
		wait *= 2
	}
}

func (c *Client) getJSON(ctx context.Context, u string, target any) error {
	ctx, cancel := context.WithTimeout(ctx, 4*time.Minute)
	defer cancel()
	body, err := c.open(ctx, u)
	if err != nil {
		return err
	}
	defer func() { _ = body.Close() }() // the response has been read
	if err := json.UnmarshalRead(body, target, jsonutils.External); err != nil {
		return fmt.Errorf("parsing container: %w", err)
	}
	return nil
}

type crossrefList struct {
	Message struct {
		Cursor string           `json:"next-cursor"`
		Total  int              `json:"total-results"`
		Items  []jsontext.Value `json:"items"`
	} `json:"message"`
}

type dataciteList struct {
	Data []jsontext.Value `json:"data"`
	Meta struct {
		Pages int `json:"totalPages"`
	} `json:"meta"`
}

// Fetch retrieves the container with this identifier, see [ParseIdentifier].
// Metadata for an ISSN come from OpenAlex and Crossref.
func (c *Client) Fetch(ctx context.Context, str string) (commonmeta.Container, error) {
	id, type_ := ParseIdentifier(str)
	switch type_ {
	case OpenAlex:
		return c.fetchSource(ctx, strings.TrimPrefix(id, openAlexPrefix))
	case ISSN:
		container, err := c.fetchSource(ctx, "issn:"+id)
		if err == nil {
			return container, nil
		}
		serial, serialErr := c.fetchCrossref(ctx, "issn:"+id+","+serialTypes)
		if serialErr != nil {
			return serial, errors.Join(err, serialErr)
		}
		return serial, nil
	case ISBN:
		return c.fetchCrossref(ctx, "isbn:"+id+","+bookTypes)
	case DataCite:
		var raw jsontext.Value
		if err := c.getJSON(ctx, c.DataCiteAPI+"/clients/"+url.PathEscape(id), &raw); err != nil {
			return commonmeta.Container{}, err
		}
		return ReadDataCite(raw)
	case DOI:
		return c.fetchDOI(ctx, id)
	}
	return commonmeta.Container{}, fmt.Errorf("%s: please provide an ISSN, ISBN, DOI, OpenAlex source ID or DataCite client ID", str)
}

func (c *Client) fetchSource(ctx context.Context, id string) (commonmeta.Container, error) {
	var raw jsontext.Value
	if err := c.getJSON(ctx, c.OpenAlexAPI+"/sources/"+id, &raw); err != nil {
		return commonmeta.Container{}, err
	}
	container, err := ReadOpenAlex(raw)
	if err != nil {
		return container, err
	}
	// OpenAlex doesn't have the DOI
	if issn := container.Identifier(ISSN); issn != "" {
		serial, err := c.fetchCrossref(ctx, "issn:"+issn+","+serialTypes)
		if err == nil {
			container = Merge(container, serial)
		} else if !errors.Is(err, ErrNotFound) {
			c.progress("No Crossref metadata for ISSN %s: %v", issn, err)
		}
	}
	return container, nil
}

func (c *Client) fetchCrossref(ctx context.Context, filter string) (commonmeta.Container, error) {
	var list crossrefList
	if err := c.getJSON(ctx, c.CrossrefAPI+"/works?rows=1&filter="+url.QueryEscape(filter), &list); err != nil {
		return commonmeta.Container{}, err
	}
	if len(list.Message.Items) == 0 {
		return commonmeta.Container{}, fmt.Errorf("crossref: %w", ErrNotFound)
	}
	return ReadCrossref(list.Message.Items[0])
}

func (c *Client) fetchDOI(ctx context.Context, id string) (commonmeta.Container, error) {
	doi := strings.TrimPrefix(id, "https://doi.org/")
	agency, ok := doiutils.GetDOIRA(doi)
	if !ok {
		return commonmeta.Container{}, fmt.Errorf("%s: %w", id, ErrNotFound)
	}
	var raw jsontext.Value
	var work commonmeta.Data
	var err error
	switch agency {
	case "Crossref":
		if raw, err = crossref.GetRaw(doi); err == nil {
			work, err = crossref.ReadRaw(raw, false)
		}
	case "DataCite":
		if raw, err = datacite.GetRaw(doi); err == nil {
			work, err = datacite.ReadRaw(raw, false)
		}
	default:
		err = fmt.Errorf("DOI registration agency %s is not supported", agency)
	}
	if err != nil {
		return commonmeta.Container{}, fmt.Errorf("fetching %s: %w", id, err)
	}
	return c.Complete(ctx, work)
}

// Complete returns the container that is described by the metadata for a DOI,
// with additional metadata from OpenAlex if it has an ISSN.
func (c *Client) Complete(ctx context.Context, work commonmeta.Data) (commonmeta.Container, error) {
	if !IsContainer(work) {
		return commonmeta.Container{}, fmt.Errorf("%s %s: %w", work.Type, work.ID, ErrNoContainer)
	}
	container := FromWork(work)
	issn := container.Identifier(ISSN)
	if issn == "" {
		return container, nil
	}
	source, err := c.Fetch(ctx, issn)
	if err != nil {
		if !errors.Is(err, ioutils.ErrNoNetwork) {
			c.progress("No OpenAlex metadata for ISSN %s: %v", issn, err)
		}
		return container, nil
	}
	return Merge(source, container), nil
}

// EachCrossref retrieves all journals from Crossref, and calls fn for every page
// of the API response.
func (c *Client) EachCrossref(ctx context.Context, fn func([]commonmeta.Container) error) error {
	count, skipped := 0, 0
	for cursor := "*"; ; {
		var list crossrefList
		if err := c.getJSON(ctx, c.CrossrefAPI+"/works?filter=type:journal&rows=1000&cursor="+url.QueryEscape(cursor), &list); err != nil {
			return err
		}
		if len(list.Message.Items) == 0 {
			break
		}
		containers, failed := readAll(list.Message.Items, ReadCrossref)
		if err := fn(containers); err != nil {
			return err
		}
		count += len(list.Message.Items)
		skipped += failed
		c.progress("Crossref: %d of %d journals", count, list.Message.Total)
		if cursor = list.Message.Cursor; cursor == "" {
			break
		}
	}
	c.reportSkipped(skipped)
	return nil
}

// EachDataCite retrieves all clients from DataCite, and calls fn for every page
// of the API response.
func (c *Client) EachDataCite(ctx context.Context, fn func([]commonmeta.Container) error) error {
	count, skipped := 0, 0
	for page := 1; ; page++ {
		var list dataciteList
		if err := c.getJSON(ctx, fmt.Sprintf("%s/clients?page%%5Bnumber%%5D=%d&page%%5Bsize%%5D=1000", c.DataCiteAPI, page), &list); err != nil {
			return err
		}
		if len(list.Data) == 0 {
			break
		}
		containers, failed := readAll(list.Data, ReadDataCite)
		if err := fn(containers); err != nil {
			return err
		}
		count += len(list.Data)
		skipped += failed
		c.progress("DataCite: %d clients", count)
		if page >= list.Meta.Pages {
			break
		}
	}
	c.reportSkipped(skipped)
	return nil
}

// EachOpenAlex retrieves all sources from the OpenAlex data snapshot, and calls
// fn for every file in the snapshot.
func (c *Client) EachOpenAlex(ctx context.Context, fn func([]commonmeta.Container) error) error {
	var manifest struct {
		Date  string `json:"date"`
		Total int    `json:"record_count"`
		Files []struct {
			URL string `json:"url"`
		} `json:"files"`
	}
	if err := c.getJSON(ctx, c.Snapshot+"/data/jsonl/sources/manifest.json", &manifest); err != nil {
		return err
	}
	if len(manifest.Files) == 0 {
		return errors.New("the OpenAlex snapshot has no sources")
	}
	c.progress("OpenAlex: snapshot from %s with %d sources", manifest.Date, manifest.Total)
	count, skipped := 0, 0
	for i, file := range manifest.Files {
		items, err := c.snapshotFile(ctx, c.Snapshot+"/"+strings.TrimPrefix(file.URL, "s3://openalex/"))
		if err != nil {
			return fmt.Errorf("%s: %w", file.URL, err)
		}
		containers, failed := readAll(items, ReadOpenAlex)
		if err := fn(containers); err != nil {
			return err
		}
		count += len(items)
		skipped += failed
		if (i+1)%25 == 0 || i+1 == len(manifest.Files) {
			c.progress("OpenAlex: %d of %d sources", count, manifest.Total)
		}
	}
	c.reportSkipped(skipped)
	return nil
}

func (c *Client) snapshotFile(ctx context.Context, u string) (_ []jsontext.Value, err error) {
	body, err := c.open(ctx, u)
	if err != nil {
		return nil, err
	}
	defer func() { _ = body.Close() }() // the response has been read
	unzipped, err := gzip.NewReader(body)
	if err != nil {
		return nil, fmt.Errorf("decompressing: %w", err)
	}
	var items []jsontext.Value
	scanner := bufio.NewScanner(unzipped)
	scanner.Buffer(nil, maxLine)
	for scanner.Scan() {
		if line := scanner.Bytes(); len(line) > 0 {
			items = append(items, jsontext.Value(line).Clone())
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("reading: %w", err)
	}
	return items, nil
}

func (c *Client) reportSkipped(count int) {
	if count > 0 {
		c.progress("%d record(s) left out as they can't be read", count)
	}
}

func readAll(items []jsontext.Value, read func([]byte) (commonmeta.Container, error)) (list []commonmeta.Container, failed int) {
	for _, item := range items {
		if container, err := read(item); err == nil {
			list = append(list, container)
		} else {
			failed++
		}
	}
	return list, failed
}
