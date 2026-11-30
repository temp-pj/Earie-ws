package catalogbuild

import (
	"bytes"
	"encoding/json"
	"fmt"
)

// Encode writes the three files as JSON without HTML escaping, indented by two
// spaces and ending in exactly one newline. Equal Builds give equal bytes.
func Encode(b Build) (Files, error) {
	catalog, err := encodeJSON(b.Catalog)
	if err != nil {
		return Files{}, fmt.Errorf("encode catalog.json: %w", err)
	}
	manifest, err := encodeJSON(b.Manifest)
	if err != nil {
		return Files{}, fmt.Errorf("encode manifest.json: %w", err)
	}
	projection, err := encodeJSON(b.Projection)
	if err != nil {
		return Files{}, fmt.Errorf("encode catalog-projection.json: %w", err)
	}
	return Files{Catalog: catalog, Manifest: manifest, Projection: projection}, nil
}

func encodeJSON(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil { // Encode appends the single trailing newline.
		return nil, err
	}
	return buf.Bytes(), nil
}
