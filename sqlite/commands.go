package sqlite

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"os"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/front-matter/commonmeta/commonmeta"
	"github.com/front-matter/commonmeta/containers"
	"github.com/front-matter/commonmeta/crossref"
	"github.com/front-matter/commonmeta/datacite"
	"github.com/front-matter/commonmeta/ioutils"
	"github.com/front-matter/commonmeta/jsonutils"
	"github.com/front-matter/commonmeta/ror"
)

const dbHelp = "path of the SQLite database (overrides COMMONMETA_DB and the data directory of the user)"

// Commands returns the commands that work with the local database.
func Commands() []*cobra.Command {
	return []*cobra.Command{importCommand(), statsCommand(), settingsCommand(), validateCommand(), exportCommand()}
}

func importCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "import [input]",
		Short: "Import scholarly metadata into the local SQLite database",
		Long: `Import scholarly metadata into the local SQLite database, which is created if
needed. Records that are already in the database are updated. The input is a
DOI, a ROR ID, an ORCID iD, or a SQLite database with metadata records. Without
input the records are retrieved from the API of the source.

A journal, blog, repository or other container is imported together with its
works. The input is an ISSN, an OpenAlex source ID, a DataCite client ID, or the
DOI of the container. Use --containers to import all journals from Crossref, all
clients from DataCite, or all sources from OpenAlex, without their works.
Containers with the same identifier are combined. Example usage:

commonmeta import 10.7554/elife.01561
commonmeta import https://ror.org/02nr0ka47
commonmeta import https://orcid.org/0000-0003-1419-2405
commonmeta import --from crossref --member 78 --type journal-article --number 100
commonmeta import --from datacite --client cern.zenodo --number 100
commonmeta import --from ror
commonmeta import 2749-9952
commonmeta import cern.zenodo --number 100
commonmeta import --from openalex --containers
commonmeta import crossref-2026-06-15.sqlite3.zst`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) (err error) {
			db, _ := cmd.Flags().GetString("db")
			path := Path(db)
			from, _ := cmd.Flags().GetString("from")
			all, _ := cmd.Flags().GetBool("containers")
			var written, older int
			if all {
				if len(args) > 0 {
					return errors.New("--containers imports all containers and can't be used with an input")
				}
				written, older, err = importContainers(cmd, path, from)
			} else {
				written, older, err = importRecords(cmd, path, from, args)
			}
			if err != nil {
				return err
			}
			cmd.Printf("%d record(s) imported into %s\n", written, path)
			if older > 0 {
				cmd.Printf("%d record(s) left out, the database has a newer version\n", older)
			}
			return nil
		},
	}
	f := cmd.Flags()
	f.String("db", "", dbHelp)
	f.StringP("from", "f", "", "source of the metadata: crossref, datacite, ror, orcid or csl, or openalex with --containers")
	f.IntP("number", "n", 10, "number of records from the API, up to 1000, or number of works in a container")
	f.Int("page", 1, "page number")
	f.String("member", "", "Crossref member ID")
	f.String("client", "", "DataCite client ID")
	f.String("type", "", "work type")
	f.String("year", "", "work publication year")
	f.String("language", "", "work language (only DataCite)")
	f.String("orcid", "", "ORCID ID")
	f.String("ror", "", "ROR ID")
	f.Bool("sample", false, "random sample")
	f.Bool("containers", false, "import all containers from crossref, datacite or openalex")
	f.Bool("force", false, "import ROR again if the latest version is in the database")
	return cmd
}

// importRecords imports the input, or records from an API without input.
func importRecords(cmd *cobra.Command, path string, from string, args []string) (written int, older int, err error) {
	source, err := ParseSource(from)
	if err != nil {
		if from == "openalex" {
			err = errors.New("only containers can be imported from OpenAlex, please use --containers")
		}
		return 0, 0, err
	}
	ctx := cmd.Context()
	switch {
	case len(args) == 1 && IsDatabase(args[0]):
		return importDatabase(ctx, path, args[0], source)
	case len(args) == 1:
		limit := 0
		if cmd.Flags().Changed("number") {
			if limit, _ = cmd.Flags().GetInt("number"); limit < 1 {
				return 0, 0, errors.New("--number needs to be at least 1")
			}
		}
		if containers.IsIdentifier(args[0]) {
			container, err := newClient(cmd).Fetch(ctx, args[0])
			if err != nil {
				return 0, 0, err
			}
			return importContainer(cmd, path, container, limit)
		}
		r, err := Fetch(args[0], source)
		if err != nil {
			return 0, 0, err
		}
		if r.Source == Crossref || r.Source == DataCite {
			e, err := r.Entity(false)
			if err != nil {
				return 0, 0, err
			}
			if containers.IsContainer(*e.Work) {
				container, err := newClient(cmd).Complete(ctx, *e.Work)
				if err != nil {
					return 0, 0, err
				}
				return importContainer(cmd, path, container, limit)
			}
		}
		return writeList(ctx, path, []Record{r})
	case source == ROR:
		return importROR(cmd, path)
	case source == Crossref || source == DataCite:
		list, err := query(cmd, source)
		if err != nil {
			return 0, 0, err
		}
		return writeList(ctx, path, list)
	}
	return 0, 0, errors.New("please provide an input, or --from with crossref, datacite or ror")
}

