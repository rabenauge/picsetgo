package zxspectrum

import (
	"context"
	"encoding/binary"
	"errors"
	"image"
)

// InspectContext validates a canonical SCR source before owned payload is
// allocated. PayloadBytes includes the five bytes/pixel buffers, native source
// components, palette and a conservative fixed metadata/profile allowance.
func InspectContext(ctx context.Context, data []byte, o Options) (Header, error) {
	if e := validateContext(ctx); e != nil {
		return Header{}, e
	}
	if len(data) != screenSize {
		return Header{}, errors.New("A Spectrum SCR file must be exactly 6912 bytes")
	}
	if e := validateProfile(o.Profile); e != nil {
		return Header{}, e
	}
	return Header{FormatID: FormatID, ModeID: ModeID, Width: width, Height: height, PayloadBytes: 5*width*height + screenSize + 16*4 + 4096}, nil
}

// DecodeContext decodes the Original editor's static Spectrum SCR representation.
// All input/options are borrowed only for this call; no animation is synthesized.
func DecodeContext(ctx context.Context, data []byte, o Options) (*Decoded, error) {
	h, e := InspectContext(ctx, data, o)
	if e != nil {
		return nil, e
	}
	d := &Decoded{Header: h, Palette: CanonicalPalette(), Indices: make([]byte, width*height), Pixels: image.NewNRGBA(image.Rect(0, 0, width, height)), Bitmap: append([]byte(nil), data[:bitmapSize]...), Attributes: append([]byte(nil), data[bitmapSize:]...), Profile: ownedProfile(o.Profile), Warnings: make([]Warning, 0, 1)}
	if o.Profile == nil {
		d.Warnings = append(d.Warnings, Warning{"ASSUMED_DISPLAY_PROFILE", "Used the canonical ZX Spectrum 48 PAL profile"})
	}
	for _, a := range d.Attributes {
		if a&0x80 != 0 {
			d.FlashCells++
		}
	}
	var rgba [16]uint32
	for i, c := range d.Palette {
		rgba[i] = uint32(c.R) | uint32(c.G)<<8 | uint32(c.B)<<16 | uint32(c.A)<<24
	}
	for y := range height {
		if e = ctx.Err(); e != nil {
			return nil, e
		}
		indices := d.Indices[y*width:][:width]
		renderIndexRow(indices, d.Bitmap, d.Attributes, y, false)
		pixels := d.Pixels.Pix[y*d.Pixels.Stride:][:width*4]
		for _, code := range indices {
			binary.LittleEndian.PutUint32(pixels, rgba[code])
			pixels = pixels[4:]
		}
	}
	if e = ctx.Err(); e != nil {
		return nil, e
	}
	return d, nil
}
