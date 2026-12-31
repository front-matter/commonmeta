package sqlite

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/front-matter/commonmeta/commonmeta"
	"github.com/front-matter/commonmeta/containers"
)

// Containers have no identifier of their own, so their record has a random UUID.
// Their other identifiers are in this table, which is the same as in
// commonmeta-rs, where it also has the converted metadata of all records.
const annotationsDDL = `CREATE TABLE IF NOT EXISTS pid_annotations (
    "pid" TEXT PRIMARY KEY NOT NULL,
    "valid" INTEGER NOT NULL DEFAULT 0,
    "errors" TEXT NOT NULL DEFAULT '',
    "filled" INTEGER NOT NULL DEFAULT 0,
    "checked" TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    "metadata" BLOB NOT NULL DEFAULT x'',
    "fundref" TEXT NOT NULL DEFAULT '',
    "ringgold" TEXT NOT NULL DEFAULT '',
    "grid" TEXT NOT NULL DEFAULT '',
    "pmid" TEXT NOT NULL DEFAULT '',
    "openalex" TEXT NOT NULL DEFAULT '',
    "issn" TEXT NOT NULL DEFAULT '',
    "doi" TEXT NOT NULL DEFAULT '',
    "wikidata" TEXT NOT NULL DEFAULT '',
    "datacite" TEXT NOT NULL DEFAULT '',
    "source_id" INTEGER NOT NULL DEFAULT 0,
    work_counts TEXT NOT NULL DEFAULT '',
    "subjects" TEXT NOT NULL DEFAULT '',
    "updates" TEXT NOT NULL DEFAULT '',
    "pdf_url" TEXT NOT NULL DEFAULT '',
    "name" TEXT NOT NULL DEFAULT '',
    "given_name" TEXT NOT NULL DEFAULT '',
    "family_name" TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS pid_annotations_invalid ON pid_annotations("valid") WHERE "valid" = 0;
CREATE INDEX IF NOT EXISTS pid_annotations_source_id ON pid_annotations("source_id") WHERE "source_id" != 0;
CREATE INDEX IF NOT EXISTS pid_annotations_fundref ON pid_annotations("fundref") WHERE "fundref" != '';
CREATE INDEX IF NOT EXISTS pid_annotations_ringgold ON pid_annotations("ringgold") WHERE "ringgold" != '';
CREATE INDEX IF NOT EXISTS pid_annotations_grid ON pid_annotations("grid") WHERE "grid" != '';
CREATE INDEX IF NOT EXISTS pid_annotations_pmid ON pid_annotations("pmid") WHERE "pmid" != '';
CREATE INDEX IF NOT EXISTS pid_annotations_openalex ON pid_annotations("openalex") WHERE "openalex" != '';
CREATE INDEX IF NOT EXISTS pid_annotations_issn ON pid_annotations("issn") WHERE "issn" != '';
CREATE INDEX IF NOT EXISTS pid_annotations_doi ON pid_annotations("doi") WHERE "doi" != '';
CREATE INDEX IF NOT EXISTS pid_annotations_wikidata ON pid_annotations("wikidata") WHERE "wikidata" != '';
CREATE INDEX IF NOT EXISTS pid_annotations_datacite ON pid_annotations("datacite") WHERE "datacite" != '';`

// The table above only has the first identifier of a type, but journals often have
// two ISSNs. The others are in this table, which commonmeta-rs doesn't use.
const containerIDsDDL = `CREATE TABLE IF NOT EXISTS container_ids (
    id TEXT NOT NULL,
    pid TEXT NOT NULL,
    PRIMARY KEY (id, pid)
) WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS idx_container_ids_pid ON container_ids(pid);`

// containerColumns are the columns with identifiers of containers, and the type
// of the identifier.
var containerColumns = []struct{ name, type_ string }{
	{"openalex", containers.OpenAlex},
	{"issn", containers.ISSN},
	{"doi", containers.DOI},
	{"wikidata", containers.Wikidata},
	{"datacite", containers.DataCite},
}

