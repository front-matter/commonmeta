package commonmeta

import (
	"encoding/json/v2"
	"fmt"
	"slices"
	"sync"

	commonmetaschema "codeberg.org/front-matter/commonmeta-schema"
)

// SchemaVersion is the URI of the commonmeta schema version that is written.
const SchemaVersion = commonmetaschema.SchemaV1_0ID

// schemaDef is the part of a JSON Schema definition needed to look up enums.
type schemaDef struct {
	Ref        string               `json:"$ref"`
	Enum       []string             `json:"enum"`
	Items      *schemaDef           `json:"items"`
	Properties map[string]schemaDef `json:"properties"`
}

// loadDefs parses the definitions of the embedded commonmeta schema.
var loadDefs = sync.OnceValue(func() map[string]schemaDef {
	var schema struct {
		Defs map[string]schemaDef `json:"$defs"`
	}
	b, err := commonmetaschema.Schema("1.0")
	if err == nil {
		err = json.Unmarshal(b, &schema)
	}
	if err != nil {
		// the schema is compiled into the binary
		panic(fmt.Errorf("loading embedded commonmeta schema: %w", err))
	}
	return schema.Defs
})

// enum returns the allowed values of a schema definition, or of one of its
// nested properties. For arrays these are the properties of the items.
func enum(name string, properties ...string) []string {
	def := loadDefs()[name]
	for _, p := range properties {
		def = def.Properties[p]
		if def.Items != nil {
			def = *def.Items
		}
	}
	return def.Enum
}

// oneOf returns value if it is in the list of allowed values, otherwise fallback.
func oneOf(allowed []string, value string, fallback string) string {
	if slices.Contains(allowed, value) {
		return value
	}
	return fallback
}
