//go:build js && wasm

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"maps"
	"sync"
	"syscall/js"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/cmd/internal/retroinfo"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/all"
	"github.com/rabenauge/picsetgo/metadata/xmp"
)

var registry = sync.OnceValues(all.NewRegistry)

type source struct {
	img                *picsetgo.Image
	transferSource     *metadata.Metadata
	previewError       error
	info               sourceInfo
	key, variant, mime string
	original, profile  []byte
}

// Keep the decoder's existing JS fields. Binary profiles are transferred
// separately on demand, never as base64 in the summary.
type sourceInfo struct {
	Normalized     *normalizedMetadata     `json:"normalized,omitempty"`
	Format         string                  `json:"format"`
	Width          int                     `json:"width"`
	Height         int                     `json:"height"`
	Warnings       []string                `json:"warnings"`
	Meta           map[string]any          `json:"meta"`
	Color          *metadata.ColorMetadata `json:"color,omitempty"`
	HDR            *metadata.HDRMetadata   `json:"hdr,omitempty"`
	Retro          *retroinfo.Summary      `json:"retro,omitempty"`
	ICCProfileSize int                     `json:"iccProfileSize"`
	CanWriteICC    bool                    `json:"canWriteICC"`
}

func readSource(input, palette js.Value, autoOrient bool) (*source, error) {
	data, err := inputBytes(input, maxInputBytes)
	if err != nil {
		return nil, err
	}
	return sourceFromBytes(data, palette, autoOrient)
}

func sourceFromBytes(data []byte, palette js.Value, autoOrient bool) (*source, error) {
	img, decodeErr := decodeSource(data, palette)
	if decodeErr != nil && !palette.IsUndefined() {
		return nil, decodeErr
	}
	if autoOrient && decodeErr == nil {
		img = img.AutoOrient(data)
	}
	s := newSource(img, decodeErr)
	// Read the original container so that conversion and SDR previews cannot
	// change the reported transfer function, sample type or embedded profile.
	if err := s.inspect(data); err != nil {
		if decodeErr != nil {
			return nil, decodeErr
		}
		if !errors.Is(err, metadata.ErrUnsupported) {
			s.info.Warnings = append(s.info.Warnings, "Metadata: "+err.Error())
		}
	}
	return s, nil
}

func newSource(img *picsetgo.Image, decodeErr error) *source {
	s := &source{img: img, previewError: decodeErr}
	s.info.Meta = make(map[string]any)
	if decodeErr == nil {
		s.info.Format = img.Format
		s.info.Width, s.info.Height = img.Bounds().Dx(), img.Bounds().Dy()
		s.info.Warnings = append(s.info.Warnings, img.Warnings...)
		maps.Copy(s.info.Meta, img.Meta)
		if img.Hardware != nil {
			maps.Copy(s.info.Meta, img.Hardware.Fields())
		}
		delete(s.info.Meta, "iccProfile")
		if img.Format == "gif" {
			// The logical screen can extend beyond the first frame.
			if w, ok := img.Meta["width"].(int); ok {
				s.info.Width = w
			}
			if h, ok := img.Meta["height"].(int); ok {
				s.info.Height = h
			}
		}
	}
	return s
}

func (s *source) inspect(data []byte) error {
	r, err := registry()
	if err != nil {
		return err
	}
	ctx := context.Background()
	input := bytes.NewReader(data)
	key, err := all.Detect(ctx, input, int64(len(data)))
	if err != nil {
		return err
	}
	caps, err := r.Capabilities(key)
	if err != nil {
		return err
	}
	m, err := r.Read(ctx, key, input)
	if err != nil {
		return err
	}
	s.applyMetadata(m)
	s.info.CanWriteICC = caps.CanWriteICC && (m.HDR == nil || m.HDR.GainMap == nil)
	if s.info.CanWriteICC {
		s.key, s.variant, s.mime = key, m.Variant, m.Technical.MIMEType
		s.original = data
	}
	return nil
}

func (s *source) withMetadata(result map[string]any, c *picsetgo.Collection, entry *picsetgo.EntryInfo) map[string]any {
	if s.img != nil {
		r := picsetgo.AnalyzeImport(s.img, picsetgo.ImportSource{Metadata: s.transferSource, Collection: c, Entry: entry})
		result["importReport"] = jsJSON(struct {
			picsetgo.ImportReport
			Summary string `json:"summary"`
		}{r, r.String()})
	}
	data, err := json.Marshal(s.info)
	if err != nil {
		return failure(err.Error())
	}
	result["metadata"] = js.Global().Get("JSON").Call("parse", string(data))
	return result
}