const (
	putAnnotation = `INSERT INTO pid_annotations (pid, openalex, issn, doi, wikidata, datacite, source_id)
VALUES (?, ?, ?, ?, ?, ?, 5)
ON CONFLICT(pid) DO UPDATE SET openalex = excluded.openalex, issn = excluded.issn, doi = excluded.doi,
    wikidata = excluded.wikidata, datacite = excluded.datacite, source_id = excluded.source_id`
	rawContainer     = `SELECT raw_metadata FROM pid_records WHERE pid = ? AND source_id = 5`
	deleteContainer  = `DELETE FROM pid_records WHERE pid = ? AND source_id = 5`
	deleteAnnotation = `DELETE FROM pid_annotations WHERE pid = ?`
	putContainerID   = `INSERT OR IGNORE INTO container_ids (id, pid) VALUES (?, ?)`
	deleteOtherIDs   = `DELETE FROM container_ids WHERE pid = ?`
	findOtherIDs     = ` UNION ALL SELECT pid FROM container_ids WHERE id = ?1`
)

// containerWriter has the statements to write containers in a transaction.
type containerWriter struct {
	find                    map[string]*sql.Stmt // by type of the identifier
	raw, annotate           *sql.Stmt
	remove, removeAnnotated *sql.Stmt
	putID, removeIDs        *sql.Stmt
}

// containerSpellings are the values for an identifier in the database, which
// can have a DOI with and without resolver.
func containerSpellings(id string, type_ string) (string, string) {
	if type_ == containers.DOI {
		return id, strings.TrimPrefix(id, "https://doi.org/")
	}
	return id, id
}

func findContainer(column string) string {
	// the last condition is needed to use the index
	return `SELECT pid FROM pid_annotations WHERE ` + quote(column) + ` IN (?1, ?2) AND ` + quote(column) + ` != ''`
}

// hasContainers reports whether containers can be found by their identifiers. A
// query without index would read the full table, which can take minutes.
func (s *Store) hasContainers(ctx context.Context) (bool, error) {
	for _, column := range containerColumns {
		if ok, err := s.hasIndex(ctx, "pid_annotations", column.name); err != nil || !ok {
			return false, err
		}
	}
	return true, nil
}

func (s *Store) hasIndex(ctx context.Context, table string, column string) (bool, error) {
	indexes, err := s.strings(ctx, `SELECT l.name FROM pragma_index_list(?) l JOIN pragma_index_info(l.name) i
		WHERE i.seqno = 0 AND i.name = ?`, table, column)
	return len(indexes) > 0, err
}

// Container returns the record of the container with this OpenAlex source ID,
// ISSN, DOI or DataCite client ID. It returns [ErrNotFound] if it isn't in the
// database.
func (s *Store) Container(ctx context.Context, str string) (Record, error) {
	id, type_ := containers.ParseIdentifier(str)
	notFound := fmt.Errorf("%s: %w", str, ErrNotFound)
	for _, column := range containerColumns {
		if column.type_ != type_ {
			continue
		}
		if ok, err := s.hasContainers(ctx); err != nil {
			return Record{}, fmt.Errorf("reading %s: %w", s.path, err)
		} else if !ok {
			return Record{}, notFound
		}
		a, b := containerSpellings(id, type_)
		query := findContainer(column.name)
		if ok, err := s.hasTable(ctx, "container_ids"); err != nil {
			return Record{}, fmt.Errorf("reading %s: %w", s.path, err)
		} else if ok {
			query += findOtherIDs
		}
		pids, err := s.strings(ctx, query, a, b)
		if err != nil {
			return Record{}, fmt.Errorf("reading %s: %w", s.path, err)
		}
		// OpenAlex can have several sources for a journal, use the one with most
		// identifiers
		var found Record
		count := 0
		for _, pid := range pids {
			r, err := s.Get(ctx, pid)
			if errors.Is(err, ErrNotFound) || err == nil && r.Source != Container {
				continue // works and organizations can have the same identifier
			} else if err != nil {
				return Record{}, err
			}
			e, err := r.Entity(false)
			if err != nil {
				return Record{}, err
			}
			if len(e.Container.Identifiers) > count {
				found, count = r, len(e.Container.Identifiers)
			}
		}
		if count > 0 {
			return found, nil
		}
	}
	return Record{}, notFound
}

// Find returns the record for a DOI, ROR ID, ORCID iD, or an identifier of a
// container.
func (s *Store) Find(ctx context.Context, id string) (Record, error) {
	if key := pid(id); key != "" {
		r, err := s.Get(ctx, key)
		if !errors.Is(err, ErrNotFound) {
			return r, err
		}
	}
	return s.Container(ctx, id)
}