// query retrieves records from the Crossref or DataCite API.
func query(cmd *cobra.Command, source Source) ([]Record, error) {
	f := cmd.Flags()
	number, _ := f.GetInt("number")
	page, _ := f.GetInt("page")
	member, _ := f.GetString("member")
	client, _ := f.GetString("client")
	type_, _ := f.GetString("type")
	year, _ := f.GetString("year")
	language, _ := f.GetString("language")
	orcid, _ := f.GetString("orcid")
	rorID, _ := f.GetString("ror")
	sample, _ := f.GetBool("sample")
	if number < 1 || number > 1000 {
		return nil, errors.New("--number needs to be between 1 and 1000")
	}

	var items []jsontext.Value
	var err error
	if source == Crossref {
		items, err = crossref.GetAllRaw(crossref.QueryURL(number, page, member, type_, sample, year, orcid, rorID, false, false, false, false, false, false, false, false))
	} else {
		items, err = datacite.GetAllRaw(datacite.QueryURL(number, page, client, type_, sample, year, language, orcid, rorID, false, false, false, false, false, false, false))
	}
	if err != nil {
		return nil, fmt.Errorf("fetching from %s: %w", source, err)
	}
	list := make([]Record, len(items))
	for i, item := range items {
		if list[i], err = doiRecord(item, source); err != nil {
			return nil, err
		}
	}
	return list, nil
}

func writeList(ctx context.Context, path string, list []Record) (int, int, error) {
	return Write(ctx, path, func(put func(Record) error) error {
		for _, r := range list {
			if err := put(r); err != nil {
				return err
			}
		}
		return nil
	})
}

