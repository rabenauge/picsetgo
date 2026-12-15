// Package jpegxl reads and edits JPEG XL metadata under the registry key
// "jpegxl". [Adapter] handles both bare codestreams and boxed files.
// Adding EXIF or XMP to a bare codestream wraps it in a JPEG XL container.
// The codestream bytes remain unchanged.
package jpegxl

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"

	"github.com/andybalholm/brotli"
	"github.com/rabenauge/picsetgo/internal/gojxl/jxl"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/internal/packet"
	"github.com/rabenauge/picsetgo/metadata/internal/streamio"
)

const (
	maxMetadata      = 16 << 20
	maxChanges       = 16 << 10
	maxMetadataBoxes = 1 << 10
	exifBox          = "Exif"
	xmlBox           = "xml "
	jumbfBox         = "jumb"
)

// Adapter updates EXIF and XMP fields. New fields use XMP by default.
// Set NewFieldStandard to "EXIF" to create supported new fields in EXIF.
type Adapter struct {
	NewFieldStandard string
}

func (Adapter) Capabilities() metadata.Capabilities {
	return metadata.Capabilities{Format: "jpegxl", SupportedStandards: []string{"EXIF", "XMP", "ICC", "JUMBF"}, SupportsRawMetadata: true, SupportsUnicode: true, CanRead: true, CanRewriteLosslessly: true, CanSanitize: true, Fields: packet.XMPFields()}.Describe()
}

func (a Adapter) ValidatePatch(p metadata.Patch) error {
	switch a.NewFieldStandard {
	case "", "XMP", "EXIF":
	default:
		return fmt.Errorf("%w: JPEG XL metadata standard %q", metadata.ErrUnsupported, a.NewFieldStandard)
	}
	return packet.ValidateTextPatch(a.Capabilities(), p, maxChanges, maxMetadata)
}

type textPacket struct {
	nativeIndex int
	index       int
	kind        string
	data        []byte
	fields      metadata.Fields
	tiffStart   int
	opaque      bool
}

type inspection struct {
	info    metadata.Metadata
	packets []textPacket
	size    int
}

func boxPayload(ctx context.Context, b box, remaining int) (string, []byte, error) {
	kind, data := b.kind, b.payload
	if kind == "brob" {
		if len(data) < 4 {
			return "", nil, fmt.Errorf("JPEG XL brob: %w", io.ErrUnexpectedEOF)
		}
		kind, data = string(data[:4]), data[4:]
		if kind == "brob" || kind == "jbrd" || kind[:3] == "jxl" {
			return "", nil, fmt.Errorf("JPEG XL: invalid brob payload type %q", kind)
		}
	}
	switch kind {
	case exifBox, xmlBox, jumbfBox:
	default:
		return "", nil, nil
	}
	if b.kind == "brob" {
		reader := brotli.NewReader(streamio.WithContext(ctx, bytes.NewReader(data)))
		var err error
		data, err = io.ReadAll(io.LimitReader(streamio.WithContext(ctx, reader), int64(remaining)+1))
		if err != nil {
			return "", nil, fmt.Errorf("JPEG XL brob %q: %w", kind, err)
		}
	}
	if len(data) > remaining {
		return "", nil, metadataLimit()
	}
	return kind, data, nil
}

func metadataLimit() error {
	return fmt.Errorf("%w: JPEG XL metadata exceeds 16 MiB", metadata.ErrUnsupported)
}