// prepareContainers creates the table for the identifiers of containers.
func (w *Writer) prepareContainers(ctx context.Context) error {
	exists, err := w.s.hasTable(ctx, "pid_annotations")
	if err != nil {
		return err
	}
	if !exists {
		if _, err := w.s.db.ExecContext(ctx, annotationsDDL); err != nil {
			return err
		}
	}
	// commonmeta-rs adds the columns and indexes, which can take long
	if ok, err := w.s.hasContainers(ctx); err != nil {
		return err
	} else if !ok {
		return errors.New("the database is from an old version of commonmeta-rs, please update it with the migrate command of commonmeta-rs")
	}
	if _, err := w.s.db.ExecContext(ctx, containerIDsDDL); err != nil {
		return err
	}
	w.annotations = true
	w.containers = true
	return nil
}

func (w *Writer) containerStatements(ctx context.Context) (*containerWriter, error) {
	c := &containerWriter{find: map[string]*sql.Stmt{}}
	var err error
	for _, column := range containerColumns {
		if c.find[column.type_], err = w.tx.PrepareContext(ctx, findContainer(column.name)+findOtherIDs); err != nil {
			return nil, err
		}
	}
	for stmt, query := range map[**sql.Stmt]string{
		&c.raw:             rawContainer,
		&c.annotate:        putAnnotation,
		&c.remove:          deleteContainer,
		&c.removeAnnotated: deleteAnnotation,
		&c.putID:           putContainerID,
		&c.removeIDs:       deleteOtherIDs,
	} {
		if *stmt, err = w.tx.PrepareContext(ctx, query); err != nil {
			return nil, err
		}
	}
	return c, nil
}

// WriteContainer adds a container. It is combined with containers in the database
// that have the same OpenAlex source ID, ISSN, DOI or DataCite client ID, unless
// these are known to be different. Containers without any identifier in the
// database are left out, as they can't be found again.
func (w *Writer) WriteContainer(ctx context.Context, container commonmeta.Container) error {
	return w.writeContainer(ctx, container, "")
}

func (w *Writer) writeContainer(ctx context.Context, container commonmeta.Container, pid string) error {
	if !slices.ContainsFunc(containerColumns, func(c struct{ name, type_ string }) bool { return container.Identifier(c.type_) != "" }) {
		return nil
	}
	fail := func(err error) error {
		return fmt.Errorf("writing container %s: %w", container.Identifier(""), err)
	}
	if err := ctx.Err(); err != nil {
		return fail(err)
	}
	ctx = context.WithoutCancel(ctx) // see Write
	if !w.containers {
		// the table is created outside of a transaction
		if err := w.commit(); err != nil {
			return err
		}
		if err := w.prepareContainers(ctx); err != nil {
			return fail(err)
		}
	}
	if err := w.begin(ctx); err != nil {
		return fail(err)
	}
	if w.container == nil {
		var err error
		if w.container, err = w.containerStatements(ctx); err != nil {
			return fail(err)
		}
	}

	matches, container, err := w.mergeContainers(ctx, container)
	if err != nil {
		return fail(err)
	}
	raw, err := commonmeta.WriteEntities([]commonmeta.Entity{{Container: &container}}, ".jsonl")
	if err != nil {
		return fail(err)
	}
	raw = bytes.TrimSpace(raw)
	w.Written++

	switch {
	case len(matches) > 0:
		pid = matches[0].PID
	case pid == "":
		pid = uuid.NewString()
	}
	for _, match := range matches[min(1, len(matches)):] {
		if err := w.replaceContainer(ctx, match.PID, pid); err != nil {
			return fail(err)
		}
	}
	for _, i := range container.Identifiers {
		// the first one is in the other table
		if _, ok := w.container.find[i.IdentifierType]; ok && i.Identifier != container.Identifier(i.IdentifierType) {
			if _, err := w.container.putID.ExecContext(ctx, i.Identifier, pid); err != nil {
				return fail(err)
			}
		}
	}
	if len(matches) == 1 && bytes.Equal(raw, matches[0].Raw) {
		return nil // the metadata have not changed
	}
	if _, err := w.put.ExecContext(ctx, pid, nil, int64(Container), nil, nil, nil, w.s.codec.encode(raw), Container.mime()+zstdSuffix); err != nil {
		return fail(err)
	}
	if _, err := w.clear.ExecContext(ctx, pid); err != nil {
		return fail(err)
	}
	args := []any{pid}
	for _, column := range containerColumns {
		args = append(args, container.Identifier(column.type_))
	}
	if _, err := w.container.annotate.ExecContext(ctx, args...); err != nil {
		return fail(err)
	}
	w.pending++
	if w.pending >= batchSize {
		return w.commit()
	}
	return nil
}