// importROR imports the latest ROR data release, unless it is already in the
// database.
func importROR(cmd *cobra.Command, path string) (written int, older int, err error) {
	ctx := cmd.Context()
	force, _ := cmd.Flags().GetBool("force")
	release, err := ror.LatestRelease()
	if err != nil {
		return 0, 0, err
	}
	s, err := Create(ctx, path)
	if err != nil {
		return 0, 0, err
	}
	installed, err := s.setting(ctx, rorVersion)
	if err == nil && installed == release.Version && !force {
		cmd.PrintErrf("ROR %s is already in the database, use --force to import it again\n", installed)
		var ids []string
		// commonmeta-rs doesn't store all identifiers
		if ids, err = s.strings(ctx, `SELECT id FROM organization_ids LIMIT 1`); err == nil && len(ids) == 0 {
			err = s.indexOrganizations(ctx)
		}
		return 0, 0, errors.Join(err, s.Close())
	}
	if err := errors.Join(err, s.Close()); err != nil {
		return 0, 0, err
	}

	cmd.PrintErrf("Downloading ROR %s (%s)\n", release.Version, release.Date)
	orgs, err := ror.DownloadRaw(release)
	if err != nil {
		return 0, 0, err
	}
	written, older, err = Write(ctx, path, func(put func(Record) error) error {
		for _, raw := range orgs {
			var org struct {
				ID string `json:"id"`
			}
			if err := json.Unmarshal(raw, &org, jsonutils.External); err != nil {
				return fmt.Errorf("parsing organization: %w", err)
			}
			if err := raw.Compact(); err != nil {
				return fmt.Errorf("parsing organization %s: %w", org.ID, err)
			}
			if err := put(Record{PID: pid(org.ID), Source: ROR, Raw: raw}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return written, older, err
	}
	return written, older, setSetting(ctx, path, rorVersion, release.Version)
}

func importDatabase(ctx context.Context, path string, input string, source Source) (written int, older int, err error) {
	if same, err := sameFile(path, input); err != nil {
		return 0, 0, err
	} else if same {
		return 0, 0, fmt.Errorf("%s: can't import a database into itself", input)
	}
	in, done, err := OpenFile(ctx, input)
	if err != nil {
		return 0, 0, err
	}
	defer func() { err = errors.Join(err, done()) }()
	return Write(ctx, path, func(put func(Record) error) error {
		return in.Each(ctx, Query{Source: source}, put)
	})
}

func sameFile(a string, b string) (bool, error) {
	second, err := os.Stat(b)
	if err != nil {
		return false, fmt.Errorf("opening database: %w", err)
	}
	first, err := os.Stat(a)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	} else if err != nil {
		return false, fmt.Errorf("opening database: %w", err)
	}
	return os.SameFile(first, second), nil
}

func statsCommand() *cobra.Command {
	return infoCommand("stats", "Show the number of records in the local SQLite database",
		`Show the number of records in the local SQLite database. Numbers starting with ~
are estimates, as counting takes long in large databases. Example usage:

commonmeta stats
commonmeta stats --db commonmeta.sqlite3 --output json`,
		func(cmd *cobra.Command, s *Store, asJSON bool) error {
			list, err := s.Stats(cmd.Context())
			if err != nil {
				return err
			}
			if asJSON {
				return writeJSON(cmd.OutOrStdout(), list)
			}
			return table(cmd.OutOrStdout(), len(list), func(i int) []any {
				c := list[i]
				name, rows := c.Table, fmt.Sprint(c.Rows)
				if c.Source != "" {
					name = "  " + c.Source
				}
				if c.Estimated {
					rows = "~" + rows
				}
				return []any{name, rows}
			})
		})
}

func settingsCommand() *cobra.Command {
	return infoCommand("settings", "Show the settings in the local SQLite database",
		`Show the settings in the local SQLite database, for example the version of the
installed vocabularies. Example usage:

commonmeta settings
commonmeta settings --db commonmeta.sqlite3 --output json`,
		func(cmd *cobra.Command, s *Store, asJSON bool) error {
			list, err := s.Settings(cmd.Context())
			if err != nil {
				return err
			}
			if asJSON {
				return writeJSON(cmd.OutOrStdout(), list)
			}
			return table(cmd.OutOrStdout(), len(list), func(i int) []any { return []any{list[i].Key, list[i].Value} })
		})
}

// infoCommand is a command that shows information about the database.
func infoCommand(name string, short string, long string, show func(*cobra.Command, *Store, bool) error) *cobra.Command {
	cmd := &cobra.Command{
		Use:   name,
		Short: short,
		Long:  long,
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) (err error) {
			db, _ := cmd.Flags().GetString("db")
			output, _ := cmd.Flags().GetString("output")
			if output != "text" && output != "json" {
				return errors.New("--output needs to be text or json")
			}
			path := Path(db)
			s, err := Open(cmd.Context(), path)
			if err != nil {
				return err
			}
			defer func() { err = errors.Join(err, s.Close()) }()
			cmd.PrintErrln(path)
			return show(cmd, s, output == "json")
		},
	}
	cmd.Flags().String("db", "", dbHelp)
	cmd.Flags().String("output", "text", "output format: text or json")
	return cmd
}

func writeJSON[T any](w io.Writer, list []T) error {
	if err := json.MarshalWrite(w, list, jsontext.WithIndent("  ")); err != nil {
		return fmt.Errorf("writing output: %w", err)
	}
	_, err := fmt.Fprintln(w)
	return err
}

func table(w io.Writer, count int, row func(int) []any) error {
	t := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	for i := range count {
		if _, err := fmt.Fprintf(t, "%s\t%s\n", row(i)...); err != nil {
			return err
		}
	}
	return t.Flush()
}

func validateCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "validate [input]",
		Short: "Validate records in the local SQLite database",
		Long: `Convert records in the local SQLite database to commonmeta, and validate them
against the commonmeta schema. The input is a DOI, a ROR ID, an ORCID iD,
the ISSN or another identifier of a container, or the path of another database.
All records are validated without input. This doesn't change the database, and
doesn't use the network. Example usage:

commonmeta validate
commonmeta validate 10.25490/a97f-egyk
commonmeta validate --from datacite --number 1000
commonmeta validate --sample --number 1000 --report errors.jsonl
commonmeta validate crossref-2026-06-15.sqlite3`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) (err error) {
			db, _ := cmd.Flags().GetString("db")
			from, _ := cmd.Flags().GetString("from")
			reportFile, _ := cmd.Flags().GetString("report")
			q := Query{}
			q.Limit, _ = cmd.Flags().GetInt("number")
			q.Sample, _ = cmd.Flags().GetBool("sample")
			if q.Limit < 0 {
				return errors.New("--number can't be negative")
			}
			if q.Source, err = ParseSource(from); err != nil {
				return err
			}
			path, id := Path(db), ""
			if len(args) == 1 && IsDatabase(args[0]) {
				path = args[0]
			} else if len(args) == 1 {
				if id = args[0]; pid(id) == "" && !containers.IsIdentifier(id) {
					return fmt.Errorf("%s: please provide a DOI, a ROR ID, an ORCID iD, an identifier of a container or a SQLite database", id)
				}
			}
			ioutils.DisableNetwork()

			s, done, err := OpenFile(cmd.Context(), path)
			if err != nil {
				return err
			}
			defer func() { err = errors.Join(err, done()) }()
			report := cmd.ErrOrStderr()
			if reportFile != "" {
				file, err := os.Create(reportFile)
				if err != nil {
					return fmt.Errorf("creating report: %w", err)
				}
				defer func() { err = errors.Join(err, file.Close()) }()
				report = file
			}

			var v validation
			check := func(r Record) error { return v.check(r, report) }
			if id != "" {
				r, err := s.Find(cmd.Context(), id)
				if err != nil {
					return err
				}
				err = check(r)
				if err != nil {
					return err
				}
			} else if err := s.Each(cmd.Context(), q, check); err != nil {
				return err
			}
			cmd.Printf("%d record(s): %d valid, %d invalid, %d not supported\n", v.valid+v.invalid+v.unsupported, v.valid, v.invalid, v.unsupported)
			if v.invalid > 0 {
				return fmt.Errorf("%d record(s) are not valid", v.invalid)
			}
			return nil
		},
	}
	f := cmd.Flags()
	f.String("db", "", dbHelp)
	f.StringP("from", "f", "", "only validate records from this source")
	f.IntP("number", "n", 0, "maximum number of records to validate, 0 for all")
	f.Bool("sample", false, "validate records in random order")
	f.String("report", "", "write errors to this file in JSON Lines format")
	return cmd
}