func (d *document) inspect(ctx context.Context) (*inspection, error) {
	h, profile, err := d.readHeader(ctx)
	if err != nil {
		return nil, fmt.Errorf("JPEG XL image header: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	info := headerMetadata(h)
	if d.boxes != nil {
		info.Variant = "container"
	}
	if len(profile) > 0 {
		info.Native = append(info.Native, metadata.NativeBlock{Standard: "ICC", Name: "ICC", Source: "codestream", Data: profile})
	}
	out := &inspection{info: info, size: len(profile)}
	for i, b := range d.boxes {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		kind, data, err := boxPayload(ctx, b, maxMetadata-out.size)
		if err != nil {
			return nil, err
		}
		if kind == "" {
			continue
		}
		if len(out.info.Native) == maxMetadataBoxes {
			return nil, fmt.Errorf("%w: too many JPEG XL metadata boxes", metadata.ErrUnsupported)
		}
		out.size += len(data)
		p := textPacket{nativeIndex: len(out.info.Native), kind: kind, index: i, data: data}
		standard := "JUMBF"
		switch kind {
		case exifBox:
			standard = "EXIF"
			if len(data) < 4 || uint64(binary.BigEndian.Uint32(data)) >= uint64(len(data)-4) {
				return nil, fmt.Errorf("JPEG XL: invalid EXIF TIFF header offset")
			}
			p.tiffStart = 4 + int(binary.BigEndian.Uint32(data))
			p.fields, err = packet.ParseEXIF(data[p.tiffStart:], len(data)-p.tiffStart)
		case xmlBox:
			standard = "XMP"
			if packet.WideXMP(data) {
				standard = "XML"
				err = fmt.Errorf("%w: JPEG XL UTF-16/32 XML is available as native data", metadata.ErrUnsupported)
			} else {
				p.fields, err = packet.ParseXMP(data, maxMetadata)
				if errors.Is(err, packet.ErrNotXMP) {
					standard, err = "XML", nil
				}
			}
		}
		if err != nil {
			if kind == exifBox && !errors.Is(err, metadata.ErrUnsupported) {
				return nil, fmt.Errorf("JPEG XL %s: %w", kind, err)
			}
			if kind == xmlBox {
				standard = "XML"
			}
			p.opaque = true
			out.info.Warnings = append(out.info.Warnings, err.Error())
		}
		out.info.Native = append(out.info.Native, metadata.NativeBlock{
			Standard: standard, Name: kind, Source: b.kind, Data: data,
		})
		if kind == exifBox || standard == "XMP" || p.opaque {
			out.packets = append(out.packets, p)
		}
	}
	return out, nil
}

func (a Adapter) Read(ctx context.Context, src io.Reader) (*metadata.Metadata, error) {
	data, err := streamio.ReadAll(ctx, src)
	if err != nil {
		return nil, err
	}
	d, err := parseDocument(ctx, data)
	if err != nil {
		return nil, err
	}
	out, err := d.inspect(ctx)
	if err != nil {
		return nil, err
	}
	for i := range out.info.Native {
		out.info.Native[i].Data = bytes.Clone(out.info.Native[i].Data)
	}
	for _, kind := range []string{xmlBox, exifBox} {
		for _, p := range out.packets {
			if p.kind != kind {
				continue
			}
			out.info.FieldSources.RecordBlock(p.nativeIndex, out.info.Native[p.nativeIndex], p.fields)
			for _, field := range packet.FillMissing(out.info.Fields, p.fields) {
				out.info.Warnings = append(out.info.Warnings, fmt.Sprintf("JPEG XL: conflicting %s metadata; using the first value in XMP, then EXIF order", field))
			}
		}
	}
	return out.info.WithDetails(), nil
}

func headerMetadata(h *jxl.ImageHeader) metadata.Metadata {
	w, hgt := h.OrientedSize()
	tech := &metadata.TechnicalMetadata{Compression: "JPEG XL", HasAlpha: new(h.AlphaChannel() >= 0), ColorModel: "RGB", Orientation: int(h.Orientation)}
	hdr := &metadata.HDRMetadata{SampleType: sampleType(h.BitDepth)}
	tm := h.ToneMapping
	if tm != (jxl.ToneMapping{IntensityTarget: 255}) {
		hdr.ToneMappingParameters = &metadata.ToneMappingParameters{IntensityTarget: float64(tm.IntensityTarget), MinNits: float64(tm.MinNits), RelativeToMaxDisplay: tm.RelativeToMaxDisplay, LinearBelow: float64(tm.LinearBelow)}
	}
	depths := []int{int(h.BitDepth.BitsPerSample)}
	if h.IsGrey() {
		tech.ColorModel = "Gray"
	} else {
		depths = append(depths, depths[0], depths[0])
	}
	for _, ch := range h.ExtraChannels {
		hdr.AddSample(sampleType(ch.BitDepth))
		depths = append(depths, int(ch.BitDepth.BitsPerSample))
	}
	tech.SetChannelDepths(depths...)
	info := metadata.Metadata{HDR: hdr, Technical: tech, Format: "jpegxl", Variant: "codestream", Width: w, Height: hgt, Fields: metadata.Fields{}}
	if !h.Colour.WantICC {
		info.Color = encoding(h.Colour)
	}
	return info
}

func encoding(v jxl.ColourEncoding) *metadata.ColorMetadata {
	c := &metadata.ColorMetadata{RenderingIntent: &v.RenderingIntent}
	prim := v.Primaries
	if v.ColourSpace == jxl.CSGrey {
		prim = 0
	}
	if prim == jxl.PrimP3 && v.WhitePoint == jxl.WPD65 {
		prim = 12
	}
	c.SetEncoding(uint16(prim), uint16(v.TransferFunction))
	if v.TransferFunction == jxl.TFGamma {
		c.Gamma = &v.Gamma
		c.TransferFunction = "Gamma"
	}
	point := func(v [2]float64) metadata.Chromaticity { return metadata.Chromaticity{X: v[0], Y: v[1]} }
	if prim == jxl.PrimCustom {
		c.Chromaticities = &metadata.Chromaticities{Red: point(v.Red), Green: point(v.Green), Blue: point(v.Blue)}
	}
	switch v.WhitePoint {
	case jxl.WPCustom:
		c.WhitePoint = new(point(v.White))
	case jxl.WPD65:
		c.WhitePoint = &metadata.Chromaticity{X: .3127, Y: .329}
	case jxl.WPE:
		c.WhitePoint = &metadata.Chromaticity{X: 1.0 / 3, Y: 1.0 / 3}
	case jxl.WPDCI:
		c.WhitePoint = &metadata.Chromaticity{X: .314, Y: .351}
	}
	return c
}

func sampleType(b jxl.BitDepth) metadata.SampleType {
	if !b.Float {
		return metadata.SampleInteger
	}
	if b.BitsPerSample == 16 && b.ExpBits == 5 {
		return metadata.SampleHalfFloat
	}
	return metadata.SampleFloat
}
