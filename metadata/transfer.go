package metadata

import (
	"fmt"
	"maps"
	"slices"
)

// TransferOptions selects global fields for [Registry.MapToFormat]. The zero
// value copies the seven shared text fields. A non-nil Fields slice selects
// exactly those keys, including none for an empty slice. All and Fields are
// mutually exclusive. Strict rejects the patch if a selected source value
// cannot be represented. Missing source fields leave the destination intact.
type TransferOptions struct {
	Fields []Field
	All    bool // Include all portable fields, including location and serial numbers.
	Strict bool
}

// SkippedField explains why a source field could not be transferred.
type SkippedField struct {
	Frame  *int   `json:"frame,omitempty"` // Zero-based frame, or nil for a global field.
	Field  Field  `json:"field"`
	Reason string `json:"reason"`
}

// Path identifies the field using the same syntax as the CLI's -set-metadata.
func (s SkippedField) Path() string {
	if s.Frame != nil {
		return fmt.Sprintf("frame[%d].%s", *s.Frame, s.Field)
	}
	return string(s.Field)
}

// TransferPlan describes a proposed transfer. The destination writer still
// has to check constraints specific to the actual file.
type TransferPlan struct {
	Patch   Patch          `json:"patch,omitempty"`
	Skipped []SkippedField `json:"skipped,omitempty"`
	// Warnings describe preview and playback changes outside strict field validation.
	Warnings []string `json:"warnings,omitempty"`
	// CopyICC requests a separate SetICCProfile with the source profile.
	// Binary profiles are never part of Patch or the serialized plan.
	CopyICC bool `json:"copyICC,omitempty"`
}

// ICCProfile identifies a skipped binary profile in a conversion plan.
// It is not a normalized field for patches or custom selections.
const ICCProfile Field = "iccProfile"

// MapToFormat plans a copy of global text and capture fields. Set replaces all
// existing values for a copied field. Absent and unselected fields remain
// untouched. Native packets, frame fields and pixel layout declarations are never copied.
func (r *Registry) MapToFormat(src Fields, format string, opts TransferOptions) (TransferPlan, error) {
	var plan TransferPlan
	e, err := r.lookup(format)
	if err != nil {
		return plan, err
	}
	if !e.caps.CanRewriteLosslessly {
		return plan, fmt.Errorf("%w: %q has no lossless metadata writer", ErrUnsupported, format)
	}
	if opts.All && opts.Fields != nil {
		return plan, fmt.Errorf("%w: choose All or Fields", ErrInvalidPatch)
	}
	for _, f := range opts.Fields {
		if !catalog[f].Portable {
			return plan, fmt.Errorf("%w: %q is not a portable metadata field", ErrUnsupported, f)
		}
	}
	fields := opts.Fields
	if opts.All {
		fields = slices.DeleteFunc(slices.Sorted(maps.Keys(src)), func(f Field) bool { return !catalog[f].Portable })
	} else if fields == nil {
		fields = sharedText
	}
	if len(fields) == 0 {
		return plan, nil
	}
	return r.PlanConversion(&Metadata{Fields: src}, &Metadata{Format: format}, ConversionOptions{
		Policy: PolicyCustom, Fields: fields, Strict: opts.Strict,
	})
}
