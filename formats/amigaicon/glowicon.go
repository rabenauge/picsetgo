package amigaicon

import (
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

// decodeGlowIcon reads OS 3.5 IMAG and OS4 ARGB image states from a
// structurally located FORM ICON.
func decodeGlowIcon(data []byte) (*picsetgo.Image, error) {
	return decodeGlowIconLimited(data, picsetgo.DecodeLimits{})
}

func decodeGlowIconLimited(data []byte, limits picsetgo.DecodeLimits) (*picsetgo.Image, error) {
	if len(data) < 12 || string(data[:4]) != "FORM" || string(data[8:12]) != "ICON" {
		return nil, errors.New("invalid GlowIcon FORM ICON header")
	}
	size := uint64(binary.BigEndian.Uint32(data[4:8]))
	if size < 4 {
		return nil, errors.New("invalid GlowIcon FORM size")
	}
	if size > uint64(len(data)-8) {
		return nil, errors.New("truncated GlowIcon FORM")
	}
	end := 8 + int(size)
	w, h := 0, 0
	var palette []color.NRGBA
	var chosen *image.NRGBA
	var warnings []string
	imageCount, chosenDepth, chosenColors := 0, 0, 0
	argbCount := 0
	var argb [2]*image.NRGBA
	selected := false
	for off := 12; off < end; {
		if end-off < 8 {
			return nil, errors.New("truncated GlowIcon chunk header")
		}
		tag := string(data[off : off+4])
		n := uint64(binary.BigEndian.Uint32(data[off+4 : off+8]))
		off += 8
		if n > uint64(end-off) {
			return nil, fmt.Errorf("truncated GlowIcon %s chunk", tag)
		}
		payload := data[off : off+int(n)]
		off += int(n)
		if n&1 != 0 {
			if off == end {
				return nil, errors.New("truncated GlowIcon chunk padding")
			}
			off++
		}
		switch tag {
		case "FACE":
			if len(payload) < 6 || w != 0 || imageCount != 0 || argbCount != 0 {
				return nil, errors.New("invalid GlowIcon FACE chunk")
			}
			w, h = int(payload[0])+1, int(payload[1])+1
			if err := imagelimit.Dimensions(w, h); err != nil {
				return nil, err
			}
			if err := limits.CheckRaster(w, h, 4); err != nil {
				return nil, err
			}
		case "IMAG":
			if w == 0 {
				return nil, errors.New("GlowIcon IMAG precedes FACE")
			}
			imageCount++
			if imageCount > 2 {
				return nil, errors.New("unsupported GlowIcon with more than two image states")
			}
			img, nextPalette, depth, err := decodeGlowImage(payload, w, h, palette)
			palette = nextPalette
			if err != nil {
				warnings = append(warnings, fmt.Sprintf("GlowIcon image %d ignored: %v", imageCount, err))
				continue
			}
			if chosen == nil {
				chosen, chosenDepth, chosenColors = img, depth, len(palette)
				selected = imageCount == 2
			}
		case "ARGB":
			if w == 0 {
				return nil, errors.New("OS4 ARGB precedes FACE")
			}
			if argbCount == len(argb) {
				return nil, errors.New("unsupported OS4 icon with more than two ARGB image states")
			}
			if argb[0] != nil {
				if err := limits.CheckBytes(8 * int64(w) * int64(h)); err != nil {
					return nil, err
				}
			}
			img, err := decodeARGBImage(payload, w, h)
			if err != nil {
				warnings = append(warnings, fmt.Sprintf("OS4 ARGB image %d ignored: %v", argbCount+1, err))
			} else {
				argb[argbCount] = img
			}
			argbCount++
		}
	}
	if end < len(data) {
		warnings = append(warnings, "GlowIcon trailing data ignored")
	}
	if argb[0] != nil || argb[1] != nil {
		img := &picsetgo.Image{
			Image: argb[0], Format: "amigaicon", Warnings: warnings,
			Meta: map[string]any{"variant": "argb", "width": w, "height": h, "depth": 32, "imageCount": argbCount, "selectedImage": false},
		}
		if argb[0] == nil {
			img.Image = argb[1]
			img.Meta["selectedImage"] = true
			img.Warnings = append(img.Warnings, "OS4 ARGB normal image unavailable; using selected image")
		} else if argb[1] != nil {
			img.Hardware = IconMetadata{Selected: argb[1]}
		}
		return img, nil
	}
	if chosen == nil {
		return nil, fmt.Errorf("no supported GlowIcon image: %v", warnings)
	}
	return &picsetgo.Image{
		Image: chosen, Format: "amigaicon", Warnings: warnings,
		Meta: map[string]any{"variant": "glowicon", "width": w, "height": h, "depth": chosenDepth, "colors": chosenColors, "imageCount": imageCount, "selectedImage": selected},
	}, nil
}

func decodeGlowImage(data []byte, w, h int, previous []color.NRGBA) (*image.NRGBA, []color.NRGBA, int, error) {
	if len(data) < 10 {
		return nil, previous, 0, errors.New("truncated IMAG header")
	}
	transparent, colors, flags := int(data[0]), int(data[1])+1, data[2]
	compression, palCompression, depth := data[3], data[4], int(data[5])
	if flags&^byte(3) != 0 || depth < 1 || depth > 8 {
		return nil, previous, 0, errors.New("unsupported IMAG flags or depth")
	}
	if compression > 1 || (flags&2 != 0 && palCompression > 1) {
		return nil, previous, 0, errors.New("unsupported IMAG compression")
	}
	imageSize := int(binary.BigEndian.Uint16(data[6:8])) + 1
	paletteSize := int(binary.BigEndian.Uint16(data[8:10])) + 1
	if imageSize > len(data)-10 {
		return nil, previous, 0, errors.New("truncated IMAG raster")
	}
	palette := previous
	if flags&2 != 0 {
		if paletteSize > len(data)-10-imageSize {
			return nil, previous, 0, errors.New("truncated IMAG palette")
		}
		rgb, err := glowSamples(data[10+imageSize:10+imageSize+paletteSize], 8, colors*3, palCompression)
		if err != nil {
			return nil, previous, 0, fmt.Errorf("invalid IMAG palette: %w", err)
		}
		palette = make([]color.NRGBA, colors)
		for i := range palette {
			palette[i] = color.NRGBA{R: rgb[i*3], G: rgb[i*3+1], B: rgb[i*3+2], A: 255}
		}
		if len(data) != 10+imageSize+paletteSize {
			return nil, palette, 0, errors.New("unexpected data after IMAG palette")
		}
	} else {
		if len(data) != 10+imageSize {
			return nil, previous, 0, errors.New("unexpected data after IMAG raster")
		}
		// Without an attached palette, NumColors is not authoritative. Real
		// selected states can store zero here while inheriting many colors.
		colors = len(palette)
	}
	if colors == 0 || len(palette) < colors {
		return nil, palette, 0, errors.New("missing IMAG palette colors")
	}
	if flags&1 != 0 && transparent >= colors {
		return nil, palette, 0, errors.New("invalid transparent palette index")
	}
	pixels, err := imagelimit.PixelCount(w, h)
	if err != nil {
		return nil, palette, 0, err
	}
	indices, err := glowSamples(data[10:10+imageSize], depth, pixels, compression)
	if err != nil {
		return nil, palette, 0, fmt.Errorf("invalid IMAG raster: %w", err)
	}
	for _, index := range indices {
		if int(index) >= colors {
			return nil, palette, 0, errors.New("invalid IMAG palette index")
		}
	}
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i, index := range indices {
		pixel := palette[index]
		// Transparency belongs to each state; never mutate an inherited palette.
		if flags&1 != 0 && int(index) == transparent {
			pixel.A = 0
		}
		dst := img.Pix[i*4:][:4]
		dst[0], dst[1], dst[2], dst[3] = pixel.R, pixel.G, pixel.B, pixel.A
	}
	return img, palette, depth, nil
}

// glowSamples expands bit-oriented PackBits. Each control occupies eight bits
// but its literal/repeated samples can be 1..8 bits; packets are not aligned.
func glowSamples(data []byte, depth, count int, compression byte) ([]byte, error) {
	if compression == 0 {
		if len(data) != count {
			return nil, errors.New("incorrect uncompressed sample count")
		}
		return data, nil
	}
	out := make([]byte, 0, count)
	bitPos := 0
	read := func(n int) (byte, error) {
		if n > len(data)*8-bitPos {
			return 0, errors.New("truncated compressed samples")
		}
		offset, skip := bitPos/8, bitPos%8
		word := uint16(data[offset]) << 8
		if skip+n > 8 {
			word |= uint16(data[offset+1])
		}
		bitPos += n
		return byte(word>>uint(16-skip-n)) & byte(1<<n-1), nil
	}
	for len(out) < count {
		control, err := read(8)
		if err != nil {
			return nil, err
		}
		if control == 128 {
			continue
		}
		n := int(control) + 1
		if control > 128 {
			n = 257 - int(control)
		}
		if n > count-len(out) {
			return nil, errors.New("compressed run exceeds sample count")
		}
		if control > 128 {
			value, err := read(depth)
			if err != nil {
				return nil, err
			}
			for i := 0; i < n; i++ {
				out = append(out, value)
			}
		} else {
			for i := 0; i < n; i++ {
				value, err := read(depth)
				if err != nil {
					return nil, err
				}
				out = append(out, value)
			}
		}
	}
	// PackBits may end in no-op controls. Fewer than eight residual bits
	// cannot form a control and are unused padding, irrespective of value.
	for len(data)*8-bitPos >= 8 {
		control, _ := read(8)
		if control != 128 {
			return nil, errors.New("extra compressed samples")
		}
	}
	return out, nil
}
