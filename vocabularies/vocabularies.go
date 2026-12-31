package vocabularies

import (
	"embed"
	"fmt"
)

//go:embed *.json
var Files embed.FS

var SPDXFile = "licenses.json"

func LoadVocabulary(name string) ([]byte, error) {
	var output []byte

	switch name {
	case "SPDX.Licenses":
		output, _ = Files.ReadFile(SPDXFile)
	default:
		return output, fmt.Errorf("unsupported vocabulary: %s", name)
	}
	return output, nil
}
