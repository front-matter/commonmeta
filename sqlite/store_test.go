package sqlite

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/klauspost/compress/zstd"
	"github.com/parquet-go/parquet-go"

	"github.com/front-matter/commonmeta/ror"
)

func str(s string) *string { return &s }

func rorRecord(id string, status string, funder string) Record {
	raw := fmt.Sprintf(`{"id":"https://ror.org/%s","status":%q,"external_ids":[{"type":"fundref","all":[%q]},{"type":"isni","all":["0000 0001 2290 4914"]}]}`, id, status, funder)
	return Record{PID: id, Source: ROR, Raw: []byte(raw)}
}

// create writes a database in a temporary directory.
func create(t *testing.T, records ...Record) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "new", "test.sqlite3")
	write(t, path, records...)
	return path
}

func write(t *testing.T, path string, records ...Record) (written int, older int) {
	t.Helper()
	written, older, err := writeList(t.Context(), path, records)
	if err != nil {
		t.Fatal(err)
	}
	return written, older
}

func openStore(t *testing.T, path string) *Store {
	t.Helper()
	s, done, err := OpenFile(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := done(); err != nil {
			t.Error(err)
		}
	})
	return s
}

func TestRoundTrip(t *testing.T) {
	t.Parallel()
	want := Record{PID: "10.5555/1", Source: Crossref, Modified: str("2026-01-02T00:00:00Z"), Raw: []byte(`{"DOI":"10.5555/1"}`)}
	path := create(t, want)
	got, err := openStore(t, path).Get(t.Context(), want.PID)
	if err != nil {
		t.Fatal(err)
	}
	if string(got.Raw) != string(want.Raw) || got.Source != want.Source || *got.Modified != *want.Modified || got.Fetched == nil {
		t.Errorf("unexpected record %+v", got)
	}
	if _, err := openStore(t, path).Get(t.Context(), "10.5555/2"); !errors.Is(err, ErrNotFound) {
		t.Errorf("want ErrNotFound, got %v", err)
	}
}

func TestUpdate(t *testing.T) {
	t.Parallel()
	record := func(modified string) Record {
		return Record{PID: "10.5555/1", Source: Crossref, Modified: str(modified), Raw: []byte(`"` + modified + `"`)}
	}
	path := create(t, record("2026-02-01T00:00:00Z"))
	if written, older := write(t, path, record("2026-01-01T00:00:00Z")); written != 0 || older != 1 {
		t.Errorf("want the older record to be left out, got %d written, %d older", written, older)
	}
	if written, older := write(t, path, record("2026-03-01T00:00:00Z")); written != 1 || older != 0 {
		t.Errorf("want an update, got %d written, %d older", written, older)
	}
	got, err := openStore(t, path).Get(t.Context(), "10.5555/1")
	if err != nil || string(got.Raw) != `"2026-03-01T00:00:00Z"` || got.ID != 2 {
		t.Errorf("unexpected record %+v: %v", got, err)
	}
}

func TestUpdateClearsAnnotation(t *testing.T) {
	t.Parallel()
	r := Record{PID: "10.5555/1", Source: Crossref, Raw: []byte(`{}`)}
	path := create(t, r)
	s, err := Create(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	// the columns that are used from the table in commonmeta-rs
	_, err = s.db.ExecContext(t.Context(), `CREATE TABLE pid_annotations (pid TEXT PRIMARY KEY, valid INTEGER, errors TEXT, filled INTEGER, metadata BLOB, pmid TEXT);
		INSERT INTO pid_annotations VALUES ('10.5555/1', 1, 'e', 1, x'01', '42'), ('10.5555/2', 1, '', 1, x'01', '')`)
	if err := errors.Join(err, s.Close()); err != nil {
		t.Fatal(err)
	}
	write(t, path, r)
	got, err := openStore(t, path).strings(t.Context(), `SELECT pid || valid || filled || length(metadata) || pmid FROM pid_annotations ORDER BY pid`)
	if err != nil || len(got) != 2 || got[0] != "10.5555/100042" || got[1] != "10.5555/2111" {
		t.Errorf("unexpected annotations %q: %v", got, err)
	}
}

func TestWriteFails(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "test.sqlite3")
	_, _, err := writeList(t.Context(), path, []Record{{PID: "10.5555/1", Raw: []byte(`{}`)}, {}})
	if err == nil {
		t.Fatal("want an error for a record without identifier")
	}
	if _, err := openStore(t, path).Get(t.Context(), "10.5555/1"); !errors.Is(err, ErrNotFound) {
		t.Errorf("want no record, got %v", err)
	}
}

