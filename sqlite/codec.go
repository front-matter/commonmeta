package sqlite

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"

	"github.com/klauspost/compress/zstd"
)

// zstdSuffix is added to the media type of compressed metadata.
const zstdSuffix = "+zstd"

// dictionaryKey is the setting with the dictionary for compressed metadata.
// Dictionaries that are no longer used for new records have their id added.
const dictionaryKey = "zstd_raw_metadata_dict"

var (
	zstdMagic       = []byte{0x28, 0xb5, 0x2f, 0xfd}
	dictionaryMagic = []byte{0x37, 0xa4, 0x30, 0xec}
)

// codec compresses and decompresses the metadata in a database.
type codec struct {
	encoder *zstd.Encoder
	decoder *zstd.Decoder
}

func newCodec(ctx context.Context, s *Store) (*codec, error) {
	dictionaries, err := s.dictionaries(ctx)
	if err != nil {
		return nil, fmt.Errorf("reading zstd dictionaries: %w", err)
	}
	encoder, err := zstd.NewWriter(nil, zstd.WithEncoderConcurrency(1))
	if err != nil {
		return nil, fmt.Errorf("zstd: %w", err)
	}
	decoder, err := zstd.NewReader(nil, zstd.WithDecoderConcurrency(1), zstd.WithDecoderDicts(dictionaries...))
	if err != nil {
		return nil, fmt.Errorf("zstd: %w", err)
	}
	return &codec{encoder: encoder, decoder: decoder}, nil
}

func (c *codec) close() {
	c.decoder.Close()
	_ = c.encoder.Close() // only used for blocks, nothing to write
}

func (c *codec) encode(raw []byte) []byte {
	return c.encoder.EncodeAll(raw, nil)
}

// decode decompresses metadata. Databases can also have uncompressed metadata.
func (c *codec) decode(value []byte) ([]byte, error) {
	if !bytes.HasPrefix(value, zstdMagic) {
		return value, nil
	}
	raw, err := c.decoder.DecodeAll(value, nil)
	if errors.Is(err, zstd.ErrUnknownDictionary) {
		return nil, fmt.Errorf("the database doesn't have the zstd dictionary (%s): %w", dictionaryKey, err)
	}
	if err != nil {
		return nil, fmt.Errorf("decompressing metadata: %w", err)
	}
	return raw, nil
}

// dictionaries returns the zstd dictionaries in a database, one for each id.
func (s *Store) dictionaries(ctx context.Context) (list [][]byte, err error) {
	ok, err := s.hasTable(ctx, "pidbox_meta")
	if err != nil || !ok {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT value FROM pidbox_meta WHERE key = ? OR key GLOB ? || ':*'`, dictionaryKey, dictionaryKey)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		var value sql.RawBytes
		if err := rows.Scan(&value); err != nil {
			return nil, err
		}
		known := slices.ContainsFunc(list, func(d []byte) bool { return len(value) >= 8 && bytes.Equal(d[4:8], value[4:8]) })
		if len(value) >= 8 && bytes.HasPrefix(value, dictionaryMagic) && !known {
			list = append(list, bytes.Clone(value))
		}
	}
	return list, rows.Err()
}
