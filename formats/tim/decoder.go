// Package tim reads and writes PlayStation TIM textures and screen images.
package tim

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

type Decoder struct{}

func init() { picsetgo.Register(Decoder{}) }

func (Decoder) Format() string { return "tim" }

func (Decoder) DecoderFeatures() picsetgo.DecoderFeatures {
	return picsetgo.DecoderFeatures{
		MaxBitDepth: 8, SupportsTransparency: new(true),
		SupportsAnimation: new(false), SupportsHDR: new(false),
		SupportsMipmaps: new(false), SupportsMultipleImages: new(false),
		SupportsEmbeddedPreview: new(false),
	}
}

func (Decoder) FormatInfo() picsetgo.FormatInfo {
	return picsetgo.FormatInfo{
		Format:      "tim",
		Description: "PlayStation TIM image (4/8-bit indexed, 16/24-bit direct color)",
		Extensions:  []string{".tim"},
		MimeTypes:   []string{"image/x-tim"},
	}
}

func (Decoder) Match(data []byte) bool {
	// Only the complete standard header is unambiguous. Compressed/versioned
	// prefixes overlap valid TGA headers with a 16-byte image ID.
	return len(data) >= 4 && binary.LittleEndian.Uint32(data[:4]) == 0x10
}

func (d Decoder) MatchSignature(data []byte) bool { return d.Match(data) }

type dataBlock struct {
	x, y, width, height int
	pixels              []byte
}

// readBlock returns a bounded VRAM rectangle and its total on-disk size.
func readBlock(data []byte) (dataBlock, int, error) {
	var b dataBlock
	if len(data) < 12 {
		return b, 0, errors.New("truncated block header")
	}
	size := binary.LittleEndian.Uint32(data[:4])
	if size < 12 {
		return b, 0, errors.New("invalid block size: smaller than header")
	}
	if uint64(size) > uint64(len(data)) {
		return b, 0, errors.New("truncated block data")
	}
	b.x = int(binary.LittleEndian.Uint16(data[4:6]))
	b.y = int(binary.LittleEndian.Uint16(data[6:8]))
	b.width = int(binary.LittleEndian.Uint16(data[8:10]))
	b.height = int(binary.LittleEndian.Uint16(data[10:12]))
	if err := imagelimit.Dimensions(b.width, b.height); err != nil {
		return b, 0, err
	}
	payloadSize, err := imagelimit.Bytes(b.width, b.height, 2)
	if err != nil {
		return b, 0, err
	}
	expected := payloadSize + 12
	// Some writers pad an odd number of 16-bit words to a 32-bit boundary.
	if int(size) != expected && !(expected%4 == 2 && int(size) == expected+2) {
		return b, 0, fmt.Errorf("invalid block size %d for %dx%d words (expected %d bytes)", size, b.width, b.height, expected)
	}
	b.pixels = data[12:expected]
	return b, int(size), nil
}

// timColor interprets RGB555 plus the PSX STP control bit. Without a GPU
// blending mode, STP colors remain opaque; only the all-zero word is invisible.
func timColor(v uint16) color.NRGBA {
	if v == 0 {
		return color.NRGBA{}
	}
	r, g, b := uint8(v&31), uint8((v>>5)&31), uint8((v>>10)&31)
	return color.NRGBA{R: r<<3 | r>>2, G: g<<3 | g>>2, B: b<<3 | b>>2, A: 255}
}

type paletteEntry struct {
	rgba uint32
	stp  int
}

