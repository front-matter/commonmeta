package commonmeta

import (
	"bufio"
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"slices"

	"github.com/front-matter/commonmeta/schemautils"
	"github.com/front-matter/commonmeta/utils"
	"sigs.k8s.io/yaml"
)

type Writer struct {
	w *bufio.Writer
}

// NewWriter returns a new Writer that writes to w.
func NewWriter(w io.Writer) *Writer {
	return &Writer{
		w: bufio.NewWriter(w),
	}
}

// Write writes commonmeta metadata.
func Write(data Data) ([]byte, error) {
	output, err := json.Marshal(Normalize(data))
	if err != nil {
		return nil, fmt.Errorf("writing commonmeta: %w", err)
	}
	// commonmeta documents are lists
	if err := schemautils.JSONSchemaErrors(slices.Concat([]byte("["), output, []byte("]"))); err != nil {
		return nil, err
	}
	return output, nil
}

// WriteAll writes commonmeta metadata in slice format into different serialization formats.
func WriteAll(list []Data, extension string) ([]byte, error) {
	var output []byte
	var err error
	works := make([]Data, len(list))
	for i, v := range list {
		works[i] = Normalize(v)
	}
	switch extension {
	case ".yaml":
		output, err = json.Marshal(works)
		if err != nil {
			return nil, fmt.Errorf("writing commonmeta: %w", err)
		}
		// convert from JSON to use the field names of the schema
		output, err = yaml.JSONToYAML(output)
		if err != nil {
			return nil, fmt.Errorf("writing commonmeta: %w", err)
		}
	case ".json":
		output, err = json.Marshal(works)
		if err != nil {
			return nil, fmt.Errorf("writing commonmeta: %w", err)
		}
		err = schemautils.JSONSchemaErrors(output)
		if err != nil {
			return nil, err
		}
	case ".jsonl":
		buffer := &bytes.Buffer{}
		encoder := jsontext.NewEncoder(buffer)
		for _, item := range works {
			err = json.MarshalEncode(encoder, item)
			if err != nil {
				return nil, fmt.Errorf("writing commonmeta: %w", err)
			}
		}
		output = buffer.Bytes()
	case ".sqlite":
		buffer := &bytes.Buffer{}
		// Create a TABLE definition for ROR organizations optimized for SQLite
		tableDef := `-- ROR Organizations SQL Schema
-- This schema is optimized for SQLite and includes indices for faster queries
DROP TABLE IF EXISTS organizations;
CREATE TABLE organizations (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    status TEXT NOT NULL,
    established INTEGER,
    types JSON,
    names JSON,
    country_code TEXT,
    country_name TEXT,
    latitude REAL,
    longitude REAL,
    city TEXT,
    wikipedia_url TEXT,
    website_url TEXT,
    external_ids JSON,
    relationships JSON,
    created_at TEXT,
    updated_at TEXT
);

-- Indices for faster queries (SQLite syntax)
CREATE INDEX idx_organizations_name ON organizations(name);
CREATE INDEX idx_organizations_country ON organizations(country_code);
CREATE INDEX idx_organizations_types ON organizations(json_extract(types, '$'));
CREATE INDEX idx_organizations_external_ids ON organizations(json_extract(external_ids, '$.grid.preferred'));
`
		buffer.WriteString(tableDef)
		buffer.WriteString("BEGIN TRANSACTION;\n\n")

		for _, item := range list {
			var status, website, wikipedia string
			var countryCode, countryName, cityName string

			mainInsert := fmt.Sprintf("INSERT INTO organizations ("+
				"id, status, country_code, country_name, city, "+
				"wikipedia_url, website_url) "+
				"VALUES ('%s', '%s', '%s', '%s', '%s', '%s', '%s');\n",
				utils.EscapeSQL(item.ID),
				utils.EscapeSQL(status),
				utils.EscapeSQL(countryCode),
				utils.EscapeSQL(countryName),
				utils.EscapeSQL(cityName),
				utils.EscapeSQL(wikipedia),
				utils.EscapeSQL(website))
			buffer.WriteString(mainInsert)
		}
		buffer.WriteString("\nCOMMIT;\n")

		output = buffer.Bytes()
	default:
		return output, errors.New("unsupported file format")
	}

	return output, nil
}
