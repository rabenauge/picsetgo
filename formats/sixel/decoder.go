// Package sixel reads and writes the DEC Sixel terminal image format.
package sixel

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"math/bits"
	"strconv"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

type Decoder struct{}

type pixelRun struct {
	// Column endpoints fit within MaxPixels, including on 32-bit targets.
	start, end int32
	row        int
	bits       byte
	col        color.NRGBA
}

func init() { picsetgo.Register(Decoder{}) }

func (Decoder) Format() string { return "sixel" }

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
		Format:      "sixel",
		Description: "DEC Sixel terminal image format",
		Extensions:  []string{".six", ".sixel"},
		MimeTypes:   []string{"image/x-sixel"},
	}
}

func (Decoder) Match(data []byte) bool {
	return sixelHeaderLength(data) != 0 || len(data) >= 3 && data[0] == '#'
}

func (Decoder) MatchSignature(data []byte) bool { return sixelHeaderLength(data) != 0 }

func sixelHeaderLength(data []byte) int {
	var pos int
	switch {
	case bytes.HasPrefix(data, []byte("\x1bP")):
		pos = 2
	case len(data) > 0 && data[0] == 0x90: // 8-bit DCS
		pos = 1
	default:
		return 0
	}
	for ; pos < len(data); pos++ {
		b := data[pos]
		if b == 'q' {
			return pos + 1
		}
		if b != ';' && (b < '0' || b > '9') {
			break
		}
	}
	return 0
}

func parseDecimal(data []byte, pos int) (int, int, error) {
	start := pos
	for pos < len(data) && data[pos] >= '0' && data[pos] <= '9' {
		pos++
	}
	if pos == start {
		return 0, pos, errors.New("expected decimal number")
	}
	n, err := strconv.Atoi(string(data[start:pos]))
	if err != nil {
		return 0, pos, err
	}
	return n, pos, nil
}

func parseColorSpec(data []byte, pos int) (color.NRGBA, int, error) {
	// support "#idx;2;r;g;b" and fallback to simple index lookup
	if pos >= len(data) || data[pos] != ';' {
		return color.NRGBA{}, pos, errors.New("missing color spec delimiter")
	}
	pos++
	typeID, pos2, err := parseDecimal(data, pos)
	if err != nil {
		return color.NRGBA{}, pos, err
	}
	pos = pos2
	if pos >= len(data) || data[pos] != ';' {
		return color.NRGBA{}, pos, errors.New("invalid color spec")
	}
	pos++
	if typeID != 2 {
		return color.NRGBA{}, pos, fmt.Errorf("unsupported color spec type %d", typeID)
	}

	components := make([]int, 0, 3)
	for len(components) < 3 {
		if pos >= len(data) {
			return color.NRGBA{}, pos, errors.New("truncated color spec")
		}
		v, np, err := parseDecimal(data, pos)
		if err != nil {
			return color.NRGBA{}, pos, err
		}
		if v > 100 {
			return color.NRGBA{}, pos, fmt.Errorf("invalid Sixel RGB percentage %d: expected 0..100", v)
		}
		components = append(components, v)
		pos = np
		if len(components) < 3 {
			if pos >= len(data) || data[pos] != ';' {
				return color.NRGBA{}, pos, errors.New("invalid color spec separator")
			}
			pos++
		}
	}
	return color.NRGBA{R: uint8((components[0]*255 + 50) / 100), G: uint8((components[1]*255 + 50) / 100), B: uint8((components[2]*255 + 50) / 100), A: 255}, pos, nil
}

func (Decoder) Decode(data []byte) (*picsetgo.Image, error) {
	return parsePicture(data, nil)
}

// ImageConfig counts the painted extent without retaining pixel runs.
func (Decoder) ImageConfig(data []byte) (image.Config, error) {
	var cfg image.Config
	_, err := parsePicture(data, &cfg)
	return cfg, err
}

