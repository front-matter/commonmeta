package sqlite

import (
	"context"
	"encoding/json/jsontext"
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/front-matter/commonmeta/commonmeta"
	"github.com/front-matter/commonmeta/containers"
)

// newClient returns a client that shows what it retrieves.
func newClient(cmd *cobra.Command) *containers.Client {
	client := containers.NewClient()
	client.Progress = func(message string) { cmd.PrintErrln(message) }
	return client
}

// importContainers imports all journals from Crossref, clients from DataCite, or
// sources from OpenAlex.
func importContainers(cmd *cobra.Command, path string, from string) (written int, older int, err error) {
	client := newClient(cmd)
	var each func(context.Context, func([]commonmeta.Container) error) error
	switch from {
	case "crossref":
		each = client.EachCrossref
	case "datacite":
		each = client.EachDataCite
	case "openalex":
		each = client.EachOpenAlex
	default:
		return 0, 0, errors.New("please use --containers together with --from crossref, datacite or openalex")
	}
	ctx := cmd.Context()
	return writeWith(ctx, path, func(w *Writer) error {
		return each(ctx, func(list []commonmeta.Container) error {
			for _, c := range list {
				if err := w.WriteContainer(ctx, c); err != nil {
					return err
				}
			}
			return w.Flush()
		})
	})
}

// importContainer imports a container and its works. All works are imported if
// limit is 0, up to the number of works that is provided by the APIs.
func importContainer(cmd *cobra.Command, path string, container commonmeta.Container, limit int) (written int, older int, err error) {
	if limit == 0 {
		limit = containers.MaxWorks
	}
	ctx := cmd.Context()
	client := newClient(cmd)
	return writeWith(ctx, path, func(w *Writer) error {
		if err := w.WriteContainer(ctx, container); err != nil {
			return err
		}
		if w.Written == 0 {
			return fmt.Errorf("%s has no ISSN, DOI, or ID from OpenAlex, DataCite or Wikidata", container.Title)
		}
		if err := w.Flush(); err != nil {
			return err
		}
		count := 0
		err := client.EachWork(ctx, container, limit, func(work containers.RawWork) (bool, error) {
			source := Crossref
			if work.Provider == "datacite" {
				source = DataCite
			}
			r, err := doiRecord(jsontext.Value(work.Raw), source)
			if err != nil {
				return false, err
			}
			if err := w.Write(ctx, r); err != nil {
				return false, err
			}
			count++
			if count%1000 == 0 {
				err = w.Flush()
			}
			return count < limit, err
		})
		if err == nil {
			cmd.PrintErrf("%s: %d works\n", container.Title, count)
			if count >= containers.MaxWorks {
				cmd.PrintErrln("There can be more works, use --from with --member, --client or --year to import them")
			}
		}
		return err
	})
}
