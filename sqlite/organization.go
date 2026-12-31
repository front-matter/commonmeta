package sqlite

import (
	"context"
	"database/sql"
	"encoding/json/v2"
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/front-matter/commonmeta/jsonutils"
	"github.com/front-matter/commonmeta/ror"
	"github.com/front-matter/commonmeta/utils"
)

// The other identifiers of organizations, for example fundref:501100000780.
// commonmeta-rs doesn't use this table.
const organizationIDsDDL = `CREATE TABLE IF NOT EXISTS organization_ids (
    id TEXT PRIMARY KEY NOT NULL,
    pid TEXT NOT NULL
) WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS idx_organization_ids_pid ON organization_ids(pid);`

const (
	deleteIDs = `DELETE FROM organization_ids WHERE pid = ?`
	// active organizations are preferred if several have the same identifier
	putID = `INSERT INTO organization_ids (id, pid) VALUES (?1, ?2)
ON CONFLICT(id) DO UPDATE SET pid = excluded.pid WHERE ?3`
)

// idTypes are the types of identifiers, by their names in this library and in
// lower case in ROR.
var idTypes = map[string]string{"Crossref Funder ID": "fundref", "GRID": "grid", "ISNI": "isni", "Wikidata": "wikidata"}

func organizationKey(type_ string, id string) string {
	return type_ + ":" + strings.ToLower(strings.NewReplacer(" ", "", "-", "").Replace(id))
}

// organizationIDs returns the keys for the other identifiers in the ROR metadata.
func organizationIDs(raw []byte) (keys []string, active bool, err error) {
	// parsing only these fields makes importing ROR faster
	var org struct {
		ExternalIDs ror.ExternalIDS `json:"external_ids"`
		Status      string          `json:"status"`
	}
	if err := json.Unmarshal(raw, &org, jsonutils.External); err != nil {
		return nil, false, err
	}
	for _, e := range org.ExternalIDs {
		for _, id := range e.All {
			keys = append(keys, organizationKey(strings.ToLower(e.Type), id))
		}
	}
	return keys, org.Status == "active", nil
}

// Organization returns the organization with a ROR ID, Crossref Funder ID, GRID,
// ISNI or Wikidata ID. It returns [ErrNotFound] if it isn't in the database.
func (s *Store) Organization(ctx context.Context, id string) (ror.ROR, error) {
	var org ror.ROR
	key, kind := utils.ValidateID(id)
	if kind != "ROR" {
		type_, ok := idTypes[kind]
		if !ok {
			return org, fmt.Errorf("%s: %w", id, ErrNotFound)
		}
		var err error
		if key, err = s.organizationPID(ctx, type_, key); err != nil {
			return org, err
		}
	}
	r, err := s.Get(ctx, key)
	if err != nil {
		return org, err
	}
	if r.Source != ROR {
		return org, fmt.Errorf("%s: %w", id, ErrNotFound)
	}
	if err := json.Unmarshal(r.Raw, &org, jsonutils.External); err != nil {
		return org, fmt.Errorf("record %s: %w", r.PID, err)
	}
	return org, nil
}

func (s *Store) organizationPID(ctx context.Context, type_ string, id string) (string, error) {
	var found string
	ok, err := s.hasTable(ctx, "organization_ids")
	if err != nil {
		return "", fmt.Errorf("reading %s: %w", s.path, err)
	}
	if ok {
		err := s.db.QueryRowContext(ctx, `SELECT pid FROM organization_ids WHERE id = ?`, organizationKey(type_, id)).Scan(&found)
		if err == nil {
			return found, nil
		} else if !errors.Is(err, sql.ErrNoRows) {
			return "", fmt.Errorf("reading %s: %w", s.path, err)
		}
	}
	// commonmeta-rs has the main funder ID and GRID in this table. Without an
	// index the query would read the full table.
	if type_ == "fundref" || type_ == "grid" {
		indexes, err := s.strings(ctx, `SELECT l.name FROM pragma_index_list('pid_annotations') l JOIN pragma_index_info(l.name) i
			WHERE i.seqno = 0 AND i.name = ?`, type_)
		if err != nil {
			return "", fmt.Errorf("reading %s: %w", s.path, err)
		}
		if len(indexes) > 0 {
			column := quote(type_)
			err := s.db.QueryRowContext(ctx, `SELECT pid FROM pid_annotations WHERE `+column+` = ? AND `+column+` != '' LIMIT 1`, id).Scan(&found)
			if err == nil {
				return found, nil
			} else if !errors.Is(err, sql.ErrNoRows) {
				return "", fmt.Errorf("reading %s: %w", s.path, err)
			}
		}
	}
	return "", fmt.Errorf("%s: %w", id, ErrNotFound)
}

// Organizations returns all organizations from ROR, and the version of the ROR
// data release if known. It returns [ErrNotFound] if ROR was not imported.
func (s *Store) Organizations(ctx context.Context) ([]ror.ROR, string, error) {
	version, err := s.setting(ctx, rorVersion)
	if err != nil {
		return nil, "", err
	}
	if version == "" {
		// only single organizations were imported, if any
		return nil, "", fmt.Errorf("ror: %w", ErrNotFound)
	}
	var list []ror.ROR
	err = s.Each(ctx, Query{Source: ROR}, func(r Record) error {
		var org ror.ROR
		if err := json.Unmarshal(r.Raw, &org, jsonutils.External); err != nil {
			return fmt.Errorf("record %s: %w", r.PID, err)
		}
		list = append(list, org)
		return nil
	})
	return list, version, err
}

// indexOrganizations adds the other identifiers of organizations that were
// imported by commonmeta-rs.
func (s *Store) indexOrganizations(ctx context.Context) (err error) {
	type item struct {
		pid    string
		keys   []string
		active bool
	}
	var items []item
	err = s.Each(ctx, Query{Source: ROR}, func(r Record) error {
		keys, active, err := organizationIDs(r.Raw)
		items = append(items, item{r.PID, keys, active})
		return err
	})
	if err != nil {
		return fmt.Errorf("indexing organizations: %w", err)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("indexing organizations: %w", err)
	}
	for _, v := range items {
		for _, key := range v.keys {
			if _, err := tx.ExecContext(ctx, putID, key, v.pid, v.active); err != nil {
				return errors.Join(fmt.Errorf("indexing organizations: %w", err), tx.Rollback())
			}
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("indexing organizations: %w", err)
	}
	return nil
}

// Finder finds organizations in a database for [ror.SetFinder]. The database is
// opened when first needed, and stays open.
func Finder(path string) ror.Finder {
	open := sync.OnceValues(func() (*Store, error) { return Open(context.Background(), path) })
	return func(id string) (ror.ROR, error) {
		s, err := open()
		var org ror.ROR
		if err == nil {
			org, err = s.Organization(context.Background(), id)
		}
		if errors.Is(err, ErrNotFound) || errors.Is(err, ErrNoDatabase) || errors.Is(err, ErrNoRecords) {
			err = fmt.Errorf("%s: %w", id, ror.ErrNotFound)
		}
		return org, err
	}
}
