package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/front-matter/commonmeta/commonmeta"
)

// batchSize is the number of records written in a transaction.
const batchSize = 5000

// maxIndexed is the highest record id for which the index by source is built.
const maxIndexed = 10_000_000

// An updated record gets a new rowid, so that programs that keep track of the
// last rowid they have seen process it again. Records that are older than the
// one in the database are left out.
const upsert = `INSERT INTO pid_records
    (pid, pid_type, source_id, resource_url, last_modified, last_fetched, raw_metadata, raw_metadata_type)
VALUES (?, coalesce(?, 0), ?, ?, ?, coalesce(?, CURRENT_TIMESTAMP), ?, ?)
ON CONFLICT(pid) DO UPDATE SET
    id = (SELECT max(id) + 1 FROM pid_records),
    pid_type = excluded.pid_type,
    source_id = excluded.source_id,
    resource_url = coalesce(excluded.resource_url, resource_url),
    last_modified = coalesce(excluded.last_modified, last_modified),
    last_fetched = excluded.last_fetched,
    raw_metadata = excluded.raw_metadata,
    raw_metadata_type = excluded.raw_metadata_type
WHERE excluded.last_modified IS NULL OR last_modified IS NULL
    OR datetime(excluded.last_modified) >= datetime(last_modified)`

// commonmeta-rs keeps the converted metadata here. They are out of date when
// the record changes.
const clearAnnotation = `UPDATE pid_annotations
SET "rowid" = (SELECT max("rowid") + 1 FROM pid_annotations),
    "valid" = 0, "errors" = '', "filled" = 0, "metadata" = x''
WHERE pid = ?`

// Writer writes records in batches. Close needs to be called at the end.
type Writer struct {
	s           *Store
	tx          *sql.Tx
	put         *sql.Stmt
	clear       *sql.Stmt // nil without annotations
	deleteIDs   *sql.Stmt // other identifiers of organizations
	putID       *sql.Stmt
	annotations bool
	containers  bool             // the table for containers is available
	container   *containerWriter // nil if no containers were written in the transaction
	pending     int
	// Written and Older are the number of records that were written, and that
	// were left out because the database has a newer version.
	Written, Older int
}

// NewWriter returns a writer for a database opened with [Create].
func (s *Store) NewWriter(ctx context.Context) (*Writer, error) {
	annotations, err := s.hasTable(ctx, "pid_annotations")
	if err != nil {
		return nil, fmt.Errorf("writing %s: %w", s.path, err)
	}
	return &Writer{s: s, annotations: annotations}, nil
}

// Write adds a record, or updates the record with the same identifier.
func (w *Writer) Write(ctx context.Context, r Record) error {
	if r.PID == "" {
		return errors.New("record without identifier")
	}
	if r.Source == Container {
		e, err := commonmeta.ReadEntity(r.Raw)
		if err != nil {
			return fmt.Errorf("writing %s: %w", r.PID, err)
		}
		if e.Container == nil {
			return fmt.Errorf("writing %s: not a container", r.PID)
		}
		return w.writeContainer(ctx, *e.Container, r.PID)
	}
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("writing %s: %w", r.PID, err)
	}
	// the driver starts a goroutine for every statement that can be canceled,
	// which takes most of the time of an import
	ctx = context.WithoutCancel(ctx)
	if err := w.begin(ctx); err != nil {
		return fmt.Errorf("writing %s: %w", w.s.path, err)
	}
	mime := r.Source.mime()
	if r.RawType != nil && *r.RawType != "" {
		mime = strings.TrimSuffix(*r.RawType, zstdSuffix)
	}
	result, err := w.put.ExecContext(ctx, r.PID, r.PIDType, int64(r.Source), r.ResourceURL,
		r.Modified, r.Fetched, w.s.codec.encode(r.Raw), mime+zstdSuffix)
	if err != nil {
		return fmt.Errorf("writing %s: %w", r.PID, err)
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("writing %s: %w", r.PID, err)
	}
	if changed == 0 {
		w.Older++
		return nil
	}
	if w.clear != nil {
		if _, err := w.clear.ExecContext(ctx, r.PID); err != nil {
			return fmt.Errorf("writing %s: %w", r.PID, err)
		}
	}
	if r.Source == ROR {
		if err := w.writeIDs(ctx, r); err != nil {
			return fmt.Errorf("writing %s: %w", r.PID, err)
		}
	}
	w.Written++
	w.pending++
	if w.pending >= batchSize {
		return w.commit()
	}
	return nil
}

func (w *Writer) writeIDs(ctx context.Context, r Record) error {
	keys, active, err := organizationIDs(r.Raw)
	if err != nil {
		return err
	}
	if _, err := w.deleteIDs.ExecContext(ctx, r.PID); err != nil {
		return err
	}
	for _, key := range keys {
		if _, err := w.putID.ExecContext(ctx, key, r.PID, active); err != nil {
			return err
		}
	}
	return nil
}

func (w *Writer) begin(ctx context.Context) error {
	if w.tx != nil {
		return nil
	}
	var err error
	if w.tx, err = w.s.db.BeginTx(ctx, nil); err != nil {
		return err
	}
	if w.put, err = w.tx.PrepareContext(ctx, upsert); err != nil {
		return err
	}
	if w.deleteIDs, err = w.tx.PrepareContext(ctx, deleteIDs); err != nil {
		return err
	}
	if w.putID, err = w.tx.PrepareContext(ctx, putID); err != nil {
		return err
	}
	if w.annotations {
		w.clear, err = w.tx.PrepareContext(ctx, clearAnnotation)
	}
	return err
}

func (w *Writer) commit() error {
	if w.tx == nil {
		return nil
	}
	err := w.tx.Commit()
	w.tx, w.put, w.clear, w.container, w.pending = nil, nil, nil, nil, 0
	if err != nil {
		return fmt.Errorf("writing %s: %w", w.s.path, err)
	}
	return nil
}

// Flush writes the pending records, so that other programs can use the database
// while the next records are retrieved.
func (w *Writer) Flush() error {
	return w.commit()
}

// Close writes the remaining records and builds the index for queries by source.
func (w *Writer) Close(ctx context.Context) error {
	if err := w.commit(); err != nil {
		return err
	}
	// this would take hours in a large database, which should not be the side
	// effect of a small import
	var last int64
	if err := w.s.db.QueryRowContext(ctx, `SELECT coalesce(max(id), 0) FROM pid_records`).Scan(&last); err != nil {
		return fmt.Errorf("indexing %s: %w", w.s.path, err)
	}
	if last > maxIndexed {
		return nil
	}
	if _, err := w.s.db.ExecContext(ctx, sourceIndexDDL); err != nil {
		return fmt.Errorf("indexing %s: %w", w.s.path, err)
	}
	return nil
}

// Rollback drops the records that were not yet written.
func (w *Writer) Rollback() error {
	if w.tx == nil {
		return nil
	}
	err := w.tx.Rollback()
	w.tx, w.put, w.clear, w.container = nil, nil, nil, nil
	return err
}
