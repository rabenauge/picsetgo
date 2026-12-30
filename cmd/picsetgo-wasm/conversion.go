//go:build js && wasm

package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"syscall/js"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/capabilities"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/decoded"
)

// Use the same view for both sides of the comparison. Never serialize
// native packets, embedded profiles or per-frame pixel data.
type normalizedMetadata struct {
	PXR              *metadata.PXRMetadata      `json:"pxr,omitempty"`
	SER              *metadata.SERMetadata      `json:"ser,omitempty"`
	XISF             *metadata.XISFMetadata     `json:"xisf,omitempty"`
	FITS             *metadata.FITSMetadata     `json:"fits,omitempty"`
	Texture          *metadata.TextureMetadata  `json:"texture,omitempty"`
	MPF              *metadata.MPImage          `json:"mpf,omitempty"`
	PageIndex        *int                       `json:"pageIndex,omitempty"`
	PageCount        int                        `json:"pageCount,omitempty"`
	Fields           metadata.Fields            `json:"fields"`
	FrameFields      []metadata.Fields          `json:"frameFields,omitempty"`
	DPI              *metadata.Resolution       `json:"dpi,omitempty"`
	Document         *metadata.DocumentMetadata `json:"document,omitempty"`
	Previews         []metadata.PreviewInfo     `json:"previews,omitempty"`
	PreviewCount     int                        `json:"previewCount"`
	FrameCount       int                        `json:"frameCount,omitempty"`
	FrameDurations   []float64                  `json:"frameDurations,omitempty"`
	LoopCount        *uint32                    `json:"loopCount,omitempty"`
	LoopMode         string                     `json:"loopMode,omitempty"`
	ICCProfileSize   int                        `json:"iccProfileSize"`
	ICCProfileName   string                     `json:"iccProfileName,omitempty"`
	ICCColorSpace    string                     `json:"iccColorSpace,omitempty"`
	ColorPrimaries   string                     `json:"colorPrimaries,omitempty"`
	TransferFunction string                     `json:"transferFunction,omitempty"`
}

func normalized(m *metadata.Metadata) *normalizedMetadata {
	n := &normalizedMetadata{PXR: m.PXR, SER: m.SER, XISF: m.XISF, FITS: m.FITS, MPF: m.MPF, PageIndex: m.PageIndex, PageCount: m.PageCount, Fields: m.Fields, FrameFields: m.FrameFields, Document: m.Document, Previews: m.Previews, PreviewCount: len(m.Previews)}
	if m.Texture != nil {
		t := *m.Texture
		t.KeyValueMetadata = nil
		n.Texture = &t
	}
	if n.Fields == nil {
		n.Fields = metadata.Fields{}
	}
	if m.Technical != nil {
		n.DPI = m.Technical.DPI
	}
	if a := m.Animation; a != nil {
		n.FrameCount, n.FrameDurations = a.FrameCount, a.FrameDurations
		n.LoopCount, n.LoopMode = a.LoopCount, a.LoopMode
	}
	if c := m.Color; c != nil {
		n.ICCProfileSize, n.ICCProfileName, n.ICCColorSpace = len(c.ICCProfile), c.ICCProfileName, c.ICCColorSpace
		n.ColorPrimaries, n.TransferFunction = c.ColorPrimaries, c.TransferFunction
	}
	return n
}

func parseTransfer(v js.Value) (metadata.ConversionOptions, error) {
	var opt metadata.ConversionOptions
	if v.Type() != js.TypeObject || v.Get("policy").Type() != js.TypeString {
		return opt, errors.New("expected a transfer object with a metadata policy")
	}
	opt.Policy = metadata.Policy(v.Get("policy").String())
	if strict := v.Get("strict"); !strict.IsUndefined() {
		if strict.Type() != js.TypeBoolean {
			return opt, errors.New("strict must be a boolean")
		}
		opt.Strict = strict.Bool()
	}
	if fields := v.Get("fields"); !fields.IsUndefined() {
		if !js.Global().Get("Array").Call("isArray", fields).Bool() || fields.Get("length").Float() > float64(len(metadata.FieldDefinitions())) {
			return opt, errors.New("expected an array of metadata field names")
		}
		for i := range fields.Length() {
			field := fields.Index(i)
			if field.Type() != js.TypeString {
				return opt, errors.New("expected a metadata field name")
			}
			opt.Fields = append(opt.Fields, metadata.Field(strings.TrimSpace(field.String())))
		}
	}
	return opt, opt.Validate()
}

