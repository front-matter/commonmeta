package sqlite

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/klauspost/compress/zstd"
	"github.com/parquet-go/parquet-go"
)

// row is a record in the Parquet format, which is shared with commonmeta-rs.
type row struct {
	ID              int64   `parquet:"id"`
	PID             string  `parquet:"pid"`
	PIDType         *int32  `parquet:"pid_type,optional"`
	Source          string  `parquet:"source_id,dict,optional"`
	ResourceURL     *string `parquet:"resource_url,optional"`
	LastModified    int64   `parquet:"last_modified,optional,timestamp(microsecond)"`
	LastFetched     int64   `parquet:"last_fetched,optional,timestamp(microsecond)"`
	RawMetadata     string  `parquet:"raw_metadata,optional"`
	RawMetadataType *string `parquet:"raw_metadata_type,optional"`
}

// exportName is the default name for the Parquet file with the records in a
// database.
func exportName(filename string) string {
	name := strings.TrimSuffix(filename, ".zst")
	return strings.TrimSuffix(strings.TrimSuffix(name, ".sqlite3"), ".sqlite") + ".parquet"
}

// Export writes all records to a Parquet file, which is compressed with zstd if
// its name ends in .zst. It returns the number of records.
func (s *Store) Export(ctx context.Context, filename string, batch int) (count int, err error) {
	if name := strings.TrimSuffix(filename, ".zst"); !strings.HasSuffix(name, ".parquet") {
		return 0, fmt.Errorf("%s: file extension needs to be .parquet or .parquet.zst", filename)
	}
	// keep an existing file until the export is complete
	part := filename + ".part"
	file, err := os.Create(part)
	if err != nil {
		return 0, fmt.Errorf("exporting records: %w", err)
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, os.Remove(part))
		} else if err = os.Rename(part, filename); err != nil {
			err = fmt.Errorf("exporting records: %w", err)
		}
	}()
	defer func() { err = errors.Join(err, file.Close()) }()

	var out io.Writer = file
	if strings.HasSuffix(filename, ".zst") {
		encoder, encoderErr := zstd.NewWriter(file)
		if encoderErr != nil {
			return 0, fmt.Errorf("exporting records: %w", encoderErr)
		}
		defer func() { err = errors.Join(err, encoder.Close()) }()
		out = encoder
	}
	return s.export(ctx, out, batch)
}

func (s *Store) export(ctx context.Context, out io.Writer, batch int) (count int, err error) {
	w := parquet.NewGenericWriter[row](out)
	err = s.Each(ctx, Query{}, func(r Record) error {
		count++
		v := row{
			ID: r.ID, PID: r.PID, Source: r.Source.String(), ResourceURL: r.ResourceURL,
			LastModified: timestamp(r.Modified), LastFetched: timestamp(r.Fetched),
			RawMetadata: string(r.Raw),
		}
		if r.PIDType != nil {
			pidType := int32(*r.PIDType)
			v.PIDType = &pidType
		}
		if r.RawType != nil {
			// the metadata are no longer compressed
			mime := strings.TrimSuffix(*r.RawType, zstdSuffix)
			v.RawMetadataType = &mime
		}
		if _, err := w.Write([]row{v}); err != nil {
			return fmt.Errorf("exporting record %s: %w", r.PID, err)
		}
		if count%batch == 0 {
			return w.Flush()
		}
		return nil
	})
	if err != nil {
		return count, err
	}
	if err := w.Close(); err != nil {
		return count, fmt.Errorf("exporting records: %w", err)
	}
	return count, nil
}

// timestamp parses a date in one of the formats used by SQLite. It returns
// microseconds since 1970, or 0 if there is no valid date, which is null in the
// Parquet file. The parquet package only supports this for integers.
func timestamp(value *string) int64 {
	if value == nil {
		return 0
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02 15:04:05Z07:00", "2006-01-02 15:04:05", "2006-01-02T15:04:05", time.DateOnly} {
		if t, err := time.Parse(layout, *value); err == nil {
			return t.UnixMicro()
		}
	}
	return 0
}