func (d Decoder) Decode(data []byte) (*picsetgo.Image, error) {
	// Direct callers still receive diagnostics for unsupported TIM variants,
	// even though the registry cannot identify their ambiguous signatures.
	if len(data) < 4 || data[0] != 0x10 {
		return nil, errors.New("not a TIM image")
	}
	if data[1] != 0 {
		return nil, fmt.Errorf("unsupported TIM version %d", data[1])
	}
	if binary.LittleEndian.Uint16(data[2:4]) != 0 {
		return nil, errors.New("compressed TIM variants are not supported")
	}
	if len(data) < 8 {
		return nil, errors.New("truncated TIM header")
	}
	flags := binary.LittleEndian.Uint32(data[4:8])
	mode := flags & 7
	if mode > 3 {
		return nil, fmt.Errorf("unsupported TIM pixel mode %d (mixed textures are not supported)", mode)
	}
	hasCLUT := flags&8 != 0
	if mode < 2 && !hasCLUT {
		return nil, errors.New("indexed TIM image requires an embedded CLUT")
	}
	var warnings []string
	if flags&^uint32(15) != 0 {
		warnings = append(warnings, "TIM reserved flag bits are set; ignored")
	}
	meta := map[string]any{"flags": flags, "hasCLUT": hasCLUT}
	offset := 8
	var palette [256]paletteEntry
	if hasCLUT {
		clut, n, err := readBlock(data[offset:])
		if err != nil {
			return nil, fmt.Errorf("TIM CLUT: %w", err)
		}
		offset += n
		meta["clutX"], meta["clutY"] = clut.x, clut.y
		meta["clutWidth"], meta["clutHeight"] = clut.width, clut.height
		if mode < 2 {
			paletteSize := 16
			if mode == 1 {
				paletteSize = 256
			}
			if clut.width%paletteSize != 0 {
				return nil, fmt.Errorf("TIM CLUT width %d must contain complete %d-color palettes", clut.width, paletteSize)
			}
			for i := range paletteSize {
				word := binary.LittleEndian.Uint16(clut.pixels[2*i:])
				c := timColor(word)
				palette[i].rgba = uint32(c.R) | uint32(c.G)<<8 | uint32(c.B)<<16 | uint32(c.A)<<24
				if word > 0x8000 {
					palette[i].stp = 1
				}
			}
			paletteCount := clut.width / paletteSize * clut.height
			meta["paletteCount"], meta["selectedPalette"] = paletteCount, 0
			if paletteCount > 1 {
				warnings = append(warnings, fmt.Sprintf("TIM contains %d palettes; using the first palette", paletteCount))
			}
		}
	}
	pixels, n, err := readBlock(data[offset:])
	if err != nil {
		return nil, fmt.Errorf("TIM pixels: %w", err)
	}
	offset += n
	if offset < len(data) {
		warnings = append(warnings, fmt.Sprintf("TIM trailing data ignored (%d bytes)", len(data)-offset))
	}
	rowBytes := pixels.width * 2
	width, height := pixels.width, pixels.height
	bitDepth := 16
	switch mode {
	case 0:
		width, bitDepth = width*4, 4
	case 1:
		width, bitDepth = width*2, 8
	case 3:
		width, bitDepth = rowBytes/3, 24
	}
	if err := imagelimit.Dimensions(width, height); err != nil {
		return nil, err
	}
	if _, err := imagelimit.Bytes(width, height, 4); err != nil {
		return nil, err
	}
	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	semiTransparentPixels := 0
	dst := img.Pix
	switch mode {
	case 0:
		for _, packed := range pixels.pixels {
			low, high := palette[packed&15], palette[packed>>4]
			binary.LittleEndian.PutUint32(dst[:4], low.rgba)
			binary.LittleEndian.PutUint32(dst[4:8], high.rgba)
			dst = dst[8:]
			semiTransparentPixels += low.stp + high.stp
		}
	case 1:
		for _, index := range pixels.pixels {
			entry := palette[index]
			binary.LittleEndian.PutUint32(dst[:4], entry.rgba)
			dst = dst[4:]
			semiTransparentPixels += entry.stp
		}
	case 2:
		for src := pixels.pixels; len(src) > 0; src = src[2:] {
			word := binary.LittleEndian.Uint16(src)
			c := timColor(word)
			dst[0], dst[1], dst[2], dst[3] = c.R, c.G, c.B, c.A
			dst = dst[4:]
			if word > 0x8000 {
				semiTransparentPixels++
			}
		}
	case 3:
		for y := range height {
			row := pixels.pixels[y*rowBytes:][:width*3]
			for len(row) > 0 {
				dst[0], dst[1], dst[2], dst[3] = row[0], row[1], row[2], 255
				dst, row = dst[4:], row[3:]
			}
		}
	}
	meta["width"], meta["height"], meta["bitDepth"] = width, height, bitDepth
	meta["vramX"], meta["vramY"], meta["wordWidth"] = pixels.x, pixels.y, pixels.width
	meta["semiTransparentPixels"] = semiTransparentPixels
	if semiTransparentPixels > 0 {
		warnings = append(warnings, "TIM STP semi-transparent colors rendered opaque; blending depends on PSX GPU state")
	}

	// 1. The new metadata object is created here.
	hardwareMeta := TIMMetadata{
		VramX: uint16(pixels.x),
		VramY: uint16(pixels.y),
		Bpp:   bitDepth,
	}

	// 2. The object is passed here to the new "Hardware" field
	return &picsetgo.Image{
		Image:    img,
		Format:   d.Format(),
		Meta:     meta,
		Warnings: warnings,
		Hardware: hardwareMeta,
	}, nil
}

func (Decoder) ImageConfig(data []byte) (image.Config, error) {
	return DecodeConfig(bytes.NewReader(data))
}