type validation struct{ valid, invalid, unsupported int }

// check validates a record, and writes problems to the report.
func (v *validation) check(r Record, report io.Writer) error {
	e, err := r.Entity(false)
	if errors.Is(err, ErrUnsupportedSource) {
		v.unsupported++
		return nil
	}
	if err == nil {
		_, err = commonmeta.WriteEntity(e)
	}
	if err == nil {
		v.valid++
		return nil
	}
	v.invalid++
	line, err := json.Marshal(struct {
		ID     string `json:"id"`
		Source string `json:"source"`
		Error  string `json:"error"`
	}{r.PID, r.Source.String(), err.Error()})
	if err != nil {
		return fmt.Errorf("writing report: %w", err)
	}
	if _, err := fmt.Fprintf(report, "%s\n", line); err != nil {
		return fmt.Errorf("writing report: %w", err)
	}
	return nil
}

func exportCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "export <input>",
		Short: "Export the records in a SQLite database to a Parquet file",
		Long: `Export the records in a SQLite database to a Parquet file, as provided by their
source. Example usage:

commonmeta export crossref-2026-06-15.sqlite3
commonmeta export crossref-2026-06-15.sqlite3.zst --file crossref.parquet.zst`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) (err error) {
			file, _ := cmd.Flags().GetString("file")
			batch, _ := cmd.Flags().GetInt("batch-size")
			if batch < 1 {
				return errors.New("--batch-size needs to be at least 1")
			}
			if file == "" {
				file = exportName(args[0])
			}
			s, done, err := OpenFile(cmd.Context(), args[0])
			if err != nil {
				return err
			}
			defer func() { err = errors.Join(err, done()) }()
			count, err := s.Export(cmd.Context(), file, batch)
			if err != nil {
				return err
			}
			cmd.PrintErrf("%d record(s) written to %s\n", count, file)
			return nil
		},
	}
	cmd.Flags().String("file", "", "file to write to (default is the input with the extension .parquet)")
	cmd.Flags().Int("batch-size", 10000, "records per row group")
	return cmd
}
