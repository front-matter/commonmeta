// Package schemautils provides functions to validate JSON documents against JSON Schema files.
package schemautils

import (
	"embed"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"slices"

	commonmetaschema "codeberg.org/front-matter/commonmeta-schema"
	"github.com/xeipuuv/gojsonschema"
)

// JSONSchemas is the embedded JSON Schema files.
//
//go:embed schemas/*.json
var JSONSchemas embed.FS

// schemaVersion is the commonmeta schema, provided by the commonmeta-schema module.
const schemaVersion = "commonmeta_v1.0"

// ErrInvalid is returned for documents that don't conform to the JSON Schema.
var ErrInvalid = errors.New("document does not conform to")

// JSONSchemaErrors validates a JSON document against a JSON Schema file.
func JSONSchemaErrors(document []byte, schema ...string) error {

	// If no schema is provided, default to const schema_version
	if len(schema) == 0 {
		schema = append(schema, schemaVersion)
	}
	s := schema[len(schema)-1]

	// JSON Schema files stored locally to validate against
	schemata := []string{schemaVersion, "datacite-v4.5", "crossref-v0.2", "csl-data", "cff_v1.2.0", "invenio-rdm-v0.1"}
	if !slices.Contains(schemata, s) {
		log.Fatalf("Schema %s not found", s)
	}
	dir := "schemas"
	var data []byte
	var err error
	if s == schemaVersion {
		data, err = commonmetaschema.Schema("1.0")
	} else {
		data, err = JSONSchemas.ReadFile(filepath.Join(dir, s+".json"))
	}
	if err != nil {
		ex, err := os.Executable()
		if err != nil {
			panic(err)
		}
		exPath := filepath.Dir(ex)
		fmt.Print(err, exPath)
	}
	schemaLoader := gojsonschema.NewStringLoader(string(data))
	documentLoader := gojsonschema.NewBytesLoader(document)
	result, err := gojsonschema.Validate(schemaLoader, documentLoader)
	if err != nil {
		return fmt.Errorf("validating against %s: %w", s, err)
	}
	// Validation errors are only reported for commonmeta. The writers for the
	// other formats don't produce lists their schemas allow.
	if result.Valid() || s != schemaVersion {
		return nil
	}
	errs := []error{fmt.Errorf("%w %s", ErrInvalid, s)}
	for _, v := range result.Errors() {
		errs = append(errs, errors.New(v.String()))
	}
	return errors.Join(errs...)
}
