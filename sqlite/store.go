// Package sqlite reads and writes the local SQLite database with scholarly
// metadata, and has the commands that work with it. The database uses the same
// format as commonmeta-rs, and can be shared with it.
package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

// PathEnv is the environment variable for the location of the database.
const PathEnv = "COMMONMETA_DB"

var (
	// ErrNotFound is returned if a record is not in the database.
	ErrNotFound = errors.New("not found in the local database")
	// ErrNoDatabase is returned if the database file doesn't exist.
	ErrNoDatabase = errors.New("database not found")
	// ErrNoRecords is returned if a file has no table with metadata records.
	ErrNoRecords = errors.New("no table with pid, source_id and raw_metadata columns")
)

const recordsDDL = `CREATE TABLE IF NOT EXISTS pid_records (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    pid TEXT NOT NULL,
    pid_type INTEGER,
    source_id INTEGER,
    resource_url TEXT,
    last_modified TIMESTAMP,
    last_fetched TIMESTAMP NOT NULL,
    raw_metadata TEXT,
    raw_metadata_type TEXT
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_pid ON pid_records(pid);
CREATE TABLE IF NOT EXISTS pidbox_meta (key TEXT PRIMARY KEY, value BLOB);
CREATE TABLE IF NOT EXISTS settings (
    "key"   TEXT PRIMARY KEY NOT NULL,
    "value" TEXT NOT NULL DEFAULT ''
);`

// sourceIndexDDL is for queries by source. It is built after an import, which
// is faster than updating the index for every record.
const sourceIndexDDL = `CREATE INDEX IF NOT EXISTS idx_pid_records_source_modified
    ON pid_records(source_id, last_modified DESC)`

// columns are the columns of the table with metadata records.
var columns = []string{
	"id", "pid", "pid_type", "source_id", "resource_url",
	"last_modified", "last_fetched", "raw_metadata", "raw_metadata_type",
}

// Record is a metadata record as provided by its source.
type Record struct {
	ID          int64  // number in the database, which changes with an update
	PID         string // without resolver, e.g. 10.5555/12345678
	PIDType     *int64
	Source      Source
	ResourceURL *string
	Modified    *string // when the source updated the metadata
	Fetched     *string // when the metadata were retrieved
	Raw         []byte  // not compressed
	RawType     *string // media type of the raw metadata
}

// Store is a SQLite database with metadata records.
type Store struct {
	db    *sql.DB
	path  string
	table string // the table with metadata records, empty if there is none
	codec *codec
}

// Path returns the location of the database: the path if not empty, the
// COMMONMETA_DB environment variable, or commonmeta.sqlite3 in the data
// directory of the user.
func Path(path string) string {
	if path != "" {
		return path
	}
	if env := os.Getenv(PathEnv); env != "" {
		return env
	}
	return filepath.Join(dataDir(), "commonmeta", "commonmeta.sqlite3")
}

func dataDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return os.TempDir()
	}
	switch runtime.GOOS {
	case "darwin":
		return filepath.Join(home, "Library", "Application Support")
	case "windows":
		if dir := os.Getenv("APPDATA"); dir != "" {
			return dir
		}
		return filepath.Join(home, "AppData", "Roaming")
	}
	if dir := os.Getenv("XDG_DATA_HOME"); filepath.IsAbs(dir) {
		return dir
	}
	return filepath.Join(home, ".local", "share")
}

// Open opens an existing database for reading.
func Open(ctx context.Context, path string) (*Store, error) {
	if info, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("%s: %w", path, ErrNoDatabase)
	} else if err != nil {
		return nil, fmt.Errorf("opening database: %w", err)
	} else if info.IsDir() {
		return nil, fmt.Errorf("opening database: %s is a directory", path)
	}
	s, err := open(ctx, path, "mode=ro")
	// SQLite can't read a database in WAL mode from a read-only location, unless
	// it is told that the file doesn't change
	var sqliteErr *sqlite.Error
	if errors.As(err, &sqliteErr) {
		switch sqliteErr.Code() & 0xff {
		case sqlite3.SQLITE_CANTOPEN, sqlite3.SQLITE_READONLY:
			return open(ctx, path, "mode=ro&immutable=1")
		}
	}
	return s, err
}

// Create opens a database for writing, and creates it if needed.
func Create(ctx context.Context, path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, fmt.Errorf("creating database: %w", err)
	}
	s, err := open(ctx, path, "mode=rwc&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)")
	if err != nil {
		return nil, err
	}
	if _, err := s.db.ExecContext(ctx, recordsDDL); err != nil {
		return nil, errors.Join(fmt.Errorf("creating tables in %s: %w", path, err), s.Close())
	}
	if _, err := s.db.ExecContext(ctx, organizationIDsDDL); err != nil {
		return nil, errors.Join(fmt.Errorf("creating tables in %s: %w", path, err), s.Close())
	}
	s.table = "pid_records"
	return s, nil
}

