package picsetgo

import (
	"fmt"
	"image/color"
	"math/bits"
	"strings"

	"github.com/rabenauge/picsetgo/metadata"
)

// ImportStatus describes structural checks, never a proof of pixel equality.
type ImportStatus string

const (
	ImportLimited    ImportStatus = "limited"
	ImportNoIssue    ImportStatus = "no_issue_detected"
	ImportUnverified ImportStatus = "unverified"
)

// ImportSource supplies already inspected headers. Use native metadata from
// the original file, not metadata inferred from decoded pixels. For a selected
// entry use its own EntryMetadata and the collection it belongs to.
type ImportSource struct {
	Metadata   *metadata.Metadata
	Collection *Collection
	Entry      *EntryInfo
}

// ImportInfo contains the available source declarations. SampleBits is the
// largest declared channel depth. EntryIndex is zero-based. Other numeric
// fields use zero for unknown values.
type ImportInfo struct {
	Width      int                 `json:"width,omitempty"`
	Height     int                 `json:"height,omitempty"`
	Frames     int                 `json:"frames,omitempty"`
	SampleBits int                 `json:"sampleBits,omitempty"`
	SampleType metadata.SampleType `json:"sampleType,omitempty"`
	HasAlpha   *bool               `json:"hasAlpha,omitempty"`
	Entries    int                 `json:"entries,omitempty"`
	EntryIndex *int                `json:"entryIndex,omitempty"`
	EntryKind  EntryKind           `json:"entryKind,omitempty"`
}

// ImportFinding identifies one limitation of the returned raster. It does
// not imply that individual sample values changed or the file was modified.
type ImportFinding struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// ImportReport describes what the decoder exposed relative to source headers.
// Consult Image.Warnings separately for decoder diagnostics.
type ImportReport struct {
	Status   ImportStatus    `json:"status"`
	Source   ImportInfo      `json:"source"`
	Decoded  PixelInfo       `json:"decoded"`
	Findings []ImportFinding `json:"findings"`
	Reason   string          `json:"reason,omitempty"`
}

// ImportReport inspects the original bytes for an already decoded primary
// image. Import formats/all for the native metadata registry. Header failures
// leave the raster usable. For selected entries use AnalyzeImport.
func (img *Image) ImportReport(data []byte) ImportReport {
	var src ImportSource
	if c, err := OpenCollectionBytes(data); err == nil {
		defer c.Close()
		src.Collection = c
		src.Metadata, _ = c.GlobalMetadata()
	}
	return AnalyzeImport(img, src)
}

// AnalyzeImport reuses existing header and collection inspection results.
// It does not decode pixels or scan the raster.
func AnalyzeImport(img *Image, src ImportSource) ImportReport {
	r := ImportReport{Status: ImportUnverified, Findings: []ImportFinding{}}
	if img == nil || nilInterface(img.Image) || img.Bounds().Empty() {
		r.Reason = "No decoded raster is available."
		return r
	}
	r.Decoded = pixelInfo(img)
	m := src.Metadata
	if m != nil && !matchesImportFormat(img.Format, m.Format) {
		r.Reason = "Source metadata describes a different format."
		return r
	}
	s := &r.Source
	if m != nil {
		s.Width, s.Height = m.Width, m.Height
		if t := m.Technical; t != nil {
			s.SampleBits = t.BitDepth
			for _, b := range t.BitsPerChannel {
				s.SampleBits = max(s.SampleBits, b)
			}
			if t.HasAlpha != nil {
				s.HasAlpha = new(*t.HasAlpha)
			}
		}
		if m.HDR != nil {
			s.SampleType = m.HDR.SampleType
		}
		if m.Animation != nil {
			s.Frames = m.Animation.FrameCount
		}
	}
	if src.Collection != nil {
		s.Entries = src.Collection.Len()
	}
	if e := src.Entry; e != nil {
		s.EntryIndex, s.EntryKind = new(e.Index), e.Kind
		s.Width, s.Height, s.Frames = e.Width, e.Height, 1
		// Preview and layer storage can be unrelated to the primary image.
		switch e.Kind {
		case EntryPreview, EntryLayer, EntryIcon:
			s.SampleBits, s.SampleType, s.HasAlpha = 0, "", nil
		}
	}
	if img.Meta["embeddedPreview"] == true || s.EntryKind == EntryPreview {
		r.add("embedded_preview", "The raster is an embedded preview.")
		return r
	}
	if src.Entry == nil {
		r.checkEntries(src.Collection, img)
		if m != nil && m.Texture != nil && s.Entries <= 1 {
			t := m.Texture
			if t.TextureCount > 1 || t.FaceCount > 1 || t.Depth > 1 || t.ArraySize > 1 || t.MipmapCount > 1 {
				r.add("texture_subset", "The raster exposes one texture surface and resolution from a larger set.")
			}
		}
	}
	r.checkDecoder(img)
	r.checkRaster(img)
	if r.Status == ImportUnverified {
		if r.Decoded.SampleBits > 0 && (s.SampleBits > 0 || r.Decoded.Float && s.SampleType != "") {
			r.Status = ImportNoIssue
		} else {
			r.Reason = "Insufficient sample information to assess import precision."
		}
	}
	return r
}

