package metadata

import (
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/rabenauge/picsetgo/metadata/internal/dimensions"
)

// Policy selects source metadata for a newly encoded image.
type Policy string

const (
	// PolicyPreserve selects the ICC profile and all normalized fields, including personal data.
	PolicyPreserve Policy = "preserve"
	// PolicyNone omits source metadata and requires no source fields.
	PolicyNone Policy = "none"
	// PolicyDescriptive includes text, contact details, rights and the OpenEXR owner.
	PolicyDescriptive Policy = "descriptive"
	// PolicyTechnical selects the ICC profile, capture settings and image declarations.
	// The destination encoder controls gamma, orientation, color space and texture layout.
	PolicyTechnical Policy = "technical"
	// PolicyCopyrightOnly selects the copyright notice alone.
	PolicyCopyrightOnly Policy = "copyright-only"
	// PolicyPrivacy selects title, copyright, pixel aspect ratio and pixel density.
	PolicyPrivacy Policy = "privacy"
	// PolicyCustom requires a nonempty selection of fields.
	PolicyCustom Policy = "custom"
	// PolicyStrict selects all fields and the ICC profile or an explicit
	// subset of normalized fields alone. It rejects any selected loss.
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
		if d, ok := LookupField(f); !ok || d.Group == GroupAnimation {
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
		return f == ICCProfile || technical(f)
	case PolicyPrivacy:
		return f == Title || f == Copyright || f == PixelAspectRatio || f == PixelsPerMeter || f == DPI
	case PolicyCustom, PolicyStrict:
		return len(o.Fields) == 0 || slices.Contains(o.Fields, f)
	default:
		return true
	}
}

// PlanConversion maps normalized fields and the ICC profile to a freshly
// encoded target. Format is the registry key and FrameFields determine which source
// frames can be addressed. Supply destination playback and preview metadata
// for comparison. Missing playback describes a still. CopyICC requires validation by the
// destination ICC writer against the actual encoded samples.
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
	plan.Warnings = conversionWarnings(src, dst, o)
	var failures []error
	recordSkip := func(f Field, frame *int, err error) {
		s := SkippedField{Field: f, Frame: frame, Reason: err.Error()}
		plan.Skipped = append(plan.Skipped, s)
		failures = append(failures, fmt.Errorf("%s: %w", s.Path(), err))
	}
	dpi, conflict := o.transferDPI(src, e.caps)
	scope := func(fields Fields, frame *int) {
		skip := func(f Field, err error) { recordSkip(f, frame, err) }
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
			case DCFormat:
				if src.Format != dst.Format {
					skip(f, fmt.Errorf("%w: source media type belongs to %s", ErrUnsupported, src.Format))
					continue
				}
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
			recordSkip(XResolution, nil, fmt.Errorf("%w: conflicting resolution tags and pixelsPerMeter, using PNG density", ErrUnsupported))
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
	if src.Color != nil && len(src.Color.ICCProfile) > 0 && o.selects(ICCProfile) {
		if !e.caps.CanWriteICC {
			recordSkip(ICCProfile, nil, fmt.Errorf("%w: %s has no ICC writer", ErrUnsupported, dst.Format))
		} else if err := checkConversionICC(src, dst); err != nil {
			recordSkip(ICCProfile, nil, err)
		} else {
			plan.CopyICC = true
		}
	}
	if (o.Strict || o.Policy == PolicyStrict) && len(failures) > 0 {
		plan.Patch = nil
		plan.CopyICC = false
		return plan, errors.Join(failures...)
	}
	if len(plan.Patch) > 0 {
		if err := e.validate(plan.Patch); err != nil {
			plan.Patch = nil
			plan.CopyICC = false
			return plan, err
		}
	}
	return plan, nil
}

func checkConversionICC(src, dst *Metadata) error {
	// A rendered preview can have the same number of channels as the
	// original while using different primaries or a different transfer curve.
	if src.Format == "jpegxl" || src.Format == "cameraraw" ||
		src.HDR != nil && (src.HDR.ToneMapping != "" || src.HDR.SampleType == SampleFloat || src.HDR.SampleType == SampleHalfFloat) {
		return fmt.Errorf("%w: decoded %s pixels may use a different color space", ErrUnsupported, src.Format)
	}
	profile := src.Color.ICCProfile
	if err := ValidateICCProfile(profile, iccModel(src)); err != nil {
		return err
	}
	if model := iccModel(dst); model != "" {
		return ValidateICCProfile(profile, model)
	}
	return nil
}

func iccModel(m *Metadata) string {
	t := m.Technical
	if t == nil {
		return ""
	}
	// HEIF stores alpha in a separate item. The primary item's channel
	// count distinguishes grayscale from color when no model is named.
	if t.ColorModel == "" && (m.Format == "avif" || m.Format == "heic" || m.Format == "heif") {
		switch t.ChannelCount {
		case 1:
			return "Gray"
		case 3:
			return "RGB"
		}
	}
	return t.ColorModel
}

func reducedRatio(x, y uint32) string {
	a, b := x, y
	for b != 0 {
		a, b = b, a%b
	}
	return fmt.Sprintf("%d:%d", x/a, y/a)
}