func parsePicture(data []byte, cfg *image.Config) (*picsetgo.Image, error) {
	painted := 0
	header := sixelHeaderLength(data)
	if header == 0 && (len(data) < 3 || data[0] != '#') {
		return nil, errors.New("not a Sixel image")
	}
	data = bytes.TrimRight(data[header:], "\r\n")
	data = bytes.TrimSuffix(data, []byte("\x1b\\"))
	data = bytes.TrimSuffix(data, []byte{0x9c}) // 8-bit ST

	palette := map[int]color.NRGBA{0: {R: 0, G: 0, B: 0, A: 255}}
	currentColor := palette[0]
	var runs []pixelRun
	columns := 0 // Includes overdraw after a carriage return.
	row := 0
	x := 0
	maxX := 0
	var rasterWidth, rasterHeight int

	for pos := 0; pos < len(data); pos++ {
		b := data[pos]
		switch b {
		case '\n', '\r':
			continue
		case '$':
			x = 0
		case '-':
			x = 0
			row++
		case '!':
			count, np, err := parseDecimal(data, pos+1)
			if err != nil {
				return nil, fmt.Errorf("invalid Sixel repeat: %w", err)
			}
			pos = np
			if pos >= len(data) {
				return nil, errors.New("truncated Sixel repeat")
			}
			pixel := data[pos]
			if count > imagelimit.MaxPixels-columns {
				return nil, fmt.Errorf("Sixel repeat exceeds pixel limit %d", imagelimit.MaxPixels)
			}
			nextX, err := imagelimit.Add(x, count)
			if err != nil {
				return nil, fmt.Errorf("invalid Sixel repeat width: %w", err)
			}
			if nextX > imagelimit.MaxPixels {
				return nil, fmt.Errorf("Sixel width exceeds pixel limit %d", imagelimit.MaxPixels)
			}
			bandHeight, err := imagelimit.Bytes(row+1, 6)
			if err != nil {
				return nil, fmt.Errorf("invalid Sixel height: %w", err)
			}
			if _, err := imagelimit.PixelCount(nextX, bandHeight); err != nil {
				return nil, err
			}
			if count > 0 {
				if pixel < 63 || pixel > 126 {
					return nil, fmt.Errorf("invalid Sixel pixel code: %d", pixel)
				}
				if pixel != '?' {
					painted = max(painted, row*6+bits.Len8(pixel-63))
					if cfg == nil {
						runs = append(runs, pixelRun{start: int32(x), end: int32(nextX), row: row, bits: pixel - 63, col: currentColor})
					}
				}
				columns += count
				x = nextX
				maxX = max(maxX, x)
			}
		case '#':
			idx, np, err := parseDecimal(data, pos+1)
			if err != nil {
				return nil, fmt.Errorf("invalid Sixel color index: %w", err)
			}
			pos = np - 1
			if pos+1 < len(data) && data[pos+1] == ';' {
				pos++
				if pos+1 < len(data) {
					col, np2, err := parseColorSpec(data, pos)
					if err != nil {
						return nil, err
					}
					palette[idx] = col
					currentColor = col
					pos = np2 - 1
					continue
				}
			}
			if col, ok := palette[idx]; ok {
				currentColor = col
			} else {
				currentColor = color.NRGBA{R: 0, G: 0, B: 0, A: 255}
			}
		case '"':
			w, h, next, err := parseRasterSize(data, pos+1)
			if err != nil {
				return nil, err
			}
			rasterWidth, rasterHeight = max(rasterWidth, w), max(rasterHeight, h)
			pos = next - 1
		default:
			if b < 63 || b > 126 {
				continue
			}
			if columns >= imagelimit.MaxPixels {
				return nil, fmt.Errorf("Sixel data exceeds pixel limit %d", imagelimit.MaxPixels)
			}
			if b != '?' {
				painted = max(painted, row*6+bits.Len8(b-63))
				if cfg == nil {
					runs = append(runs, pixelRun{start: int32(x), end: int32(x + 1), row: row, bits: b - 63, col: currentColor})
				}
			}
			columns++
			x++
			if x > maxX {
				maxX = x
			}
		}
	}

	maxX = max(maxX, rasterWidth)
	if maxX == 0 {
		return nil, errors.New("empty Sixel image")
	}
	maxHeight, err := imagelimit.Bytes(row+1, 6)
	if err != nil {
		return nil, fmt.Errorf("invalid Sixel height: %w", err)
	}
	if rasterHeight > 0 {
		// Raster attributes give the logical dimensions. Actual painted
		// pixels may extend beyond them. Padding in the last band does not.
		maxHeight = max(rasterHeight, painted)
	}
	if err := imagelimit.Dimensions(maxX, maxHeight); err != nil {
		return nil, err
	}

	if cfg != nil {
		*cfg = image.Config{Width: maxX, Height: maxHeight, ColorModel: color.NRGBAModel}
		return nil, nil
	}
	img := image.NewNRGBA(image.Rect(0, 0, maxX, maxHeight))
	for _, run := range runs {
		for mask := run.bits; mask != 0; mask &= mask - 1 {
			y := run.row*6 + bits.TrailingZeros8(mask)
			row := img.Pix[y*img.Stride : (y+1)*img.Stride]
			span := row[int(run.start)*4 : int(run.end)*4]
			span[0], span[1], span[2], span[3] = run.col.R, run.col.G, run.col.B, run.col.A
			// A repeat paints one solid span. Double the painted prefix with each copy.
			for filled := 4; filled < len(span); {
				filled += copy(span[filled:], span[:filled])
			}
		}
	}

	return &picsetgo.Image{Image: img, Format: "sixel", Meta: map[string]any{"width": maxX, "height": maxHeight}}, nil
}

func parseRasterSize(data []byte, pos int) (width, height, next int, err error) {
	var values [4]int
	for field := 0; pos < len(data); {
		b := data[pos]
		if b == ';' {
			field++
			pos++
			continue
		}
		if b < '0' || b > '9' {
			break
		}
		v, end, err := parseDecimal(data, pos)
		if err != nil {
			return 0, 0, pos, fmt.Errorf("invalid Sixel raster attributes: %w", err)
		}
		if field < len(values) {
			values[field] = v
		}
		pos = end
	}
	return values[2], values[3], pos, nil
}
