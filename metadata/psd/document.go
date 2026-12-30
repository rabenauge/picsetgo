package psd

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/rabenauge/picsetgo/metadata"
	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/encoding/unicode"
)

// Match the thumbnail envelope checks in formats/psd without decoding pixels.
// The preview range excludes both the resource header and the 28-byte descriptor.
func (r resource) thumbnail() (metadata.PreviewInfo, bool) {
	const header = 28
	b := r.data
	if len(b) <= header || len(b)-header > 8<<20 {
		return metadata.PreviewInfo{}, false
	}
	be := binary.BigEndian
	format, w, h := be.Uint32(b), be.Uint32(b[4:]), be.Uint32(b[8:])
	if format > 1 || w == 0 || h == 0 || w > 4096 || h > 4096 || w*h > 1<<20 {
		return metadata.PreviewInfo{}, false
	}
	stride, size := (3*w+3)&^3, uint32(len(b)-header)
	if be.Uint32(b[12:]) != stride || be.Uint32(b[16:]) != stride*h || be.Uint32(b[20:]) != size ||
		be.Uint16(b[24:]) != 24 || be.Uint16(b[26:]) != 1 || (format == 0 && size != stride*h) {
		return metadata.PreviewInfo{}, false
	}
	kind := "jpeg"
	if format == 0 {
		kind = "rgb"
		if r.id == 1033 {
			kind = "bgr"
		}
	}
	return metadata.PreviewInfo{
		Type: metadata.PreviewThumbnail, Format: kind, Source: fmt.Sprintf("Photoshop.%d", r.id),
		Width: int(w), Height: int(h), Offset: new(int64(r.offset + header)), Size: int64(size),
	}, true
}

func (d *document) inspectLayers(ctx context.Context, result *metadata.Metadata) error {
	doc := &metadata.DocumentMetadata{
		Width: d.width, Height: d.height, HasComposite: new(d.compression != ""), HasThumbnail: new(false),
	}
	if dpi := result.Fields.PrintResolution(); dpi != nil {
		doc.XResolution, doc.YResolution = dpi.X, dpi.Y
	}
	result.Document = doc
	p := layerParser{ctx: ctx, wide: d.variant == "PSB"}
	layers, count, err := p.layers(d.layerMask, binary.BigEndian.Uint16(d.before[22:]))
	if ctx.Err() != nil {
		return ctx.Err()
	}
	// The contents of the layer section are optional for resource editing.
	// Keep malformed records opaque and avoid reporting partial hierarchies.
	if err != nil {
		result.Warnings = append(result.Warnings, "PSD: layer metadata unavailable: "+err.Error())
	} else {
		doc.Layers, doc.LayerCount = layers, new(count)
	}
	return nil
}

type layerParser struct {
	ctx             context.Context
	wide            bool
	tags, nameBytes int
}

func (p *layerParser) layers(data []byte, depth uint16) ([]metadata.LayerInfo, int, error) {
	if len(data) == 0 {
		return nil, 0, nil
	}
	info, rest, err := section(data, p.wide)
	if err != nil {
		return nil, 0, err
	}
	if len(rest) >= 4 {
		_, rest, err = section(rest, false) // Global layer mask.
		if err != nil {
			return nil, 0, err
		}
	}
	// A depth-specific global block can replace the primary layer information.
	for len(rest) >= 4 {
		key, value, tail, err := p.tag(rest, 4)
		if err != nil {
			return nil, 0, err
		}
		if key == "Layr" && depth == 8 || key == "Lr16" && depth == 16 || key == "Lr32" && depth == 32 {
			info = value
		}
		rest = tail
	}
	if len(info) == 0 {
		return nil, 0, nil
	}
	if len(info) < 2 {
		return nil, 0, io.ErrUnexpectedEOF
	}
	n := int(int16(binary.BigEndian.Uint16(info)))
	if n < 0 {
		n = -n // Negative counts also signal merged transparency.
	}
	info = info[2:]
	if n > len(info)/34 {
		return nil, 0, errors.New("layer count exceeds section size")
	}
	layers := make([]metadata.LayerInfo, 0, n)
	level, count := 0, 0
	// Photoshop stores the bottom layer first. A bounding divider starts a
	// group in file order and the actual group record follows its children.
	for range n {
		if err := p.ctx.Err(); err != nil {
			return nil, 0, err
		}
		layer, divider, tail, err := p.record(info)
		if err != nil {
			return nil, 0, err
		}
		info = tail
		switch divider {
		case 3:
			level++
			continue
		case 1, 2:
			if level == 0 {
				return nil, 0, errors.New("unmatched layer group")
			}
			level--
			layer.Group = true
		default:
			count++
		}
		layer.Depth = level
		layers = append(layers, layer)
	}
	if level != 0 {
		return nil, 0, errors.New("unclosed layer group")
	}
	slices.Reverse(layers)
	return layers, count, nil
}

