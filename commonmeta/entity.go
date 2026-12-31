package commonmeta

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"path"
	"slices"
	"strings"

	"github.com/front-matter/commonmeta/jsonutils"
	"github.com/front-matter/commonmeta/schemautils"
	"github.com/front-matter/commonmeta/utils"
	"sigs.k8s.io/yaml"
)

// ErrUnknownEntity is returned for metadata that are not a work, person,
// organization or container.
var ErrUnknownEntity = errors.New("not a work, person, organization or container")

// Entity is an item in a commonmeta document. Exactly one of the fields is set.
type Entity struct {
	Work         *Data
	Person       *Person
	Organization *Organization
	Container    *Container
}

// MarshalJSON writes the entity that is set.
func (e Entity) MarshalJSON() ([]byte, error) {
	switch {
	case e.Work != nil:
		return json.Marshal(e.Work)
	case e.Person != nil:
		return json.Marshal(e.Person)
	case e.Organization != nil:
		return json.Marshal(e.Organization)
	case e.Container != nil:
		return json.Marshal(e.Container)
	}
	return nil, ErrUnknownEntity
}

// Works returns the works in a list of entities.
func Works(entities []Entity) []Data {
	var works []Data
	for _, e := range entities {
		if e.Work != nil {
			works = append(works, *e.Work)
		}
	}
	return works
}

// LoadEntities loads all works, persons, organizations and containers from a
// JSON file, which can have a single entity or a list.
func LoadEntities(filename string) ([]Entity, error) {
	if path.Ext(filename) != ".json" {
		return nil, errors.New("invalid file extension")
	}
	b, err := os.ReadFile(filename)
	if err != nil {
		return nil, fmt.Errorf("reading commonmeta file: %w", err)
	}

	items := []jsontext.Value{b}
	if trimmed := bytes.TrimSpace(b); len(trimmed) > 0 && trimmed[0] == '[' {
		if err := json.Unmarshal(b, &items, jsonutils.External); err != nil {
			return nil, fmt.Errorf("parsing commonmeta: %w", err)
		}
	}
	entities := make([]Entity, len(items))
	for i, item := range items {
		if entities[i], err = ReadEntity(item); err != nil {
			return nil, fmt.Errorf("parsing commonmeta item %d: %w", i, err)
		}
	}
	return entities, nil
}

// ReadEntity parses a single work, person, organization or container.
func ReadEntity(item []byte) (Entity, error) {
	var e Entity
	var fields map[string]jsontext.Value
	if err := json.Unmarshal(item, &fields, jsonutils.External); err != nil {
		return e, err
	}
	for _, name := range []string{"titles", "descriptions", "date", "contentHTML", "fundingReferences"} {
		if _, ok := fields[name]; ok {
			return e, fmt.Errorf("field %q: %w", name, ErrLegacySchema)
		}
	}
	var target any
	switch entityKind(fields) {
	case "work":
		e.Work = new(Data)
		target = e.Work
	case "person":
		e.Person = new(Person)
		target = e.Person
	case "organization":
		e.Organization = new(Organization)
		target = e.Organization
	case "container":
		e.Container = new(Container)
		target = e.Container
	default:
		return e, ErrUnknownEntity
	}
	if err := json.Unmarshal(item, target, json.RejectUnknownMembers(true)); err != nil {
		return Entity{}, err
	}
	return e, nil
}

// entityKind tells what kind of entity has these fields. The schema has no
// field for this, it depends on the identifier and the fields that are used.
func entityKind(fields map[string]jsontext.Value) string {
	has := func(names ...string) bool {
		return slices.ContainsFunc(names, func(name string) bool { return fields[name] != nil })
	}
	var id string
	if has("id") {
		// an id that is not a string is an error when the entity is parsed
		_ = json.Unmarshal(fields["id"], &id)
	}
	_, _, category := utils.ValidateIDCategory(id)
	switch {
	case category == "Person":
		return "person"
	case category == "Organization":
		return "organization"
	case has("id") && has("type"):
		return "work"
	case has("given_name", "family_name"):
		return "person"
	case has("acronym", "established", "status", "types"):
		return "organization"
	case !has("id") && (has("title") || has("identifiers") && has("type")):
		return "container"
	}
	return ""
}