func matchesImportFormat(format, native string) bool {
	switch native {
	case "netpbm":
		return format == "netpbm" || format == "pbm" || format == "pgm" || format == "ppm" || format == "pam" || format == "pfm" || format == "phm"
	case "iff":
		return format == "iff" || format == "ilbm" || format == "pbm" || format == "acbm" || format == "rgb8" || format == "rgbn" || format == "deep" || format == "anim"
	}
	return native == "" || format == native
}

func (r *ImportReport) add(code, message string, args ...any) {
	r.Status = ImportLimited
	r.Findings = append(r.Findings, ImportFinding{code, fmt.Sprintf(message, args...)})
}

func (r *ImportReport) checkEntries(c *Collection, img *Image) {
	var frames, alternatives int
	var hasImage bool
	if c != nil {
		c.mu.RLock()
		for _, e := range c.entries {
			switch e.Info.Kind {
			case EntryFrame:
				frames++
			case EntryImage:
				hasImage = true
			case EntryIcon:
				// The default decoder can select any rendition, including a
				// fallback when a larger one is damaged. Entry zero is unrelated.
				r.Source.Width, _ = img.Meta["width"].(int)
				r.Source.Height, _ = img.Meta["height"].(int)
				alternatives++
			case EntryPage, EntryPart, EntryTexture, EntryMipLevel:
				alternatives++
			case EntryLayer:
				if img.Hardware == nil {
					alternatives++
				}
			}
		}
		c.mu.RUnlock()
	}
	r.Source.Frames = max(r.Source.Frames, frames)
	if hasImage && frames > 0 && len(img.Frames) == 0 {
		r.add("frames", "The decoded raster is the poster. Open the collection to access the animation.")
	} else if r.Source.Frames > r.Decoded.Frames {
		r.add("frames", "The file declares %d frames. The decoded image exposes %d.", r.Source.Frames, r.Decoded.Frames)
	}
	if alternatives > 1 || hasImage && alternatives > 0 {
		r.add("collection_subset", "The raster represents only part of a collection with %d entries.", r.Source.Entries)
	}
}

