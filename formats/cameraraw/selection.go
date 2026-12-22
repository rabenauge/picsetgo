package cameraraw

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"io"
	"maps"
	"slices"
	"sort"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/previewcodec/jpegcodec"
	"github.com/rabenauge/picsetgo/internal/previewcodec/tiffcodec"
	"golang.org/x/image/tiff"
)

type request struct {
	limits picsetgo.DecodeLimits
	small  bool
	w, h   int
}
type choice struct {
	candidate
	config   image.Config
	data     *io.SectionReader
	metadata map[string]any
}

func inspect(s *source, d *document) ([]choice, error) {
	if d.meta == nil {
		d.meta = make(map[string]any)
	}
	d.meta["rawFormat"] = d.format
	d.meta["embeddedPreview"] = false
	if len(d.candidates) > 256 {
		return nil, ErrLimit
	}
	initial := len(d.candidates)
	seen := make(map[[2]int64]bool)
	var choices []choice
	firstErr := d.previewErr
	metadataLeft := int64(16 << 20)
	for i := 0; i < len(d.candidates); i++ {
		if err := s.ctx.Err(); err != nil {
			return nil, err
		}
		c := d.candidates[i]
		var data *io.SectionReader
		var err error
		if c.raster != nil {
			r, n, e := c.raster()
			if e == nil && (r == nil || n < 0 || n > imagelimit.MaxBytes) {
				e = ErrLimit
			}
			if e == nil {
				data = io.NewSectionReader(r, 0, n)
			}
			err = e
		} else {
			key := [2]int64{c.offset, c.length}
			if seen[key] {
				continue
			}
			seen[key] = true
			var sub *source
			sub, err = s.section(c.offset, c.length)
			if err == nil {
				data = io.NewSectionReader(sub.r, 0, sub.size)
			}
		}
		var cfg image.Config
		var metadata map[string]any
		if err == nil {
			switch c.kind {
			case "jpeg":
				cfg, err = jpegcodec.JPEGConfig(io.NewSectionReader(data, 0, min(data.Size(), 16<<20)))
			case "tiff":
				cfg, err = tiffcodec.Config(data)
			default:
				err = errors.New("unsupported preview encoding")
			}
			// A configuration is returned with an error only if the decoded
			// dimensions exceed the shared codec's allocation limit.
			if err != nil && cfg.Width > 0 && cfg.Height > 0 {
				return nil, errors.Join(ErrLimit, err)
			}
		}
		// Epson previews can need a repaired SOI byte. Their APP segments
		// still begin at the original file offset just after that marker.
		if err == nil && c.kind == "jpeg" && i < initial && c.length > 0 {
			metadata = make(map[string]any)
			err = jpegResources(s, c, d, metadata, &metadataLeft)
		}
		if err == nil && ((c.width > 0 && c.width != cfg.Width) || (c.height > 0 && c.height != cfg.Height)) {
			err = fmt.Errorf("stored dimensions %dx%d disagree with preview %dx%d", c.width, c.height, cfg.Width, cfg.Height)
		}
		if err != nil {
			if fatalError(err) {
				return nil, err
			}
			if firstErr == nil {
				firstErr = err
			}
			d.warnings = append(d.warnings, fmt.Sprintf("skipped %s preview: %v", c.origin, err))
			continue
		}
		choices = append(choices, choice{c, cfg, data, metadata})
	}
	d.meta["previewCount"] = len(choices)
	if len(choices) == 0 {
		return nil, errors.Join(ErrNoPreview, firstErr)
	}
	return choices, nil
}

func sortChoices(cs []choice, q request) {
	sort.SliceStable(cs, func(i, j int) bool {
		a, b := cs[i].config, cs[j].config
		small := q.small
		if small && q.w > 0 {
			fitsA, fitsB := a.Width >= q.w || a.Height >= q.h, b.Width >= q.w || b.Height >= q.h
			if fitsA != fitsB {
				return fitsA
			}
			small = fitsA
		}
		areaA, areaB := int64(a.Width)*int64(a.Height), int64(b.Width)*int64(b.Height)
		if small {
			return areaA < areaB
		}
		return areaA > areaB
	})
}