func profileAction(_ js.Value, args []js.Value) any {
	if opened == nil {
		return failure("Open an image first.")
	}
	if len(args) < 1 || args[0].Type() != js.TypeString {
		return failure("Expected an ICC action.")
	}
	action := args[0].String()
	if (action == "set" && len(args) != 2) || (action != "set" && len(args) != 1) {
		return failure("Invalid ICC arguments.")
	}
	if (action == "extract" || action == "remove") && len(opened.profile) == 0 {
		return failure("No embedded ICC profile.")
	}
	if action == "extract" {
		return binaryOutput(opened.profile, "icc", ".icc", "application/vnd.iccprofile")
	}
	if !opened.info.CanWriteICC {
		return failure("ICC editing is unavailable for this format.")
	}
	r, err := registry()
	if err != nil {
		return failure(err.Error())
	}
	src := bytes.NewReader(opened.original)
	var dst bytes.Buffer
	switch action {
	case "set":
		profile, err := inputBytes(args[1], metadata.MaxICCSize)
		if err != nil {
			return failure(err.Error())
		}
		err = r.SetICCProfile(context.Background(), opened.key, src, &dst, profile)
		if err != nil {
			return failure(err.Error())
		}
	case "remove":
		if err := r.RemoveICCProfile(context.Background(), opened.key, src, &dst); err != nil {
			return failure(err.Error())
		}
	default:
		return failure("Unknown ICC action.")
	}
	ext := "." + opened.key
	switch opened.key {
	case "jpeg":
		ext = ".jpg"
	case "jpegxr":
		ext = ".jxr"
	case "psd":
		if opened.variant == "PSB" {
			ext = ".psb"
		}
	}
	return binaryOutput(dst.Bytes(), opened.key, ext, opened.mime)
}

func (s *source) applyMetadata(m *metadata.Metadata) {
	if s.previewError != nil {
		s.info.Format, s.info.Width, s.info.Height = m.Format, m.Width, m.Height
		if m.Variant != "" {
			s.info.Meta["variant"] = m.Variant
		}
	}
	s.info.Warnings = append(s.info.Warnings, m.Warnings...)
	// Retain the data needed by transfer and import reports, without keeping native
	// packets, field provenance or the container's other inspection data.
	s.transferSource = &metadata.Metadata{
		Format: m.Format, Width: m.Width, Height: m.Height, Fields: m.Fields, FrameFields: m.FrameFields,
		Technical: m.Technical, Color: m.Color, HDR: m.HDR,
		Animation: m.Animation, Previews: m.Previews,
	}
	if t := m.Texture; t != nil {
		s.transferSource.Texture = &metadata.TextureMetadata{
			TextureCount: t.TextureCount, FaceCount: t.FaceCount, Depth: t.Depth, ArraySize: t.ArraySize, MipmapCount: t.MipmapCount,
		}
	}
	s.info.Normalized = normalized(m)
	s.info.HDR = m.HDR
	s.info.Retro = retroinfo.ForBrowser(m)
	if m.Color != nil {
		color := *m.Color
		s.profile = color.ICCProfile
		s.info.ICCProfileSize = len(s.profile)
		color.ICCProfile = nil
		s.info.Color = &color
	}

}

// Compare two containers without decoding pixels or replacing the open image.
func metadataDiff(_ js.Value, args []js.Value) any {
	if len(args) != 2 {
		return failure("expected two encoded images")
	}
	r, err := registry()
	if err != nil {
		return failure(err.Error())
	}
	ctx := context.Background()
	var pair [2]*metadata.Metadata
	for i, arg := range args {
		data, err := inputBytes(arg, maxInputBytes)
		if err != nil {
			return failure(err.Error())
		}
		input := bytes.NewReader(data)
		key, err := all.Detect(ctx, input, int64(len(data)))
		if err != nil {
			return failure(err.Error())
		}
		pair[i], err = r.Read(ctx, key, input)
		if err != nil {
			return failure(err.Error())
		}
	}
	return jsJSON(metadata.Diff(pair[0], pair[1]))
}

// metadataSidecar works on independent containers without changing the open image.
func metadataSidecar(importing, useXMP bool) func(js.Value, []js.Value) any {
	return func(_ js.Value, args []js.Value) any {
		var mode metadata.MergeMode
		if useXMP && importing && len(args) == 3 && args[2].Type() == js.TypeString {
			mode = metadata.MergeMode(args[2].String())
			args = args[:2]
		}
		if importing && (len(args) != 2 || args[1].Type() != js.TypeString) || !importing && len(args) != 1 {
			return failure("expected encoded bytes and, for import, a sidecar string")
		}
		data, err := inputBytes(args[0], maxInputBytes)
		if err != nil {
			return failure(err.Error())
		}
		r, err := registry()
		if err != nil {
			return failure(err.Error())
		}
		ctx := context.Background()
		input := bytes.NewReader(data)
		key, err := all.Detect(ctx, input, int64(len(data)))
		if err != nil {
			return failure(err.Error())
		}
		if importing {
			var patch metadata.Patch
			raw := []byte(args[1].String())
			if useXMP {
				src, e := xmp.Parse(raw)
				if e != nil {
					return failure(e.Error())
				}
				target, e := r.Read(ctx, key, bytes.NewReader(data))
				if e != nil {
					return failure(e.Error())
				}
				plan, e := xmp.PlanImport(r, src, target, mode)
				if e != nil {
					return failure(e.Error())
				}
				if len(plan.Patch) == 0 {
					return metadataOutput(data, key)
				}
				patch = plan.Patch
			} else {
				patch, err = metadata.ImportJSON(raw)
			}
			if err != nil {
				return failure(err.Error())
			}
			var dst boundedOutput
			if err := r.Update(ctx, key, input, &dst, patch); err != nil {
				return failure(err.Error())
			}
			return metadataOutput(dst.Bytes(), key)
		}
		m, err := r.Read(ctx, key, input)
		if err != nil {
			return failure(err.Error())
		}
		if useXMP {
			raw, err := xmp.Export(m)
			if err != nil {
				return failure(err.Error())
			}
			return map[string]any{"xmp": string(raw), "format": key}
		}
		raw, err := metadata.ExportJSON(m)
		if err != nil {
			return failure(err.Error())
		}
		return map[string]any{"json": string(raw), "format": key}
	}
}
