package cmd

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/spf13/cobra"
	"golang.org/x/time/rate"

	"github.com/front-matter/commonmeta/bibtex"
	"github.com/front-matter/commonmeta/commonmeta"
	"github.com/front-matter/commonmeta/crossref"
	"github.com/front-matter/commonmeta/crossrefxml"
	"github.com/front-matter/commonmeta/csl"
	"github.com/front-matter/commonmeta/datacite"
	"github.com/front-matter/commonmeta/datacitexml"
	"github.com/front-matter/commonmeta/inveniordm"
	"github.com/front-matter/commonmeta/openalex"
	"github.com/front-matter/commonmeta/ris"
	"github.com/front-matter/commonmeta/schemaorg"
	"github.com/front-matter/commonmeta/sqlite"
	"github.com/front-matter/commonmeta/utils"
)

// errFormat is returned for a format that is unknown or can't be read.
var errFormat = errors.New("please provide a valid input format with --from")

// newInvenioClient returns a client that is limited to 100 requests every 10
// seconds.
func newInvenioClient(host string) *inveniordm.InvenioRDMClient {
	return inveniordm.NewClient(rate.NewLimiter(rate.Every(10*time.Second), 100), host)
}

// fetchWork retrieves the metadata for an identifier. The source is detected if
// from is empty.
func fetchWork(cmd *cobra.Command, id string, from string) (commonmeta.Data, error) {
	match, _ := cmd.Flags().GetBool("match")
	if from == "" {
		from = utils.FindFromFormatByID(id)
	}
	switch from {
	case "crossref":
		return crossref.Fetch(id, match)
	case "crossrefxml":
		return crossrefxml.Fetch(id)
	case "datacite":
		return datacite.Fetch(id, match)
	case "datacite_xml":
		return datacitexml.Fetch(id)
	case "inveniordm":
		host, _ := cmd.Flags().GetString("from-host")
		return inveniordm.Fetch(id, match, newInvenioClient(host))
	case "openalex":
		email, _ := cmd.Flags().GetString("email")
		return openalex.NewReader(email).Fetch(id)
	case "schemaorg":
		return schemaorg.Fetch(id, match)
	}
	if slices.Contains(cslAgencies, from) {
		return csl.Fetch(id)
	}
	return commonmeta.Data{}, fmt.Errorf("%s: %w", from, errFormat)
}

// loadWork reads the metadata for a single work from a file.
func loadWork(filename string, from string, match bool) (commonmeta.Data, error) {
	if from == "" {
		from = findFormat(filename)
	}
	switch from {
	case "commonmeta":
		data, entity, err := loadEntity(filename)
		if err == nil && entity != (commonmeta.Entity{}) {
			err = errors.New("no work found in file")
		}
		return data, err
	case "bibtex":
		return bibtex.Load(filename)
	case "ris":
		return ris.Load(filename)
	case "datacite_xml":
		return datacitexml.Load(filename)
	case "crossref":
		return crossref.Load(filename, match)
	case "crossrefxml":
		return crossrefxml.Load(filename)
	case "datacite":
		return datacite.Load(filename, match)
	case "inveniordm":
		return inveniordm.Load(filename, match)
	case "csl":
		return csl.Load(filename)
	case "schemaorg":
		return schemaorg.Load(filename, match)
	}
	return commonmeta.Data{}, errFormat
}

// loadWorks reads the metadata for a list of works from a file.
func loadWorks(filename string, from string, match bool) ([]commonmeta.Data, error) {
	if from == "" {
		from = findFormat(filename)
	}
	switch from {
	case "", "commonmeta":
		return commonmeta.LoadAll(filename)
	case "bibtex":
		return bibtex.LoadAll(filename)
	case "ris":
		return ris.LoadAll(filename)
	case "datacite_xml":
		data, err := datacitexml.Load(filename)
		if err != nil {
			return nil, err
		}
		return []commonmeta.Data{data}, nil
	case "crossref":
		return crossref.LoadAll(filename, match)
	case "crossrefxml":
		return crossrefxml.LoadAll(filename)
	case "datacite":
		return datacite.LoadAll(filename, match)
	case "inveniordm":
		return inveniordm.LoadAll(filename, match)
	case "csl":
		return csl.LoadAll(filename)
	case "schemaorg":
		return schemaorg.LoadAll(filename)
	}
	return nil, fmt.Errorf("%s: %w", from, errFormat)
}