func (s *source) export(format string, options *picsetgo.EncodeOptions, transfer js.Value) map[string]any {
	// Unchanged binary API for callers that did not opt into metadata transfer.
	if transfer.IsUndefined() {
		result, err := encodeResult(s.img, format, options)
		if err != nil {
			return failure(err.Error())
		}
		return result
	}
	policy, err := parseTransfer(transfer)
	if err != nil {
		return failure(err.Error())
	}
	for _, key := range []string{"pixelReport", "strictPixels"} {
		if v := transfer.Get(key); !v.IsUndefined() && v.Type() != js.TypeBoolean {
			return failure(key + " must be a boolean")
		}
	}
	info, err := outputFormat(s.img, format)
	if err != nil {
		return failure(err.Error())
	}
	r, err := registry()
	if err != nil {
		return failure(err.Error())
	}
	src := s.transferSource
	var warning string
	if src == nil && policy.Policy != metadata.PolicyNone {
		warning = "Source metadata unavailable for " + s.info.Format
		if policy.Strict || policy.Policy == metadata.PolicyStrict {
			return failure(warning)
		}
		src = &metadata.Metadata{Format: s.info.Format}
	}
	ctx := context.Background()
	data, plan, err := decoded.EncodeBytes(ctx, r, s.img, info.Format, decoded.EncodeOptions{Source: src, Transfer: policy, Encode: options})
	// Do not send proposed field values back to the page as part of the plan.
	plan.Patch = nil
	if warning != "" {
		plan.Warnings = append(plan.Warnings, warning)
	}
	if err != nil {
		return map[string]any{"error": err.Error(), "transfer": jsJSON(plan)}
	}
	// Inspect the exact bytes offered for download without changing the open source.
	var pixels any
	strictPixels := transfer.Get("strictPixels").Truthy()
	if strictPixels || transfer.Get("pixelReport").Truthy() {
		report, err := picsetgo.CompareEncodedPixels(ctx, s.img, info.Format, data, picsetgo.DecodeLimits{MaxInputBytes: maxInputBytes, MaxDecodedBytes: 128 << 20})
		if err != nil {
			return failure(err.Error())
		}
		pixels = jsJSON(struct {
			picsetgo.PixelReport
			Summary string `json:"summary"`
		}{report, report.String()})
		if strictPixels && report.Status != picsetgo.PixelsIdentical {
			return map[string]any{"error": "Export requires a verified pixel match.", "pixelReport": pixels, "transfer": jsJSON(plan)}
		}
	}
	result := binaryOutput(data, info.Format, info.Extensions[0], info.MimeTypes[0])
	target, _ := capabilities.Lookup(info.Format, r)
	if target.Metadata == nil || !target.Metadata.CanRead {
		plan.Warnings = append(plan.Warnings, "Output metadata unavailable for "+info.Format)
	} else if out, err := r.Read(ctx, target.Metadata.Format, bytes.NewReader(data)); err != nil {
		plan.Warnings = append(plan.Warnings, fmt.Sprintf("Output metadata unavailable for %s: %v", info.Format, err))
	} else {
		result["outputMetadata"] = jsJSON(normalized(out))
		if s.transferSource != nil {
			result["metadataDiff"] = jsJSON(metadata.Diff(s.transferSource, out))
		}
		plan.Warnings = append(plan.Warnings, out.Warnings...)
		if plan.CopyICC && (out.Color == nil || !bytes.Equal(out.Color.ICCProfile, s.profile)) {
			plan.CopyICC = false
			const message = "The output ICC profile differs from the original."
			plan.Warnings = append(plan.Warnings, message)
			if policy.Strict || policy.Policy == metadata.PolicyStrict {
				result = failure(message)
			}
		}
	}
	if pixels != nil {
		result["pixelReport"] = pixels
	}
	result["transfer"] = jsJSON(plan)
	return result
}