// mergeContainers combines the container with those in the database that have an
// identifier in common, and returns their records. The records with most
// identifiers in common come first.
func (w *Writer) mergeContainers(ctx context.Context, container commonmeta.Container) ([]Record, commonmeta.Container, error) {
	found, err := w.matchContainers(ctx, container)
	if err != nil {
		return nil, container, err
	}
	type match struct {
		record    Record
		container commonmeta.Container
		shared    int
	}
	list := make([]match, len(found))
	for i, record := range found {
		e, err := commonmeta.ReadEntity(record.Raw)
		if err != nil || e.Container == nil {
			return nil, container, errors.Join(fmt.Errorf("can't read the record %s with the same identifier", record.PID), err)
		}
		list[i] = match{record, *e.Container, containers.Shared(container, *e.Container)}
	}
	slices.SortStableFunc(list, func(a, b match) int { return b.shared - a.shared })
	var matches []Record
	for _, m := range list {
		if containers.Different(container, m.container) {
			continue
		}
		container = containers.Merge(container, m.container)
		matches = append(matches, m.record)
	}
	return matches, container, nil
}

// matchContainers returns the records of containers with an identifier in common.
func (w *Writer) matchContainers(ctx context.Context, container commonmeta.Container) (matches []Record, err error) {
	for _, i := range container.Identifiers {
		stmt, ok := w.container.find[i.IdentifierType]
		if !ok || i.IdentifierType == containers.Wikidata {
			continue // journals with a similar name often have the same Wikidata ID
		}
		a, b := containerSpellings(i.Identifier, i.IdentifierType)
		pids, err := queryStrings(ctx, stmt, a, b)
		if err != nil {
			return nil, err
		}
		for _, pid := range pids {
			if slices.ContainsFunc(matches, func(r Record) bool { return r.PID == pid }) {
				continue
			}
			var raw []byte
			err := w.container.raw.QueryRowContext(ctx, pid).Scan(&raw)
			if errors.Is(err, sql.ErrNoRows) {
				continue // the identifier of a work or organization
			} else if err != nil {
				return nil, err
			}
			if raw, err = w.s.codec.decode(raw); err != nil {
				return nil, err
			}
			matches = append(matches, Record{PID: pid, Raw: raw})
		}
	}
	return matches, nil
}

// replaceContainer removes the record of a container that is now combined with
// another one. Works in commonmeta-rs are linked to the other container.
func (w *Writer) replaceContainer(ctx context.Context, old string, pid string) error {
	if _, err := w.container.remove.ExecContext(ctx, old); err != nil {
		return err
	}
	if _, err := w.container.removeAnnotated.ExecContext(ctx, old); err != nil {
		return err
	}
	if _, err := w.container.removeIDs.ExecContext(ctx, old); err != nil {
		return err
	}
	var name string
	err := w.tx.QueryRowContext(ctx, `SELECT name FROM sqlite_master WHERE type = 'table' AND name = 'pid_relations'`).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	} else if err != nil {
		return err
	}
	if _, err := w.tx.ExecContext(ctx, `UPDATE OR IGNORE pid_relations SET target_id = ? WHERE target_id = ? AND type = 'hasContainer'`, pid, old); err != nil {
		return err
	}
	if _, err := w.tx.ExecContext(ctx, `DELETE FROM pid_relations WHERE target_id = ? AND type = 'hasContainer'`, old); err != nil {
		return err
	}
	// the number of works in the container is not up to date
	_, err = w.tx.ExecContext(ctx, `UPDATE pid_annotations SET work_counts = '' WHERE pid = ?`, pid)
	return err
}

func queryStrings(ctx context.Context, stmt *sql.Stmt, args ...any) (list []string, err error) {
	rows, err := stmt.QueryContext(ctx, args...)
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
