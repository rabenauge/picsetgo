package metadata

import (
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/rabenauge/picsetgo/metadata/internal/dimensions"
)

// Policy selects normalized source fields for a newly encoded image.
type Policy string

const (
	// PolicyPreserve attempts to transfer all normalized fields, including personal data.
	PolicyPreserve Policy = "preserve"
	// PolicyNone omits source metadata and requires no source fields.
	PolicyNone Policy = "none"
	// PolicyDescriptive includes text, contact details, rights and the OpenEXR owner.
	PolicyDescriptive Policy = "descriptive"
	// PolicyTechnical selects capture settings and image declarations.
	// The destination encoder controls gamma, orientation, color space and texture layout.
	PolicyTechnical Policy = "technical"
	// PolicyCopyrightOnly selects the copyright notice alone.
	PolicyCopyrightOnly Policy = "copyright-only"
	// PolicyPrivacy selects title, copyright, pixel aspect ratio and pixel density.
	PolicyPrivacy Policy = "privacy"
	// PolicyCustom requires a nonempty selection of fields.
	PolicyCustom Policy = "custom"
	// PolicyStrict selects all fields or an explicit subset and rejects any loss.
	PolicyStrict Policy = "strict"
)

// ConversionOptions requires an explicit policy. Only [PolicyCustom] and
// [PolicyStrict] accept Fields. Strict makes any policy fail on a skipped
// selected field. A strict failure retains the reasons and clears the patch.
type ConversionOptions struct {
	Policy Policy
	Fields []Field
	Strict bool
}

var sharedText = []Field{Authors, Comments, Copyright, Description, Keywords, Software, Title}

func technical(f Field) bool {
	switch f {
	case WhiteBalance, ExposureProgram, MeteringMode, FocalLength35mm, ExposureCompensation, FocusDistance, FocalPlaneXResolution, FocalPlaneYResolution, FocalPlaneResolutionUnit:
		return true
	case DPI, Gamma, XResolution, YResolution, ResolutionUnit, ColorSpace, FocalLength, ISO, FNumber, ExposureTime, Flash, PixelAspectRatio, PixelsPerMeter, "orientation", "swizzle", "alphaMode", "sRGB":
		return true
	}
	return false
}

// Validate checks the policy before reading or encoding an image.
func (o ConversionOptions) Validate() error {
	switch o.Policy {
	case PolicyCustom:
		if len(o.Fields) == 0 {
			return fmt.Errorf("%w: custom requires a field selection", ErrInvalidPatch)
		}
	case PolicyStrict:
	case PolicyNone, PolicyPreserve, PolicyDescriptive, PolicyTechnical, PolicyCopyrightOnly, PolicyPrivacy:
		if len(o.Fields) != 0 {
			return fmt.Errorf("%w: field selection requires custom or strict", ErrInvalidPatch)
		}
	default:
		return fmt.Errorf("%w: unknown metadata policy %q", ErrInvalidPatch, o.Policy)
	}
	for _, f := range o.Fields {
		if !slices.Contains(sharedText, f) && !technical(f) && !ExtendedField(f) && f != "owner" {
			return fmt.Errorf("%w: unknown conversion field %q", ErrInvalidPatch, f)
		}
	}
	return nil
}

func (o ConversionOptions) selects(f Field) bool {
	switch o.Policy {
	case PolicyNone:
		return false
	case PolicyCopyrightOnly:
		return f == Copyright
	case PolicyDescriptive:
		return descriptive(f) || f == "owner"
	case PolicyTechnical:
		return technical(f)
	case PolicyPrivacy:
		return f == Title || f == Copyright || f == PixelAspectRatio || f == PixelsPerMeter || f == DPI
	case PolicyCustom, PolicyStrict:
		return len(o.Fields) == 0 || slices.Contains(o.Fields, f)
	default:
		return true
	}
}

