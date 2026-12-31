// Package jsonutils provides options and helpers for encoding/json/v2.
package jsonutils

import (
	jsonv1 "encoding/json"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
)

// External are the options for reading JSON from other services and files.
// They sometimes have duplicate names (the last is used) or invalid UTF-8,
// which shouldn't make the metadata unreadable.
var External = json.JoinOptions(
	jsontext.AllowDuplicateNames(true),
	jsontext.AllowInvalidUTF8(true),
)

// Partial are the options for reading external JSON where values of an
// unexpected type are left out. All other values are read, and the first
// problem is returned as error.
var Partial = json.JoinOptions(External, jsonv1.ReportErrorsWithLegacySemantics(true))

// Indent formats JSON for people to read.
func Indent(b []byte) ([]byte, error) {
	if len(b) == 0 {
		return b, nil
	}
	v := jsontext.Value(b).Clone()
	if err := v.Indent(jsontext.WithIndent("  ")); err != nil {
		return nil, fmt.Errorf("formatting JSON: %w", err)
	}
	return v, nil
}
