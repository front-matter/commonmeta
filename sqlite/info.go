package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// Setting is a key with its value.
type Setting struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

// Settings returns all settings, sorted by key.
func (s *Store) Settings(ctx context.Context) (list []Setting, err error) {
	ok, err := s.hasTable(ctx, "settings")
	if err != nil || !ok {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT "key", "value" FROM settings ORDER BY "key"`)
	if err != nil {
		return nil, fmt.Errorf("reading settings: %w", err)
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		var v Setting
		if err := rows.Scan(&v.Key, &v.Value); err != nil {
			return nil, fmt.Errorf("reading settings: %w", err)
		}
		list = append(list, v)
	}
	return list, rows.Err()
}

// rorVersion is the setting for the version of the ROR data release.
const rorVersion = "ror_version"

// setting returns an empty string if there is no such setting.
func (s *Store) setting(ctx context.Context, key string) (string, error) {
	list, err := s.Settings(ctx)
	for _, v := range list {
		if v.Key == key {
			return v.Value, nil
		}
	}
	return "", err
}

// Count is the number of rows in a table.
type Count struct {
	Table     string `json:"table"`
	Source    string `json:"source,omitzero"` // only rows from this source
	Rows      int64  `json:"rows"`
	Estimated bool   `json:"estimated,omitzero"`
}

// Stats counts the rows in the main tables, and the records by source if there
// is an index for this.
func (s *Store) Stats(ctx context.Context) ([]Count, error) {
	var list []Count
	tables := []string{"pid_records", "pid_relations", "pid_annotations", "prefixes"}
	if s.table != "" && s.table != "pid_records" && s.table != "pid_annotations" {
		tables = append([]string{s.table}, tables...)
	}
	for _, table := range tables {
		ok, err := s.hasTable(ctx, table)
		if err != nil {
			return nil, fmt.Errorf("reading %s: %w", s.path, err)
		}
		if !ok {
			continue
		}
		count, err := s.count(ctx, table)
		if err != nil {
			return nil, fmt.Errorf("counting %s: %w", table, err)
		}
		list = append(list, count)
		sources, err := s.countSources(ctx, table)
		if err != nil {
			return nil, fmt.Errorf("counting %s: %w", table, err)
		}
		list = append(list, sources...)
	}
	return list, nil
}

// count uses the highest rowid, as counting is slow in large databases. This
// includes rows that were deleted or updated since.
func (s *Store) count(ctx context.Context, table string) (Count, error) {
	c := Count{Table: table}
	var ddl string
	if err := s.db.QueryRowContext(ctx, `SELECT sql FROM sqlite_master WHERE type = 'table' AND name = ?`, table).Scan(&ddl); err != nil {
		return c, err
	}
	if !strings.Contains(strings.ToUpper(ddl), "WITHOUT ROWID") {
		// exact while this is fast, as updated records have a new rowid
		err := s.db.QueryRowContext(ctx, `SELECT coalesce(max(rowid), 0) FROM `+quote(table)).Scan(&c.Rows)
		if err != nil || c.Rows > 1_000_000 {
			c.Estimated = true
			return c, err
		}
	} else if ok, err := s.hasTable(ctx, "sqlite_stat1"); err != nil {
		return c, err
	} else if ok {
		var stat string
		err := s.db.QueryRowContext(ctx, `SELECT stat FROM sqlite_stat1 WHERE tbl = ? AND stat IS NOT NULL LIMIT 1`, table).Scan(&stat)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return c, err
		}
		first, _, _ := strings.Cut(stat, " ")
		if c.Rows, err = strconv.ParseInt(first, 10, 64); err == nil {
			c.Estimated = true
			return c, nil
		}
	}
	return c, s.db.QueryRowContext(ctx, `SELECT count(*) FROM `+quote(table)).Scan(&c.Rows)
}

func (s *Store) countSources(ctx context.Context, table string) (list []Count, err error) {
	filter := ""
	switch table {
	case "pid_annotations":
		filter = " WHERE source_id != 0" // as in the index
	case s.table:
	default:
		return nil, nil
	}
	indexes, err := s.strings(ctx, `SELECT l.name FROM pragma_index_list(?) l JOIN pragma_index_info(l.name) i
		WHERE i.seqno = 0 AND i.name = 'source_id'`, table)
	if err != nil || len(indexes) == 0 {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT coalesce(source_id, 0), count(*) FROM `+quote(table)+filter+` GROUP BY source_id ORDER BY source_id`)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		var source Source
		c := Count{Table: table}
		if err := rows.Scan(&source, &c.Rows); err != nil {
			return nil, err
		}
		c.Source = source.String()
		list = append(list, c)
	}
	return list, rows.Err()
}
