package metadata

import (
	"fmt"
	"slices"
)

// TransferOptions selects normalized descriptive fields. A nil Fields slice
// selects all seven shared fields. Strict rejects the entire patch if any
// selected value present in the source cannot be represented.
type TransferOptions struct {
	Fields []Field
	Strict bool
}

// SkippedField explains why a source field could not be transferred.
type SkippedField struct {
	Field  Field  `json:"field"`
	Reason string `json:"reason"`
}

// TransferPlan describes a proposed transfer. The destination writer still
// has to check constraints specific to the actual file.
type TransferPlan struct {
	Patch   Patch          `json:"patch,omitempty"`
	Skipped []SkippedField `json:"skipped,omitempty"`
}

// MapToFormat plans a copy of global descriptive fields. Set replaces all
// existing values for a copied field. Absent and unselected fields remain
// untouched. Native packets, frame fields and technical keys are never copied.
func (r *Registry) MapToFormat(src Fields, format string, opts TransferOptions) (TransferPlan, error) {
	var plan TransferPlan
	e, err := r.lookup(format)
	if err != nil {
		return plan, err
	}
	if !e.caps.CanRewriteLosslessly {
		return plan, fmt.Errorf("%w: %q has no lossless metadata writer", ErrUnsupported, format)
	}
	for _, f := range opts.Fields {
		if !slices.Contains(sharedText, f) {
			return plan, fmt.Errorf("%w: %q is not a shared descriptive field", ErrUnsupported, f)
		}
	}
	fields := opts.Fields
	if fields == nil {
		fields = sharedText
	}
	if len(fields) == 0 {
		return plan, nil
	}
	return r.PlanConversion(&Metadata{Fields: src}, &Metadata{Format: format}, ConversionOptions{
		Policy: PolicyCustom, Fields: fields, Strict: opts.Strict,
	})
}
