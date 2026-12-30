package metadata

import (
	"errors"
	"fmt"
	"slices"
	"unicode/utf8"
)

var (
	// ErrUnsupported identifies an unavailable format, operation or field.
	ErrUnsupported = errors.New("metadata: unsupported")
	// ErrInvalidPatch identifies a malformed change or invalid text value.
	ErrInvalidPatch = errors.New("metadata: invalid patch")
)

// Operation describes how a change affects the selected field.
type Operation string

const (
	// Set replaces the complete list of values.
	Set Operation = "set"
	// Add appends values in order to a multi-value field.
	Add Operation = "add"
	// Remove deletes the field and requires an empty Values slice.
	Remove Operation = "remove"
)

// Change replaces all values, appends values, or removes the entire field.
type Change struct {
	Frame  *int      `json:"frame,omitempty"` // Zero-based frame, or nil for a global change.
	Op     Operation `json:"op"`
	Field  Field     `json:"field"`
	Values []string  `json:"values,omitempty"`
}

// Patch is applied in order. Omitted fields keep their values.
type Patch []Change

// FieldCapabilities describes the operations on one normalized field.
// Add requires a field that supports multiple values.
type FieldCapabilities struct {
	Read     bool `json:"read,omitempty"`
	Set      bool `json:"set,omitempty"`
	Add      bool `json:"add,omitempty"`
	Remove   bool `json:"remove,omitempty"`
	Multiple bool `json:"multiple,omitempty"`
}

// Capabilities describes the operations offered by a format adapter.
// CanWrite, CanAdd and CanRemove summarize support across fields. Consult
// Fields and FieldConstraints for an individual field. CanRewriteLosslessly
// means edits preserve encoded pixels. CanSanitize indicates support for
// privacy cleanup. Both operations can have file-specific restrictions.
type Capabilities struct {
	// NativeEdit identifies the separate format-specific patch API. Its
	// operations may affect displayed colors and are excluded from CanWrite.
	NativeEdit             string                      `json:"nativeEdit,omitempty"`
	FieldDefinitions       map[Field]FieldDefinition   `json:"fieldDefinitions,omitempty"`
	CanWrite               bool                        `json:"canWrite"`
	CanAdd                 bool                        `json:"canAdd"`
	CanRemove              bool                        `json:"canRemove"`
	SupportedStandards     []string                    `json:"supportedStandards"`
	SupportedFields        []Field                     `json:"supportedFields"`
	SupportsCustomFields   bool                        `json:"supportsCustomFields"`
	SupportsUnicode        bool                        `json:"supportsUnicode"`
	SupportsMultipleValues bool                        `json:"supportsMultipleValues"`
	SupportsRawMetadata    bool                        `json:"supportsRawMetadata"`
	FieldConstraints       map[Field]FieldConstraints  `json:"fieldConstraints"`
	SupportsFrameMetadata  bool                        `json:"supportsFrameMetadata"`
	Format                 string                      `json:"format"`
	CanRead                bool                        `json:"canRead"`
	CanWriteICC            bool                        `json:"canWriteICC,omitempty"`
	CanRewriteLosslessly   bool                        `json:"canRewriteLosslessly"`
	CanSanitize            bool                        `json:"canSanitize,omitempty"`
	Fields                 map[Field]FieldCapabilities `json:"fields"`
}

// Validate checks the entire patch against the advertised capabilities.
func (c Capabilities) Validate(p Patch) error {
	_, err := c.prepare(p)
	return err
}

func (c Capabilities) prepare(p Patch) (Patch, error) {
	if !c.CanRewriteLosslessly {
		return nil, fmt.Errorf("%w: %q has no lossless metadata writer", ErrUnsupported, c.Format)
	}
	for i, change := range p {
		if err := c.validateChange(change); err != nil {
			return nil, fmt.Errorf("%s change %d (%s %q): %w", c.Format, i, change.Op, change.Field, err)
		}
	}
	if c.Fields[DPI].Set && c.Fields[XResolution].Set && c.Fields[YResolution].Set && c.Fields[ResolutionUnit].Set {
		return expandDPI(c.Format, p)
	}
	return p, nil
}

func (c Capabilities) validateChange(change Change) error {
	if change.Frame != nil {
		if *change.Frame < 0 {
			return fmt.Errorf("%w: negative frame index", ErrInvalidPatch)
		}
		if !c.SupportsFrameMetadata || c.FieldConstraints[change.Field].GlobalOnly {
			return fmt.Errorf("%w: frame metadata", ErrUnsupported)
		}
	}
	if change.Field == "" {
		return fmt.Errorf("%w: missing field", ErrInvalidPatch)
	}
	field := c.Fields[change.Field]
	switch change.Op {
	case Set, Add:
		if len(change.Values) == 0 {
			return fmt.Errorf("%w: missing values", ErrInvalidPatch)
		}
		if (change.Op == Set && !field.Set) || (change.Op == Add && (!field.Add || !field.Multiple)) {
			return ErrUnsupported
		}
		if !field.Multiple && len(change.Values) > 1 {
			return fmt.Errorf("%w: field accepts one value", ErrInvalidPatch)
		}
		if c.SupportsFrameMetadata && (change.Field == FrameDuration || change.Field == LoopCount) {
			return validateTiming(c.Format, change)
		}
		for _, v := range change.Values {
			if err := catalog[change.Field].validate(c.Format, change.Field, v); err != nil {
				return err
			}
			if !utf8.ValidString(v) {
				return fmt.Errorf("%w: text must be UTF-8", ErrInvalidPatch)
			}
		}
	case Remove:
		if len(change.Values) != 0 {
			return fmt.Errorf("%w: remove takes no values", ErrInvalidPatch)
		}
		if !field.Remove {
			return ErrUnsupported
		}
	default:
		return fmt.Errorf("%w: unknown operation", ErrInvalidPatch)
	}
	return nil
}

// Apply returns an independent copy of the normalized fields with the patch
// applied. Native blocks belong to the source document and are never edited here.
func (c Capabilities) Apply(fields Fields, p Patch) (Fields, error) {
	p, err := c.prepare(p)
	if err != nil {
		return nil, err
	}
	for _, change := range p {
		if change.Frame != nil {
			return nil, fmt.Errorf("%w: Apply takes fields for a single scope", ErrUnsupported)
		}
	}
	out := make(Fields, len(fields))
	for k, values := range fields {
		out[k] = slices.Clone(values)
	}
	for _, change := range p {
		switch change.Op {
		case Set:
			out[change.Field] = slices.Clone(change.Values)
		case Add:
			out[change.Field] = append(out[change.Field], change.Values...)
		case Remove:
			delete(out, change.Field)
		}
	}
	return out, nil
}