// fetchWorks retrieves the metadata for a list of works, selected by the query
// flags.
func fetchWorks(cmd *cobra.Command, from string) ([]commonmeta.Data, error) {
	text := func(name string) string { v, _ := cmd.Flags().GetString(name); return v }
	yes := func(name string) bool { v, _ := cmd.Flags().GetBool(name); return v }
	number, _ := cmd.Flags().GetInt("number")
	page, _ := cmd.Flags().GetInt("page")
	switch from {
	case "crossref":
		return crossref.FetchAll(number, page, text("member"), text("type"), yes("sample"), text("year"), text("orcid"), text("ror"), yes("has-orcid"), yes("has-ror-id"), yes("has-references"), yes("has-relation"), yes("has-abstract"), yes("has-award"), yes("has-license"), yes("has-archive"), yes("match"))
	case "datacite":
		return datacite.FetchAll(number, page, text("client"), text("type"), yes("sample"), text("year"), text("language"), text("orcid"), text("ror"), yes("has-orcid"), yes("has-ror-id"), yes("has-references"), yes("has-relation"), yes("has-abstract"), yes("has-award"), yes("has-license"), yes("match"))
	case "openalex":
		return openalex.NewReader(text("email")).FetchAll(number, page, text("member"), text("type"), yes("sample"), "", text("year"), text("orcid"), text("ror"), yes("has-orcid"), yes("has-ror-id"), yes("has-references"), yes("has-relation"), yes("has-abstract"), yes("has-award"), yes("has-license"), yes("has-archive"))
	case "inveniordm":
		return inveniordm.FetchAll(number, page, text("from-token"), text("community"), text("subject"), text("type"), text("year"), text("language"), text("orcid"), text("affiliation"), text("ror"), yes("has-orcid"), yes("has-ror-id"), yes("match"), newInvenioClient(text("from-host")))
	}
	return nil, fmt.Errorf("%s: %w", cmp.Or(from, "no format"), errFormat)
}

// findStored looks up a DOI or ORCID iD in the local database. It returns false if there is
// no database, or if it doesn't have the DOI from the requested source.
func findStored(ctx context.Context, id string, from string, match bool) (commonmeta.Entity, bool, error) {
	var e commonmeta.Entity
	source, err := sqlite.ParseSource(from)
	if err != nil {
		return e, false, nil // the database doesn't have this format
	}
	s, err := sqlite.Open(ctx, sqlite.Path(""))
	if errors.Is(err, sqlite.ErrNoDatabase) {
		return e, false, nil
	} else if err != nil {
		return e, false, err
	}
	defer func() { _ = s.Close() }() // only read
	r, err := s.Find(ctx, id)
	if errors.Is(err, sqlite.ErrNotFound) || errors.Is(err, sqlite.ErrNoRecords) || err == nil && source != 0 && r.Source != source && r.Source != sqlite.Container {
		return e, false, nil
	} else if err != nil {
		return e, false, err
	}
	if e, err = r.Entity(match); err != nil {
		return e, false, err
	}
	return e, e.Work != nil || e.Person != nil || e.Container != nil, nil
}

// listStored reads records from a SQLite database. Records that can't be
// converted are left out.
func listStored(cmd *cobra.Command, filename string, from string) (entities []commonmeta.Entity, err error) {
	q := sqlite.Query{Limit: 10}
	if q.Source, err = sqlite.ParseSource(from); err != nil {
		return nil, err
	}
	if cmd.Flags().Changed("number") {
		q.Limit, _ = cmd.Flags().GetInt("number")
	}
	page, _ := cmd.Flags().GetInt("page")
	q.Offset = q.Limit * (max(page, 1) - 1)
	q.Sample, _ = cmd.Flags().GetBool("sample")
	s, done, err := sqlite.OpenFile(cmd.Context(), filename)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, done()) }()
	err = s.Each(cmd.Context(), q, func(r sqlite.Record) error {
		e, err := r.Entity(false)
		if err != nil {
			cmd.PrintErrln("Left out:", err)
			return nil
		}
		entities = append(entities, e)
		return nil
	})
	return entities, err
}

// inputFile reports whether the input is an existing file.
func inputFile(input string) bool {
	info, err := os.Stat(input)
	return err == nil && !info.IsDir()
}

// findFormat finds the format of a file by its extension or content. It returns
// an empty string if the format is not known.
func findFormat(filename string) string {
	if format := utils.FindFromFormatByExt(filepath.Ext(filename)); format != "" {
		return format
	}
	b, err := os.ReadFile(filename)
	if err != nil {
		return "" // the error is reported when loading the file
	}
	return utils.FindFromFormatByContent(b)
}
