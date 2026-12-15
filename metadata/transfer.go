package metadata

import (
	"errors"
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
	descriptive := []Field{Authors, Comments, Copyright, Description, Keywords, Software, Title}
	for _, f := range opts.Fields {
		if !slices.Contains(descriptive, f) {
			return plan, fmt.Errorf("%w: %q is not a shared descriptive field", ErrUnsupported, f)
		}
	}
	var failures []error
	for _, f := range descriptive {
		values, present := src[f]
		if !present || opts.Fields != nil && !slices.Contains(opts.Fields, f) {
			continue
		}
		change := Change{Op: Set, Field: f, Values: slices.Clone(values)}
		if err := e.validate(Patch{change}); err != nil {
			plan.Skipped = append(plan.Skipped, SkippedField{f, err.Error()})
			failures = append(failures, fmt.Errorf("%s: %w", f, err))
			continue
		}
		plan.Patch = append(plan.Patch, change)
	}
	if opts.Strict && len(failures) > 0 {
		plan.Patch = nil
		return plan, errors.Join(failures...)
	}
	// An aggregate size limit may still reject individually valid fields.
	if len(plan.Patch) > 0 {
		if err := e.validate(plan.Patch); err != nil {
			plan.Patch = nil
			return plan, err
		}
	}
	return plan, nil
}
