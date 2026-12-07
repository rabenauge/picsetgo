package zxspectrum

import (
	"context"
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
	for y := 0; y < height; y++ {
		if e = ctx.Err(); e != nil {
			return nil, e
		}
		for xb := 0; xb < width/8; xb++ {
			bits := d.Bitmap[bitmapOffset(y, xb)]
			a := d.Attributes[attributeOffset(y, xb)]
			bright := (a >> 6) & 1
			ink, paper := (a&7)+bright*8, ((a>>3)&7)+bright*8
			for bit := 0; bit < 8; bit++ {
				code := paper
				if bits&(0x80>>bit) != 0 {
					code = ink
				}
				at := y*width + xb*8 + bit
				d.Indices[at] = code
				c := d.Palette[code]
				p := d.Pixels.Pix[at*4 : at*4+4]
				p[0], p[1], p[2], p[3] = c.R, c.G, c.B, 255
			}
		}
	}
	if e = ctx.Err(); e != nil {
		return nil, e
	}
	return d, nil
}