func (p *layerParser) record(b []byte) (layer metadata.LayerInfo, divider uint32, rest []byte, err error) {
	if len(b) < 18 { // Bounds and channel count.
		return layer, 0, nil, io.ErrUnexpectedEOF
	}
	be := binary.BigEndian
	channelSize := 6
	if p.wide {
		channelSize = 10
	}
	start := 18 + channelSize*int(be.Uint16(b[16:]))
	if len(b) < start+12 || string(b[start:start+4]) != "8BIM" {
		return layer, 0, nil, errors.New("invalid layer record")
	}
	b = b[start:]
	layer.BlendMode = string(b[4:8])
	layer.Opacity = new(float64(b[8]) / 255)
	layer.Visible = new(b[10]&2 == 0)
	extra, rest, err := section(b[12:], false)
	if err != nil {
		return layer, 0, nil, err
	}
	for range 2 { // Skip masks and blending ranges.
		_, extra, err = section(extra, false)
		if err != nil {
			return layer, 0, nil, err
		}
	}
	if len(extra) == 0 {
		return layer, 0, nil, io.ErrUnexpectedEOF
	}
	size := 1 + int(extra[0])
	padded := (size + 3) &^ 3
	if padded > len(extra) {
		return layer, 0, nil, io.ErrUnexpectedEOF
	}
	name := extra[1:size]
	decoder := charmap.Macintosh.NewDecoder()
	nested := false
	for extra = extra[padded:]; len(extra) >= 4; {
		key, value, tail, err := p.tag(extra, 2)
		if err != nil {
			return layer, 0, nil, err
		}
		extra = tail
		switch key {
		case "luni":
			if len(value) < 4 || uint64(be.Uint32(value))*2 > uint64(len(value)-4) {
				return layer, 0, nil, errors.New("invalid Unicode layer name")
			}
			name = value[4 : 4+2*be.Uint32(value)]
			decoder = unicode.UTF16(unicode.BigEndian, unicode.IgnoreBOM).NewDecoder()
		case "lsct", "lsdk":
			if nested {
				continue
			}
			nested = key == "lsdk"
			if len(value) < 4 || be.Uint32(value) > 3 {
				return layer, 0, nil, errors.New("invalid section divider")
			}
			divider = be.Uint32(value)
			if len(value) >= 12 && string(value[4:8]) == "8BIM" {
				layer.BlendMode = string(value[8:12])
			}
		}
	}
	if len(name) > 64<<10 || p.nameBytes+len(name) > maxMetadata {
		return layer, 0, nil, errors.New("layer name limit exceeded")
	}
	p.nameBytes += len(name)
	text, err := decoder.Bytes(name)
	if err != nil {
		return layer, 0, nil, err
	}
	layer.Name = strings.TrimRight(string(text), "\x00")
	return layer, divider, rest, nil
}

func (p *layerParser) tag(b []byte, alignment int) (key string, value, rest []byte, err error) {
	if err := p.ctx.Err(); err != nil {
		return "", nil, nil, err
	}
	p.tags++
	if p.tags > 65536 {
		return "", nil, nil, errors.New("too many layer tags")
	}
	if len(b) < 8 || string(b[:4]) != "8BIM" && string(b[:4]) != "8B64" {
		return "", nil, nil, errors.New("invalid layer tag")
	}
	key = string(b[4:8])
	wide := false
	if p.wide {
		// In PSB only specific keys use 64-bit lengths, regardless of signature.
		switch key {
		case "LMsk", "Lr16", "Lr32", "Layr", "Mt16", "Mt32", "Mtrn", "Alph", "FMsk", "lnk2", "FEid", "FXid", "FELS", "PxSD", "lnk3", "lnkE", "pths", "extd", "extn", "cinf", "artd":
			wide = true
		}
	}
	value, rest, err = section(b[8:], wide)
	if err != nil {
		return "", nil, nil, err
	}
	pad := -len(value) & (alignment - 1)
	if pad > len(rest) {
		return "", nil, nil, io.ErrUnexpectedEOF
	}
	return key, value, rest[pad:], nil
}
