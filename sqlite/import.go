package sqlite

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/klauspost/compress/zstd"

	"github.com/front-matter/commonmeta/commonmeta"
	"github.com/front-matter/commonmeta/crossref"
	"github.com/front-matter/commonmeta/csl"
	"github.com/front-matter/commonmeta/datacite"
	"github.com/front-matter/commonmeta/jsonutils"
	"github.com/front-matter/commonmeta/orcid"
	"github.com/front-matter/commonmeta/ror"
	"github.com/front-matter/commonmeta/utils"
)

// IsDatabase reports whether the file name is that of a SQLite database, which
// can be compressed with zstd.
func IsDatabase(filename string) bool {
	name := strings.TrimSuffix(filename, ".zst")
	return strings.HasSuffix(name, ".sqlite3") || strings.HasSuffix(name, ".sqlite")
}

// OpenFile opens a database for reading, and decompresses it first if needed.
// The returned function closes the database and removes the temporary file.
func OpenFile(ctx context.Context, filename string) (s *Store, done func() error, err error) {
	if !strings.HasSuffix(filename, ".zst") {
		if s, err = Open(ctx, filename); err != nil {
			return nil, nil, err
		}
		return s, s.Close, nil
	}

	in, err := os.Open(filename)
	if err != nil {
		return nil, nil, fmt.Errorf("opening database: %w", err)
	}
	defer func() { _ = in.Close() }() // only read
	decoder, err := zstd.NewReader(in)
	if err != nil {
		return nil, nil, fmt.Errorf("decompressing %s: %w", filename, err)
	}
	defer decoder.Close()
	dir, err := os.MkdirTemp("", "commonmeta-")
	if err != nil {
		return nil, nil, fmt.Errorf("decompressing %s: %w", filename, err)
	}
	fail := func(err error) (*Store, func() error, error) {
		return nil, nil, errors.Join(fmt.Errorf("decompressing %s: %w", filename, err), os.RemoveAll(dir))
	}
	out, err := os.Create(dir + "/database.sqlite3")
	if err != nil {
		return fail(err)
	}
	_, err = io.Copy(out, decoder)
	if err = errors.Join(err, out.Close()); err != nil {
		return fail(err)
	}
	if s, err = Open(ctx, out.Name()); err != nil {
		return fail(err)
	}
	return s, func() error { return errors.Join(s.Close(), os.RemoveAll(dir)) }, nil
}

// Fetch retrieves the record for a DOI, ROR ID or ORCID iD from its source. The
// registration agency of a DOI is looked up if the source is 0.
func Fetch(id string, source Source) (Record, error) {
	r := Record{PID: pid(id), Source: source}
	if _, kind := utils.ValidateID(id); kind == "ROR" {
		r.Source = ROR
	} else if kind == "ORCID" {
		r.Source = ORCID
	} else if kind != "DOI" {
		return r, fmt.Errorf("%s: please provide a DOI, ROR ID or ORCID iD", id)
	}
	if r.Source == 0 {
		switch agency := utils.FindFromFormatByID(id); agency {
		case "crossref":
			r.Source = Crossref
		case "datacite":
			r.Source = DataCite
		case "medra", "op", "jalc":
			r.Source = CSL
		default:
			return r, fmt.Errorf("%s: DOI registration agency %s is not supported", id, agency)
		}
	}

	var err error
	switch r.Source {
	case Crossref:
		r.Raw, err = crossref.GetRaw(id)
	case DataCite:
		r.Raw, err = datacite.GetRaw(id)
	case CSL:
		r.Raw, err = csl.FetchRaw(id)
	case ORCID:
		if r.Raw, err = orcid.FetchRaw(id); err == nil {
			// the iD in the record is another one if records were merged
			var person commonmeta.Person
			person, err = orcid.Read(r.Raw)
			r.PID = pid(person.ID)
		}
	case ROR:
		var org ror.ROR
		if org, err = ror.Get(id); err == nil {
			return organization(org)
		}
	default:
		err = fmt.Errorf("%s: %w", r.Source, ErrUnsupportedSource)
	}
	if err != nil {
		return r, fmt.Errorf("fetching %s: %w", id, err)
	}
	return r, nil
}

// organization converts an organization in ROR format to a record.
func organization(org ror.ROR) (Record, error) {
	raw, err := json.Marshal(org)
	if err != nil {
		return Record{}, fmt.Errorf("record %s: %w", org.ID, err)
	}
	return Record{PID: pid(org.ID), Source: ROR, Raw: raw}, nil
}

// doiRecord converts an item from the Crossref or DataCite API to a record.
func doiRecord(raw jsontext.Value, source Source) (Record, error) {
	var item struct {
		DOI string `json:"DOI"` // Crossref
		ID  string `json:"id"`  // DataCite
	}
	if err := json.Unmarshal(raw, &item, jsonutils.External); err != nil {
		return Record{}, fmt.Errorf("parsing %s record: %w", source, err)
	}
	id := pid(item.DOI + item.ID)
	if id == "" {
		return Record{}, fmt.Errorf("parsing %s record: no DOI", source)
	}
	return Record{PID: id, Source: source, Raw: raw}, nil
}

// Write writes records from an iterator in batches, and returns how many were
// written, and how many were older than those in the database. It creates the
// database if needed.
func Write(ctx context.Context, path string, each func(put func(Record) error) error) (written int, older int, err error) {
	return writeWith(ctx, path, func(w *Writer) error {
		return each(func(r Record) error { return w.Write(ctx, r) })
	})
}

// writeWith calls fn with a writer for the database, which is created if needed.
func writeWith(ctx context.Context, path string, fn func(*Writer) error) (written int, older int, err error) {
	s, err := Create(ctx, path)
	if err != nil {
		return 0, 0, err
	}
	defer func() { err = errors.Join(err, s.Close()) }()
	w, err := s.NewWriter(ctx)
	if err != nil {
		return 0, 0, err
	}
	if err := fn(w); err != nil {
		return w.Written, w.Older, errors.Join(err, w.Rollback())
	}
	return w.Written, w.Older, w.Close(ctx)
}

// setSetting stores a setting.
func setSetting(ctx context.Context, path string, key string, value string) (err error) {
	s, err := Create(ctx, path)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, s.Close()) }()
	if _, err := s.db.ExecContext(ctx, `INSERT OR REPLACE INTO settings ("key", "value") VALUES (?, ?)`, key, value); err != nil {
		return fmt.Errorf("writing setting %s: %w", key, err)
	}
	return nil
}
