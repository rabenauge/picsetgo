package amigaicon

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"math/bits"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

// decodeNewIcon decodes the ToolTypes payloads of one IM1= or IM2= image.
// Prefixes and terminating NULs must have been removed by the DiskObject reader.
// See AROS workbench/libs/icon/diskobjNIio.c and Dirk Stoecker's icon format
// description: palette components are eight bits, raster samples use the
// minimum positive depth, and each ToolTypes string starts a new bitstream.
func decodeNewIcon(lines [][]byte) (*image.NRGBA, error) {
	return decodeNewIconLimited(lines, picsetgo.DecodeLimits{})
}

func decodeNewIconLimited(lines [][]byte, limits picsetgo.DecodeLimits) (*image.NRGBA, error) {
	if len(lines) == 0 || len(lines[0]) < 5 {
		return nil, errors.New("truncated NewIcon header")
	}
	for _, line := range lines {
		// The complete ToolTypes string is at most 127 bytes before its NUL,
		// including the four-byte IM1=/IM2= prefix.
		if len(line) > 123 {
			return nil, errors.New("NewIcon ToolTypes line too long")
		}
	}
	header := lines[0][:5]
	if header[0] != 'B' && header[0] != 'C' {
		return nil, errors.New("invalid NewIcon transparency flag")
	}
	w, h := int(header[1])-0x21, int(header[2])-0x21
	if w < 1 || w > 93 || h < 1 || h > 93 {
		return nil, fmt.Errorf("invalid NewIcon dimensions %dx%d", w, h)
	}
	if err := limits.CheckRaster(w, h, 4); err != nil {
		return nil, err
	}
	count, err := imagelimit.PixelCount(w, h)
	if err != nil {
		return nil, err
	}
	if header[3] < 0x21 || header[3] > 0x60 || header[4] < 0x21 || header[4] > 0x60 {
		return nil, errors.New("invalid NewIcon palette count")
	}
	colors := (int(header[3])-0x21)<<6 | (int(header[4]) - 0x21)
	// Real icons sometimes store 257 palette entries. Support these and
	// other nine-bit palettes without narrowing their indices to a byte.
	if colors < 1 || colors > 512 {
		return nil, fmt.Errorf("unsupported NewIcon palette size %d", colors)
	}
	components, used, err := newIconEntries(lines, 5, 8, colors*3)
	if err != nil {
		return nil, fmt.Errorf("NewIcon palette: %w", err)
	}
	depth := max(1, bits.Len(uint(colors-1)))
	indices, rasterLines, err := newIconEntries(lines[used:], 0, depth, count)
	if err != nil {
		return nil, fmt.Errorf("NewIcon raster: %w", err)
	}
	if used+rasterLines != len(lines) {
		return nil, errors.New("excess NewIcon raster lines")
	}
	palette := make([]color.NRGBA, colors)
	for i := range palette {
		palette[i] = color.NRGBA{uint8(components[3*i]), uint8(components[3*i+1]), uint8(components[3*i+2]), 255}
	}
	if header[0] == 'B' {
		palette[0].A = 0
	}
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i, index := range indices {
		if int(index) >= len(palette) {
			return nil, fmt.Errorf("NewIcon pixel index %d exceeds palette", index)
		}
		c := palette[index]
		pixel := out.Pix[i*4:][:4]
		pixel[0], pixel[1], pixel[2], pixel[3] = c.R, c.G, c.B, c.A
	}
	return out, nil
}

// newIconEntries reads bounded sample counts instead of expanding runs into
// an unbounded buffer. The last palette string is consumed entirely; the raster
// starts in the following string with no shared padding bits.
func newIconEntries(lines [][]byte, firstOffset, width, count int) ([]uint16, int, error) {
	entries := make([]uint16, 0, count)
	mask := uint16(1<<width) - 1
	for lineNum, line := range lines {
		if lineNum == 0 {
			line = line[firstOffset:]
		}
		if len(line) == 0 {
			if lineNum == 0 && firstOffset != 0 {
				continue
			}
			return nil, 0, errors.New("empty encoded line")
		}
		var sample uint16
		available := 0
		for _, encoded := range line {
			groups, value := 1, byte(0)
			switch {
			case encoded >= 0x20 && encoded <= 0x6f:
				value = encoded - 0x20
			case encoded >= 0xa1 && encoded <= 0xd0:
				value = encoded - 0x51
			case encoded >= 0xd1:
				groups = int(encoded) - 0xd0
			default:
				return nil, 0, fmt.Errorf("invalid encoded byte 0x%02x", encoded)
			}
			for range groups {
				sample = sample<<7 | uint16(value)
				available += 7
				for available >= width {
					available -= width
					entries = append(entries, (sample>>available)&mask)
					if len(entries) == count {
						// Ignore remaining groups in this string, including a partial zero run.
						return entries, lineNum + 1, nil
					}
				}
			}
		}
		// Residual bits are discarded regardless of their values. Palette
		// and raster samples never carry over a ToolTypes string boundary.
	}
	return nil, 0, errors.New("truncated encoded data")
}