func (r *ImportReport) checkDecoder(img *Image) {
	s := &r.Source
	if n, _ := img.Meta["omittedChannels"].(int); n == 1 {
		r.add("channels", "The raster omits one additional channel.")
	} else if n > 1 {
		r.add("channels", "The raster omits %d additional channels.", n)
	}
	switch img.Format {
	case "qoi":
		s.SampleBits, s.SampleType = 8, metadata.SampleInteger
	case "farbfeld":
		s.SampleBits, s.SampleType = 16, metadata.SampleInteger
	case "wbmp", "xbm":
		s.SampleBits, s.SampleType = 1, metadata.SampleInteger
	case "sgi":
		if b, ok := img.Meta["bitsPerChannel"].(int); ok {
			s.SampleBits = b
		}
	case "jpegxr":
		if b, ok := img.Meta["bit_depth"].(int); ok {
			s.SampleBits = b
		}
	case "tim":
		if n, _ := img.Meta["semiTransparentPixels"].(int); n > 0 {
			r.add("opaque_stp", "TIM pixels with the STP flag appear opaque. Blending depends on GPU state.")
		}
	case "phm":
		s.SampleType, s.SampleBits = metadata.SampleHalfFloat, 16
	case "pfm":
		s.SampleType, s.SampleBits = metadata.SampleFloat, 32
	case "pbm", "pgm", "ppm", "pam":
		if v, ok := img.Meta["maxval"].(int); ok && v > 0 {
			s.SampleBits = bits.Len(uint(v))
		} else if img.Format == "pbm" && img.Meta["type"] == "pbm" {
			s.SampleBits = 1
		}
	case "jpegxl":
		if img.Meta["float_samples"] == true && s.SampleType == "" {
			s.SampleType = metadata.SampleFloat
		}
		if b, ok := img.Meta["bit_depth"].(uint32); ok {
			s.SampleBits = max(s.SampleBits, int(b))
		}
		if img.Meta["animated"] == true && len(img.Frames) == 0 && s.Frames == 0 {
			r.add("frames", "The JPEG XL animation is exposed as its first displayed frame.")
		}
	case "openexr":
		if img.Meta["multipleTileLevels"] == true {
			r.add("tile_levels", "Only the highest-resolution OpenEXR tile level was loaded.")
		}
	case "psd":
		if b, ok := img.Meta["bitDepth"].(int); ok {
			s.SampleBits = b
		}
		if n, _ := img.Meta["layerCount"].(int); n > 0 {
			r.add("composite", "The raster is the saved Photoshop composite. Editable layers were omitted.")
		}
	case "krita":
		r.add("composite", "The raster is the saved Krita projection. No editable layers were loaded.")
	}
}

func (r *ImportReport) checkRaster(img *Image) {
	s, d := r.Source, r.Decoded
	// Axis swaps can come from display orientation. Only report an actual
	// reduction in the number of pixel positions.
	if s.Width > 0 && s.Height > 0 && int64(s.Width)*int64(s.Height) > int64(d.Width)*int64(d.Height) {
		r.add("dimensions", "The raster has fewer pixels than the declared %d x %d image (%d x %d decoded).", s.Width, s.Height, d.Width, d.Height)
	}
	if !d.Float && d.SampleBits > 0 {
		switch {
		case s.SampleType == metadata.SampleFloat || s.SampleType == metadata.SampleHalfFloat || s.SampleType == metadata.SampleSharedExponent || img.Meta["float_samples"] == true:
			if s.SampleBits > 0 && s.SampleType != metadata.SampleMixed {
				r.add("float_to_integer", "The decoder converted %d-bit floating-point samples to %d-bit integers.", s.SampleBits, d.SampleBits)
			} else {
				r.add("float_to_integer", "Floating-point samples are exposed as %d-bit integers.", d.SampleBits)
			}
		case s.SampleBits > d.SampleBits:
			r.add("bit_depth", "Source precision reaches %d bits per sample. The decoded raster uses %d bits.", s.SampleBits, d.SampleBits)
		}
	}
	if s.HasAlpha != nil && *s.HasAlpha && !d.Float && !d.Indexed {
		switch img.ColorModel() {
		case color.GrayModel, color.Gray16Model, color.YCbCrModel, color.CMYKModel:
			r.add("alpha_channel", "The source declares transparency. The decoded color model has no alpha channel.")
		}
	}
}

func (r ImportReport) String() string {
	if r.Status == ImportUnverified {
		return "Import unverified. " + r.Reason
	}
	parts := []string{"Limited import."}
	if r.Status == ImportNoIssue {
		parts[0] = "No import limitations detected in the checked properties."
	}
	for _, f := range r.Findings {
		parts = append(parts, f.Message)
	}
	if r.Decoded.Float {
		parts = append(parts, "Linear floating-point samples are available.")
	}
	return strings.Join(parts, " ")
}