func TestOpen(t *testing.T) {
	t.Parallel()
	path := create(t, rorRecord("00k4n6c32", "active", "501100000780"))
	if _, err := Open(t.Context(), path+".missing"); !errors.Is(err, ErrNoDatabase) {
		t.Errorf("want ErrNoDatabase, got %v", err)
	}
	t.Run("compressed", func(t *testing.T) {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		encoder, err := zstd.NewWriter(nil)
		if err != nil {
			t.Fatal(err)
		}
		compressed := filepath.Join(t.TempDir(), "test.sqlite3.zst")
		if err := os.WriteFile(compressed, encoder.EncodeAll(b, nil), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := openStore(t, compressed).Get(t.Context(), "00k4n6c32"); err != nil {
			t.Error(err)
		}
	})
	t.Run("read-only directory", func(t *testing.T) {
		dir := filepath.Dir(path)
		if err := os.Chmod(dir, 0o500); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(dir, 0o700) }) // for removing the directory
		if _, err := openStore(t, path).Get(t.Context(), "00k4n6c32"); err != nil {
			t.Error(err)
		}
	})
}

func TestOrganization(t *testing.T) {
	t.Parallel()
	path := create(t,
		rorRecord("00k4n6c32", "active", "501100000780"),
		rorRecord("021nxhr62", "withdrawn", "501100000780"), // the same funder ID
		Record{PID: "10.5555/1", Source: Crossref, Raw: []byte(`{}`)})
	find := Finder(path)
	for _, id := range []string{"https://ror.org/00k4n6c32", "https://doi.org/10.13039/501100000780", "https://isni.org/isni/0000000122904914"} {
		if got, err := find(id); err != nil || got.ID != "https://ror.org/00k4n6c32" {
			t.Errorf("%s: got %q: %v", id, got.ID, err)
		}
	}
	for _, id := range []string{"https://ror.org/013meh722", "10.13039/501100000781", "Q42"} {
		if _, err := find(id); !errors.Is(err, ror.ErrNotFound) {
			t.Errorf("%s: want ror.ErrNotFound, got %v", id, err)
		}
	}
	if _, err := Finder(path + ".missing")("https://ror.org/00k4n6c32"); !errors.Is(err, ror.ErrNotFound) {
		t.Errorf("want ror.ErrNotFound without database, got %v", err)
	}

	// identifiers that were removed from ROR are also removed here
	write(t, path, rorRecord("00k4n6c32", "active", "501100000999"))
	if _, err := Finder(path)("10.13039/501100000780"); !errors.Is(err, ror.ErrNotFound) {
		t.Errorf("want ror.ErrNotFound, got %v", err)
	}
}

func TestOrganizations(t *testing.T) {
	t.Parallel()
	path := create(t, rorRecord("00k4n6c32", "active", "501100000780"))
	if _, _, err := openStore(t, path).Organizations(t.Context()); !errors.Is(err, ErrNotFound) {
		t.Errorf("want ErrNotFound for a single organization, got %v", err)
	}
	if err := setSetting(t.Context(), path, rorVersion, "v2.17"); err != nil {
		t.Fatal(err)
	}
	list, version, err := openStore(t, path).Organizations(t.Context())
	if err != nil || len(list) != 1 || version != "v2.17" {
		t.Errorf("got %d organizations, version %s: %v", len(list), version, err)
	}
}

// TestIndexOrganizations uses a database without identifiers, as written by
// commonmeta-rs.
func TestIndexOrganizations(t *testing.T) {
	t.Parallel()
	path := create(t, rorRecord("00k4n6c32", "active", "501100000780"))
	s, err := Create(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.ExecContext(t.Context(), `DELETE FROM organization_ids`); err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(s.indexOrganizations(t.Context()), s.Close()); err != nil {
		t.Fatal(err)
	}
	if _, err := Finder(path)("10.13039/501100000780"); err != nil {
		t.Error(err)
	}
}

func TestExport(t *testing.T) {
	t.Parallel()
	dated := Record{PID: "10.5555/1", Source: Crossref, Modified: str("2026-01-02T03:04:05Z"), Raw: []byte(`{"DOI":"10.5555/1"}`)}
	in := create(t, rorRecord("00k4n6c32", "active", "501100000780"), dated)
	for _, name := range []string{"out.parquet", "out.parquet.zst"} {
		t.Run(name, func(t *testing.T) {
			out := filepath.Join(t.TempDir(), name)
			cmd := exportCommand()
			cmd.SetArgs([]string{in, "--file", out})
			cmd.SetContext(t.Context())
			if err := cmd.Execute(); err != nil {
				t.Fatal(err)
			}
			b, err := os.ReadFile(out)
			if err != nil {
				t.Fatal(err)
			}
			if filepath.Ext(name) == ".zst" {
				decoder, err := zstd.NewReader(nil)
				if err != nil {
					t.Fatal(err)
				}
				defer decoder.Close()
				if b, err = decoder.DecodeAll(b, nil); err != nil {
					t.Fatal(err)
				}
			}
			rows, err := parquet.Read[row](bytes.NewReader(b), int64(len(b)))
			if err != nil || len(rows) != 2 {
				t.Fatalf("want 2 rows, got %d: %v", len(rows), err)
			}
			if rows[0].Source != "ror" || rows[0].LastModified != 0 || rows[0].LastFetched == 0 {
				t.Errorf("unexpected row %+v", rows[0])
			}
			if rows[1].RawMetadata != string(dated.Raw) || time.UnixMicro(rows[1].LastModified).UTC().Format(time.RFC3339) != *dated.Modified {
				t.Errorf("unexpected row %+v", rows[1])
			}
		})
	}
}
