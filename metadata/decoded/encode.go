package decoded

import (
	"bytes"
	"context"
	"errors"
	"fmt"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/metadata"
)

// EncodeOptions controls an opt-in conversion. Supply Source from the metadata
// reader for the original file. PolicyNone needs no source metadata.
type EncodeOptions struct {
	Source   *metadata.Metadata
	Transfer metadata.ConversionOptions
	Encode   *picsetgo.EncodeOptions
}

// EncodeBytes encodes the pixels once, then applies the selected normalized
// fields and ICC profile with the destination's metadata adapter. The plan
// records the changes and skipped fields. On failure the output bytes are nil.
func EncodeBytes(ctx context.Context, r *metadata.Registry, img *picsetgo.Image, format string, opts EncodeOptions) ([]byte, metadata.TransferPlan, error) {
	var plan metadata.TransferPlan
	if err := ctx.Err(); err != nil {
		return nil, plan, err
	}
	if err := opts.Transfer.Validate(); err != nil {
		return nil, plan, err
	}
	if img == nil || r == nil || opts.Source == nil && opts.Transfer.Policy != metadata.PolicyNone {
		return nil, plan, fmt.Errorf("%w: missing image, registry or source metadata", metadata.ErrInvalidPatch)
	}
	info, err := picsetgo.ExportFormat(format)
	if err != nil {
		return nil, plan, err
	}
	target := info.Format
	clean := *img
	// Only pass through the values used to interpret the pixels and their
	// playback. In particular, native IFF encoders otherwise emit source text.
	clean.Meta = make(map[string]any)
	keys := []string{"width", "height", "disposal", "loopCount", "globalPalette", "backgroundIndex", "linearBT709", "frameTiming", "plays", "ratesJiffies"}
	policy := opts.Transfer.Policy
	if policy == metadata.PolicyTechnical || policy == metadata.PolicyPreserve || policy == metadata.PolicyStrict && len(opts.Transfer.Fields) == 0 {
		// Retain encoder-specific geometry only on matching native targets.
		switch target {
		case "ilbm", "anim":
			switch img.Format {
			case "ilbm", "anim", "acbm", "pbm", "rgb8", "rgbn", "deep":
				keys = append(keys, "grabX", "grabY")
			}
		case "openexr":
			if img.Format == target {
				keys = append(keys, "dataWindow", "displayWindow")
			}
		case "xbm":
			if img.Format == target {
				keys = append(keys, "x_hot", "y_hot")
			}
		}
	}
	for _, key := range keys {
		if v, ok := img.Meta[key]; ok {
			clean.Meta[key] = v
		}
	}
	if target == "fits" && (policy == metadata.PolicyPreserve || policy == metadata.PolicyStrict && len(opts.Transfer.Fields) == 0) {
		clean.Meta["fitsObservation"] = observation(opts.Source)
	}
	if target == "anim" {
		// Retained HAM FORMs may include arbitrary original chunks. Use the
		// frame encoder so the policy controls which metadata is written.
		clean.Hardware = nil
	}
	if target == "openraster" && img.Format == "openraster" && opts.Transfer.Policy != metadata.PolicyPreserve {
		return nil, plan, fmt.Errorf("%w: cannot filter names in retained OpenRaster layers", metadata.ErrUnsupported)
	}
	data, err := picsetgo.EncodeBytes(&clean, target, opts.Encode)
	if err != nil {
		return nil, plan, err
	}
	if err := ctx.Err(); err != nil {
		return nil, plan, err
	}
	if opts.Transfer.Policy == metadata.PolicyNone {
		return data, plan, nil
	}
	dest := &metadata.Metadata{Format: target}
	switch target {
	case "ilbm", "anim":
		dest.Format = "iff"
	case "apng":
		dest.Format = "png"
	case "xyze":
		dest.Format = "radiance"
	}
	// Compare actual encoded playback, including quantized frame delays.
	// ANIM also needs the encoded frame scopes to plan frame-local edits.
	source := opts.Source
	var unverified bool
	if target == "anim" || info.SupportsAnimation && source.Animation != nil {
		readback, err := r.Read(ctx, dest.Format, bytes.NewReader(data))
		switch {
		case err == nil:
			dest = readback
		case target != "anim" && errors.Is(err, metadata.ErrUnsupported):
			// A custom registry may lack a playback reader. Do not mistake
			// unverified playback for a still image.
			partial := *source
			partial.Animation = nil
			source = &partial
			unverified = true
		default:
			return nil, plan, err
		}
	}
	plan, err = r.PlanConversion(source, dest, opts.Transfer)
	if unverified {
		plan.Warnings = append(plan.Warnings, "could not verify animation playback in "+target)
	}
	if err != nil {
		return nil, plan, err
	}
	if err := ctx.Err(); err != nil {
		return nil, plan, err
	}
	if len(plan.Patch) != 0 {
		var out bytes.Buffer
		if err := r.Update(ctx, dest.Format, bytes.NewReader(data), &out, plan.Patch); err != nil {
			return nil, plan, err
		}
		data = out.Bytes()
	}
	if plan.CopyICC {
		// The output can have a different color model (e.g. gray to WebP).
		// Keep the patched image intact if the writer rejects the profile.
		var out bytes.Buffer
		err := r.SetICCProfile(ctx, dest.Format, bytes.NewReader(data), &out, opts.Source.Color.ICCProfile)
		if err == nil {
			return out.Bytes(), plan, nil
		}
		plan.CopyICC = false
		if !errors.Is(err, metadata.ErrUnsupported) && !errors.Is(err, metadata.ErrInvalidPatch) {
			return nil, plan, err
		}
		plan.Skipped = append(plan.Skipped, metadata.SkippedField{Field: metadata.ICCProfile, Reason: err.Error()})
		if opts.Transfer.Strict || policy == metadata.PolicyStrict {
			plan.Patch = nil
			return nil, plan, fmt.Errorf("%s: %w", metadata.ICCProfile, err)
		}
	}
	return data, plan, nil
}

// Carry observation text only for full preservation. Structural cards,
// WCS and calibration parameters may no longer describe the chosen plane.
func observation(src *metadata.Metadata) map[string][]string {
	fields := map[string][]string{}
	var keys, primary map[string][]string
	switch {
	case src.FITS != nil:
		keys, primary = src.FITS.Keywords, src.FITS.PrimaryKeywords
	case src.XISF != nil:
		keys = src.XISF.Keywords
	case src.SER != nil:
		for key, v := range map[string]string{"TELESCOP": src.SER.Telescope, "OBSERVER": src.SER.Observer, "DATE-OBS": src.SER.TimestampUTC} {
			if v != "" {
				fields[key] = []string{v}
			}
		}
	}
	for _, k := range []string{"TELESCOP", "OBSERVER", "DATE-OBS", "FILTER", "ORIGIN", "HISTORY"} {
		if v := keys[k]; len(v) > 0 {
			fields[k] = v
		} else if v := primary[k]; len(v) > 0 {
			fields[k] = v
		}
	}
	return fields
}
