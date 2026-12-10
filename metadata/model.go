// Package metadata provides the shared model and adapter contracts for reading
// and editing image metadata without decoding pixels. A Registry contains only
// the adapters explicitly registered by its caller. The core imports no codecs.
package metadata

import "encoding/json"

// Field identifies a normalized descriptive text field. Adapters may expose
// additional keys through Capabilities.Fields.
type Field string

const (
	Title       Field = "title"
	Authors     Field = "authors"
	Comments    Field = "comments"
	Copyright   Field = "copyright"
	Description Field = "description"
	Keywords    Field = "keywords"
	Software    Field = "software"
)

// Fields holds UTF-8 text in source order. An absent key means unknown or
// absent. A single empty string represents a present, empty text value.
type Fields map[Field][]string

// NativeBlock identifies a native payload in its original encoding. Name may
// repeat (for example IFF ANNO chunks). JSON encodes Data as base64.
type NativeBlock struct {
	Frame    *int   `json:"frame,omitempty"` // Zero-based frame, or nil for global metadata.
	Standard string `json:"standard"`
	Name     string `json:"name"`
	Source   string `json:"source,omitempty"`
	Data     []byte `json:"data"`
}

// HardwareMetadata contains the public fields supplied by a hardware decoder.
type HardwareMetadata struct {
	System string          `json:"system"`
	Fields json.RawMessage `json:"fields,omitempty"`
}

// Metadata keeps normalized text, technical information and native sources
// separate. Unknown dimensions are zero and omitted from JSON. DecoderFields
// holds additional fields from an already decoded image as a JSON object.
type Metadata struct {
	Format        string            `json:"format,omitempty"`
	Variant       string            `json:"variant,omitempty"`
	Width         int               `json:"width,omitempty"`
	Height        int               `json:"height,omitempty"`
	Fields        Fields            `json:"fields,omitempty"`
	PageIndex     *int              `json:"pageIndex,omitempty"` // Zero-based selected page, if applicable.
	PageCount     int               `json:"pageCount,omitempty"`
	FrameFields   []Fields          `json:"frameFields,omitempty"`
	Native        []NativeBlock     `json:"native,omitempty"`
	DecoderFields json.RawMessage   `json:"decoderFields,omitempty"`
	Hardware      *HardwareMetadata `json:"hardware,omitempty"`
	Warnings      []string          `json:"warnings,omitempty"`
}
