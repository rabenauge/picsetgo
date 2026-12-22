package metadata

import (
	"errors"
	"fmt"
	"maps"
	"slices"
)

// MergeMode resolves different values for a field present on both sides.
type MergeMode string

const (
	MergeKeep    MergeMode = "keep"    // Only fill missing fields. An empty string is present.
	MergeReplace MergeMode = "replace" // Use the entire source list.
	MergeUnion   MergeMode = "union"   // Deduplicate multi-value fields, otherwise keep the target.
	MergeError   MergeMode = "error"   // Reject all changes on any conflict.
)

// ErrConflict identifies competing source and target values in MergeError mode.
var ErrConflict = errors.New("metadata: conflicting values")

// EditOptions selects the union of Fields and Groups or, exclusively, All.
// All includes sensitive fields. Protected declarations and unregistered
// vendor keys are never selected. Frame addresses one zero-based frame on
// both sides. A nil Frame selects global fields only.
type EditOptions struct {
	Fields []Field
	Groups []FieldGroup
	All    bool
	Strict bool
	Frame  *int
}

// EditPlan can be passed to Registry.Update or RewriteFile after a successful
// plan. Conflicts records different source and target values even if resolved.
// No input slices are shared, and a failed plan never contains a usable patch.
type EditPlan struct {
	Patch     Patch          `json:"patch,omitempty"`
	Conflicts []Field        `json:"conflicts,omitempty"`
	Unchanged []Field        `json:"unchanged,omitempty"`
	Skipped   []SkippedField `json:"skipped,omitempty"`
}

func (o EditOptions) selection(merge bool) ([]Field, error) {
	if len(o.Fields)+len(o.Groups) == 0 && !o.All {
		if merge && o.Fields == nil && o.Groups == nil {
			return sharedText, nil
		}
		return nil, fmt.Errorf("%w: select fields or groups to edit", ErrInvalidPatch)
	}
	if o.All && (o.Fields != nil || o.Groups != nil) {
		return nil, fmt.Errorf("%w: all cannot be combined with fields or groups", ErrInvalidPatch)
	}
	selected := make(map[Field]bool)
	for _, f := range o.Fields {
		if d, ok := LookupField(f); !ok || d.Protected {
			return nil, fmt.Errorf("%w: unknown or protected field %q", ErrInvalidPatch, f)
		}
		selected[f] = true
	}
	groups := make(map[FieldGroup]bool)
	for _, g := range o.Groups {
		groups[g] = false
	}
	for f, d := range catalog {
		if d.Protected {
			continue
		}
		if _, ok := groups[d.Group]; ok {
			groups[d.Group] = true
			selected[f] = true
		}
		if o.All {
			selected[f] = true
		}
	}
	for _, g := range o.Groups {
		if !groups[g] {
			return nil, fmt.Errorf("%w: unknown or protected group %q", ErrInvalidPatch, g)
		}
	}
	return slices.Sorted(maps.Keys(selected)), nil
}

func (o EditOptions) scope(m *Metadata) (Fields, error) {
	if o.Frame == nil {
		return m.Fields, nil
	}
	if *o.Frame < 0 || *o.Frame >= len(m.FrameFields) {
		return nil, fmt.Errorf("%w: missing metadata frame %d", ErrInvalidPatch, *o.Frame)
	}
	return m.FrameFields[*o.Frame], nil
}

// PlanMerge combines normalized metadata with an existing target. By default
// only the seven shared text fields are considered and destination values win.
func (r *Registry) PlanMerge(src, dst *Metadata, mode MergeMode, o EditOptions) (EditPlan, error) {
	if src == nil {
		return EditPlan{}, fmt.Errorf("%w: missing merge source", ErrInvalidPatch)
	}
	switch mode {
	case "":
		mode = MergeKeep
	case MergeKeep, MergeReplace, MergeUnion, MergeError:
	default:
		return EditPlan{}, fmt.Errorf("%w: unknown merge mode %q", ErrInvalidPatch, mode)
	}
	return r.planEdit(src, dst, mode, o)
}

// PlanClear removes selected normalized fields. Use Sanitize for privacy
// cleanup of native packets, thumbnails and redundant copies.
func (r *Registry) PlanClear(dst *Metadata, o EditOptions) (EditPlan, error) {
	return r.planEdit(nil, dst, "", o)
}

func (r *Registry) planEdit(src, dst *Metadata, mode MergeMode, o EditOptions) (EditPlan, error) {
	var plan EditPlan
	if dst == nil {
		return plan, fmt.Errorf("%w: missing edit target", ErrInvalidPatch)
	}
	fields, err := o.selection(src != nil)
	if err != nil {
		return plan, err
	}
	e, err := r.lookup(dst.Format)
	if err != nil {
		return plan, err
	}
	if !e.caps.CanRewriteLosslessly {
		return plan, fmt.Errorf("%w: %q is read-only", ErrUnsupported, dst.Format)
	}
	current, err := o.scope(dst)
	if err != nil {
		return plan, err
	}
	incoming := current
	if src != nil {
		incoming, err = o.scope(src)
		if err != nil {
			return plan, err
		}
	}
	var failures []error
	for _, f := range fields {
		values, ok := incoming[f]
		if !ok {
			continue
		}
		change := Change{Field: f, Op: Remove}
		if o.Frame != nil {
			change.Frame = new(*o.Frame)
		}
		if src != nil {
			existing, present := current[f]
			conflict := present && !slices.Equal(existing, values)
			if conflict {
				plan.Conflicts = append(plan.Conflicts, f)
				if mode == MergeError {
					failures = append(failures, fmt.Errorf("%s: %w", f, ErrConflict))
					continue
				}
			}
			switch {
			case mode == MergeUnion && e.caps.Fields[f].Multiple:
				values = unionValues(existing, values)
			case present && mode != MergeReplace:
				values = existing
			}
			if present && slices.Equal(values, existing) {
				plan.Unchanged = append(plan.Unchanged, f)
				continue
			}
			change.Op, change.Values = Set, slices.Clone(values)
		}
		if err := e.validate(Patch{change}); err != nil {
			s := SkippedField{Field: f, Frame: change.Frame, Reason: err.Error()}
			plan.Skipped = append(plan.Skipped, s)
			if o.Strict {
				failures = append(failures, fmt.Errorf("%s: %w", s.Path(), err))
			}
			continue
		}
		plan.Patch = append(plan.Patch, change)
	}
	if len(failures) > 0 {
		plan.Patch = nil
		return plan, errors.Join(failures...)
	}
	if len(plan.Patch) > 0 {
		if err := e.validate(plan.Patch); err != nil {
			plan.Patch = nil
			return plan, err
		}
	}
	return plan, nil
}

func unionValues(target, source []string) []string {
	seen := make(map[string]bool)
	var out []string
	for _, list := range [][]string{target, source} {
		for _, v := range list {
			if !seen[v] {
				out = append(out, v)
				seen[v] = true
			}
		}
	}
	return out
}