// PlanConversion maps normalized fields to a freshly encoded target. Its
// Format is the registry key and its FrameFields determine which source
// frames can be addressed. Native packets are never injected into the target.
// Skipped records selected fields that could not be represented. Deliberate
// exclusions by policy are not losses for strict validation.
func (r *Registry) PlanConversion(src, dst *Metadata, o ConversionOptions) (TransferPlan, error) {
	var plan TransferPlan
	if err := o.Validate(); err != nil {
		return plan, err
	}
	if o.Policy == PolicyNone {
		return plan, nil
	}
	if src == nil || dst == nil || dst.Format == "" {
		return plan, fmt.Errorf("%w: missing conversion source or target", ErrInvalidPatch)
	}
	e, lookupErr := r.lookup(dst.Format)
	var failures []error
	skip := func(f Field, err error) {
		plan.Skipped = append(plan.Skipped, SkippedField{f, err.Error()})
		failures = append(failures, fmt.Errorf("%s: %w", f, err))
	}
	dpi, conflict := o.transferDPI(src, e.caps)
	scope := func(fields Fields, frame *int) {
		var aspectPlanned bool
		for _, f := range slices.Sorted(maps.Keys(fields)) {
			if !o.selects(f) && !(frame == nil && f == DPI && dpi != nil) {
				continue
			}
			if frame != nil && *frame >= len(dst.FrameFields) {
				skip(f, fmt.Errorf("%w: destination has no frame %d", ErrUnsupported, *frame))
				continue
			}
			if lookupErr != nil {
				skip(f, lookupErr)
				continue
			}
			c := Change{Op: Set, Field: f, Values: slices.Clone(fields[f]), Frame: frame}
			// Pixel encoders produce their own storage layout. Applying a source
			// swizzle, orientation or alpha declaration could transform pixels twice.
			switch f {
			case Gamma, ColorSpace, "orientation", "swizzle", "alphaMode", "sRGB":
				skip(f, fmt.Errorf("%w: determined by the destination pixel encoder", ErrUnsupported))
				continue
			case PixelsPerMeter:
				// A caller can supply both fields even though PNG and IFF
				// each have a single place for the physical dimensions.
				if aspectPlanned && (dst.Format == "png" || dst.Format == "iff") {
					skip(f, fmt.Errorf("%w: destination already uses pixelAspectRatio", ErrUnsupported))
					continue
				}
				if dst.Format == "iff" && len(c.Values) == 1 {
					// BMHD stores an aspect ratio without an absolute scale.
					x, y, ok := dimensions.Parse(c.Values[0], 32)
					if ok {
						skip(f, fmt.Errorf("%w: IFF cannot store absolute density", ErrUnsupported))
						c.Field, c.Values = PixelAspectRatio, []string{reducedRatio(y, x)}
					}
				}
			case PixelAspectRatio:
				if dst.Format == "iff" && len(c.Values) == 1 {
					if x, y, ok := dimensions.Parse(c.Values[0], 32); ok && (x > 255 || y > 255) {
						c.Values[0] = reducedRatio(x, y)
					}
				}
			}
			if err := e.validate(Patch{c}); err != nil {
				skip(c.Field, err)
				continue
			}
			plan.Patch = append(plan.Patch, c)
			if c.Field == PixelAspectRatio {
				aspectPlanned = true
			}
		}
	}
	fields := src.Fields
	if dpi != nil {
		if conflict {
			skip(XResolution, fmt.Errorf("%w: conflicting resolution tags and pixelsPerMeter, using PNG density", ErrUnsupported))
		}
		fields = maps.Clone(fields)
		if fields == nil {
			fields = Fields{}
		}
		fields[DPI] = []string{fmt.Sprintf("%g:%g", dpi.X, dpi.Y)}
		for _, key := range []Field{XResolution, YResolution, ResolutionUnit, PixelsPerMeter} {
			delete(fields, key)
		}
	}
	scope(fields, nil)
	for i, fields := range src.FrameFields {
		scope(fields, &i)
	}
	if (o.Strict || o.Policy == PolicyStrict) && len(failures) > 0 {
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

func reducedRatio(x, y uint32) string {
	a, b := x, y
	for b != 0 {
		a, b = b, a%b
	}
	return fmt.Sprintf("%d:%d", x/a, y/a)
}