func open(ctx context.Context, path string, options string) (*Store, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("opening database: %w", err)
	}
	// wait for other programs that use the database instead of failing
	u := url.URL{Scheme: "file", OmitHost: true, Path: filepath.ToSlash(absolute), RawQuery: options + "&_pragma=busy_timeout(30000)"}
	db, err := sql.Open("sqlite", u.String())
	if err != nil {
		return nil, fmt.Errorf("opening database: %w", err)
	}
	s := &Store{db: db, path: path}
	if s.table, err = s.findTable(ctx); err == nil {
		s.codec, err = newCodec(ctx, s)
	}
	if err != nil {
		return nil, errors.Join(fmt.Errorf("opening %s: %w", path, err), db.Close())
	}
	return s, nil
}

// Close closes the database.
func (s *Store) Close() error {
	if s.codec != nil {
		s.codec.close()
	}
	return s.db.Close()
}

// findTable finds the table with metadata records, which has a different name
// in some databases.
func (s *Store) findTable(ctx context.Context) (string, error) {
	names, err := s.strings(ctx, `SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%' ORDER BY name`)
	if err != nil {
		return "", err
	}
	for _, name := range names {
		have, err := s.columns(ctx, name)
		if err != nil {
			return "", err
		}
		if slices.Contains(have, "pid") && slices.Contains(have, "source_id") && slices.Contains(have, "raw_metadata") {
			return name, nil
		}
	}
	return "", nil
}

// columns returns the names of the columns in a table, in lower case.
func (s *Store) columns(ctx context.Context, table string) ([]string, error) {
	return s.strings(ctx, `SELECT lower(name) FROM pragma_table_info(?)`, table)
}

func (s *Store) hasTable(ctx context.Context, table string) (bool, error) {
	names, err := s.strings(ctx, `SELECT name FROM sqlite_master WHERE type = 'table' AND name = ?`, table)
	return len(names) > 0, err
}

// strings returns the first column of all rows.
func (s *Store) strings(ctx context.Context, query string, args ...any) (list []string, err error) {
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		var value string
		if err := rows.Scan(&value); err != nil {
			return nil, err
		}
		list = append(list, value)
	}
	return list, rows.Err()
}

func quote(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

// selectRecords is the start of a query for metadata records.
func (s *Store) selectRecords(ctx context.Context) (string, error) {
	if s.table == "" {
		return "", fmt.Errorf("%s: %w", s.path, ErrNoRecords)
	}
	have, err := s.columns(ctx, s.table)
	if err != nil {
		return "", fmt.Errorf("reading %s: %w", s.path, err)
	}
	list := make([]string, 0, len(columns))
	for _, name := range columns {
		switch {
		case name == "id":
			list = append(list, "rowid")
		case !slices.Contains(have, name):
			list = append(list, "NULL")
		case name == "last_modified" || name == "last_fetched":
			// as stored, the driver would parse and reformat dates
			list = append(list, "CAST("+quote(name)+" AS TEXT)")
		default:
			list = append(list, quote(name))
		}
	}
	return "SELECT " + strings.Join(list, ", ") + " FROM " + quote(s.table), nil
}

func (s *Store) scan(row interface{ Scan(...any) error }) (Record, error) {
	var r Record
	var source sql.NullInt64
	if err := row.Scan(&r.ID, &r.PID, &r.PIDType, &source, &r.ResourceURL, &r.Modified, &r.Fetched, &r.Raw, &r.RawType); err != nil {
		return r, err
	}
	r.Source = Source(source.Int64)
	raw, err := s.codec.decode(r.Raw)
	if err != nil {
		return r, fmt.Errorf("record %s: %w", r.PID, err)
	}
	r.Raw = raw
	return r, nil
}

// Get returns the record for an identifier without resolver, for example
// 10.5555/12345678 or 02nr0ka47.
func (s *Store) Get(ctx context.Context, pid string) (Record, error) {
	query, err := s.selectRecords(ctx)
	if err != nil {
		return Record{}, err
	}
	r, err := s.scan(s.db.QueryRowContext(ctx, query+" WHERE pid = ? LIMIT 1", pid))
	if errors.Is(err, sql.ErrNoRows) {
		return r, fmt.Errorf("%s: %w", pid, ErrNotFound)
	}
	if err != nil {
		return r, fmt.Errorf("reading %s: %w", s.path, err)
	}
	return r, nil
}

// Query selects records in the database.
type Query struct {
	Source Source // all sources if 0
	Limit  int    // all records if 0
	Offset int
	Sample bool // in random order
}

// Each calls fn for the selected records, one at a time. It stops if fn returns
// an error.
func (s *Store) Each(ctx context.Context, q Query, fn func(Record) error) (err error) {
	query, err := s.selectRecords(ctx)
	if err != nil {
		return err
	}
	var args []any
	if q.Source != 0 {
		query += " WHERE source_id = ?"
		args = append(args, int64(q.Source))
	}
	if q.Sample {
		query += " ORDER BY random()"
	} else {
		query += " ORDER BY rowid"
	}
	limit := q.Limit
	if limit == 0 {
		limit = -1 // no limit in SQLite
	}
	rows, err := s.db.QueryContext(ctx, query+" LIMIT ? OFFSET ?", append(args, limit, q.Offset)...)
	if err != nil {
		return fmt.Errorf("reading %s: %w", s.path, err)
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		r, err := s.scan(rows)
		if err != nil {
			return fmt.Errorf("reading %s: %w", s.path, err)
		}
		if err := fn(r); err != nil {
			return err
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("reading %s: %w", s.path, err)
	}
	return nil
}