func recordPreview(d *document, c choice) {
	m := d.meta
	for k, v := range c.metadata {
		switch k {
		case "previewOrientation", "iccProfile", "iccProfileSize":
			m[k] = v
		default:
			if _, ok := m[k]; !ok {
				m[k] = v
			}
		}
	}
	if _, ok := m["orientation"]; !ok && m["previewOrientation"] != nil {
		m["orientation"] = m["previewOrientation"]
		m["orientationSource"] = "preview EXIF"
	}
	m["embeddedPreview"] = true
	m["previewSource"] = c.origin
	m["previewEncoding"] = c.kind
	m["previewWidth"], m["previewHeight"] = c.config.Width, c.config.Height
	if _, exists := m["previewOrientation"]; !exists && c.orientation > 0 {
		m["previewOrientation"] = c.orientation
	}
}

func loadPreview(s *source, d *document, q request) (*picsetgo.Image, error) {
	choices, err := inspect(s, d)
	if err != nil {
		return nil, err
	}
	sortChoices(choices, q)
	return decodeChoices(s, d, q, choices)
}

func (Decoder) CollectionEntries(data []byte) ([]picsetgo.CollectionEntry, error) {
	s, d, err := openDocument(context.Background(), bytes.NewReader(data), "")
	if err != nil {
		return nil, err
	}
	choices, err := inspect(s, d)
	if err != nil {
		return nil, err
	}
	sortChoices(choices, request{})
	entries := make([]picsetgo.CollectionEntry, len(choices))
	for i, c := range choices {
		entries[i] = picsetgo.CollectionEntry{Info: picsetgo.EntryInfo{Kind: picsetgo.EntryPreview, SourceIndex: i, Name: c.origin, Width: c.config.Width, Height: c.config.Height}, Decode: func(l picsetgo.DecodeLimits) (*picsetgo.Image, error) {
			doc := *d
			doc.meta = maps.Clone(d.meta)
			doc.warnings = slices.Clone(d.warnings)
			return decodeChoices(s, &doc, request{limits: l}, []choice{c})
		}}
	}
	return entries, nil
}

func decodeChoices(s *source, d *document, q request, choices []choice) (*picsetgo.Image, error) {
	var err error
	var lastErr error
	var attempted, pixelBytes int64
	for _, c := range choices {
		if err := s.ctx.Err(); err != nil {
			return nil, err
		}
		if err := q.limits.CheckRaster(c.config.Width, c.config.Height, 4); err != nil {
			if !q.small {
				return nil, err
			}
			lastErr = err
			continue
		}
		attempted += int64(c.config.Width) * int64(c.config.Height)
		if attempted > imagelimit.MaxPixels {
			return nil, ErrLimit
		}
		r := io.NewSectionReader(c.data, 0, c.data.Size())
		cost := int64(c.config.Width) * int64(c.config.Height) * 8
		if c.kind == "jpeg" {
			cost, err = jpegWorkBytes(&source{ctx: s.ctx, r: r, size: r.Size()})
			if err != nil {
				if fatalError(err) {
					return nil, err
				}
				lastErr = err
				d.warnings = append(d.warnings, fmt.Sprintf("skipped damaged %s JPEG frame: %v", c.origin, err))
				continue
			}
		}
		if q.limits.MaxDecodedBytes > 0 && cost > int64(q.limits.MaxDecodedBytes) {
			if !q.small {
				return nil, picsetgo.ErrDecodeLimit
			}
			lastErr = picsetgo.ErrDecodeLimit
			continue
		}
		pixelBytes += cost
		if pixelBytes > imagelimit.MaxBytes {
			return nil, ErrLimit
		}
		var pixels image.Image
		if c.kind == "jpeg" {
			pixels, err = jpeg.Decode(r)
		} else {
			pixels, err = tiff.Decode(r)
		}
		if err == nil {
			err = s.ctx.Err()
		}
		if err != nil {
			if fatalError(err) {
				return nil, err
			}
			lastErr = err
			d.warnings = append(d.warnings, fmt.Sprintf("skipped damaged %s preview: %v", c.origin, err))
			continue
		}
		recordPreview(d, c)
		b := pixels.Bounds()
		d.meta["width"], d.meta["height"] = b.Dx(), b.Dy()
		return &picsetgo.Image{Image: pixels, Format: "cameraraw", Meta: d.meta, Warnings: d.warnings}, nil
	}
	return nil, errors.Join(ErrNoPreview, lastErr)
}
