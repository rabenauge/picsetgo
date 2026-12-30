package metadata

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"unicode/utf8"
)

// MaxSidecarBytes bounds the normalized JSON exchanged by files and the browser.
const MaxSidecarBytes = 16 << 20

// ExportJSON exports normalized global and per-frame fields, including personal
// data. Native blocks, ICC, protected declarations and decoder details stay out.
func ExportJSON(m *Metadata) ([]byte, error) {
	if m == nil {
		return nil, fmt.Errorf("%w: missing metadata", ErrInvalidPatch)
	}
	selectFields := func(src Fields) Fields {
		dst := make(Fields)
		for key, values := range src {
			if d, ok := LookupField(key); ok && !d.Protected && len(values) > 0 {
				dst[key] = values
			}
		}
		return dst
	}
	doc := struct {
		Version int      `json:"version"`
		Fields  Fields   `json:"fields"`
		Frames  []Fields `json:"frameFields,omitempty"`
	}{Version: 1, Fields: selectFields(m.Fields)}
	for _, fields := range m.FrameFields {
		doc.Frames = append(doc.Frames, selectFields(fields))
	}
	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, err
	}
	if len(data)+1 > MaxSidecarBytes {
		return nil, fmt.Errorf("metadata: sidecar exceeds %d bytes", MaxSidecarBytes)
	}
	return append(data, '\n'), nil
}

// ImportJSON prepares ordered Set operations for a sidecar or the fields of
// a full metadata report. Missing fields are never deleted. The destination
// registry validates the whole patch before writing.
func ImportJSON(data []byte) (Patch, error) {
	if len(data) > MaxSidecarBytes || !utf8.Valid(data) {
		return nil, fmt.Errorf("%w: invalid or oversized JSON", ErrInvalidPatch)
	}
	// Check the envelope before allocating potentially large field arrays.
	// An unversioned inspection report can include other container details.
	var envelope struct {
		Version json.RawMessage `json:"version"`
	}
	if err := json.Unmarshal(data, &envelope); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidPatch, err)
	}
	type values map[Field][]*string
	var doc struct {
		Version int      `json:"version"`
		Fields  values   `json:"fields"`
		Frames  []values `json:"frameFields"`
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	if envelope.Version != nil {
		dec.DisallowUnknownFields()
	}
	if err := dec.Decode(&doc); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidPatch, err)
	}
	if envelope.Version != nil && doc.Version != 1 || doc.Fields == nil && doc.Frames == nil {
		return nil, fmt.Errorf("%w: expected metadata fields or version 1 sidecar", ErrInvalidPatch)
	}
	var patch Patch
	add := func(fields values, frame *int) error {
		for _, key := range slices.Sorted(maps.Keys(fields)) {
			def, ok := LookupField(key)
			if !ok || def.Protected || len(fields[key]) == 0 {
				return fmt.Errorf("%w: unknown, protected or empty field %q", ErrInvalidPatch, key)
			}
			c := Change{Field: key, Op: Set, Frame: frame}
			for _, v := range fields[key] {
				if v == nil {
					return fmt.Errorf("%w: null value in %q", ErrInvalidPatch, key)
				}
				c.Values = append(c.Values, *v)
			}
			patch = append(patch, c)
		}
		return nil
	}
	if err := add(doc.Fields, nil); err != nil {
		return nil, err
	}
	for i, fields := range doc.Frames {
		if err := add(fields, new(i)); err != nil {
			return nil, err
		}
	}
	return patch, nil
}