// WriteEntity writes a single work, person, organization or container.
func WriteEntity(e Entity) ([]byte, error) {
	output, err := encodeList([]Entity{e.normalize()}, ".json")
	if err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(bytes.TrimPrefix(output, []byte("[")), []byte("]")), nil
}

// WriteEntities writes a list of works, persons, organizations and containers.
// Supported file extensions are .json, .jsonl and .yaml.
func WriteEntities(entities []Entity, extension string) ([]byte, error) {
	list := make([]Entity, len(entities))
	for i, e := range entities {
		list[i] = e.normalize()
	}
	return encodeList(list, extension)
}

// encodeList writes a list in the format for the file extension.
func encodeList[T any](list []T, extension string) ([]byte, error) {
	if extension == ".jsonl" {
		buffer := &bytes.Buffer{}
		encoder := jsontext.NewEncoder(buffer)
		for _, item := range list {
			if err := json.MarshalEncode(encoder, item); err != nil {
				return nil, fmt.Errorf("writing commonmeta: %w", err)
			}
		}
		return buffer.Bytes(), nil
	}

	output, err := json.Marshal(list)
	if err != nil {
		return nil, fmt.Errorf("writing commonmeta: %w", err)
	}
	switch extension {
	case ".json":
		if err := schemautils.JSONSchemaErrors(output); err != nil {
			return nil, err
		}
		return output, nil
	case ".yaml":
		// convert from JSON to use the field names of the schema
		output, err = yaml.JSONToYAML(output)
		if err != nil {
			return nil, fmt.Errorf("writing commonmeta: %w", err)
		}
		return output, nil
	}
	return nil, errors.New("unsupported file format")
}

// normalize returns a copy of the entity that conforms to the commonmeta schema.
func (e Entity) normalize() Entity {
	switch {
	case e.Work != nil:
		v := Normalize(*e.Work)
		e.Work = &v
	case e.Person != nil:
		v := *e.Person
		v.DateUpdated = date(v.DateUpdated)
		v.AssertedBy = NormalizeProvider(v.AssertedBy)
		v.Affiliations = filter(v.Affiliations, func(a *Affiliation) bool {
			return a.Identifier != "" || a.Name != ""
		})
		v.Identifiers = normalizeIdentifiers(v.Identifiers)
		v.URLs = normalizeURLs(v.URLs)
		e.Person = &v
	case e.Organization != nil:
		v := *e.Organization
		v.DateUpdated = date(v.DateUpdated)
		v.AssertedBy = NormalizeProvider(v.AssertedBy)
		v.Status = oneOf(enum("organization", "status"), strings.ToLower(v.Status), "")
		v.Identifiers = normalizeIdentifiers(v.Identifiers)
		v.URLs = normalizeURLs(v.URLs)
		e.Organization = &v
	case e.Container != nil:
		v := normalizeContainer(*e.Container)
		v.DateUpdated = date(v.DateUpdated)
		v.AssertedBy = NormalizeProvider(v.AssertedBy)
		e.Container = &v
	}
	return e
}

func normalizeIdentifiers(list []Identifier) []Identifier {
	return filter(list, func(v *Identifier) bool {
		if v.Scheme == "" {
			assertedBy := v.AssertedBy
			*v = NewIdentifier(v.Identifier, v.IdentifierType)
			v.AssertedBy = assertedBy
		}
		return v.Identifier != ""
	})
}

func normalizeURLs(list []NamedURL) []NamedURL {
	return filter(list, func(v *NamedURL) bool {
		v.URL = uri(v.URL)
		return v.URL != ""
	})
}
