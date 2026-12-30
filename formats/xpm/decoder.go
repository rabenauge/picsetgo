// Package xpm implements a simple XPM (X PixMap) decoder supporting common XPM3/C-style files.
package xpm

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"strconv"
	"strings"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

type Decoder struct{}

func init() { picsetgo.Register(Decoder{}) }

func (Decoder) Format() string { return "xpm" }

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
		Format:      "xpm",
		Description: "X PixMap (XPM) text-based pixmap format",
		Extensions:  []string{".xpm"},
		MimeTypes:   []string{"image/x-xpixmap"},
	}
}

func (Decoder) Match(data []byte) bool {
	// Quick heuristics: XPM files commonly contain the /* XPM */ header
	// or C-style quoted strings with a header token containing four integers.
	if bytes.HasPrefix(bytes.TrimSpace(data), []byte("/* XPM */")) {
		return true
	}
	start, end, ok := quotedBounds(data)
	if !ok {
		return false
	}
	count := 0
	for field := range bytes.FieldsSeq(data[start:end]) {
		if _, err := strconv.Atoi(string(field)); err != nil {
			return false
		}
		count++
		if count == 4 {
			return true
		}
	}
	return false
}

// quotedBounds finds the contents of the first complete quoted string.
func quotedBounds(s []byte) (start, end int, ok bool) {
	open := bytes.IndexByte(s, '"')
	if open < 0 {
		return 0, 0, false
	}
	for i := open + 1; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++
		case '"':
			return open + 1, i, true
		}
	}
	return 0, 0, false
}

func extractQuotedStrings(data []byte) []string {
	var out []string
	text := string(data)
	for s := data; ; {
		start, end, ok := quotedBounds(s)
		if !ok {
			return out
		}
		out = append(out, text[start:end])
		text = text[end+1:]
		s = s[end+1:]
	}
}

func (Decoder) Decode(data []byte) (*picsetgo.Image, error) {
	strs := extractQuotedStrings(data)
	if len(strs) == 0 {
		// fallback: split by lines and find first non-empty
		return nil, errors.New("no XPM strings found")
	}
	header := strings.Fields(strs[0])
	if len(header) < 4 {
		return nil, errors.New("invalid XPM header")
	}
	width, err := strconv.Atoi(header[0])
	if err != nil {
		return nil, fmt.Errorf("invalid width: %w", err)
	}
	height, err := strconv.Atoi(header[1])
	if err != nil {
		return nil, fmt.Errorf("invalid height: %w", err)
	}
	ncolors, err := strconv.Atoi(header[2])
	if err != nil {
		return nil, fmt.Errorf("invalid ncolors: %w", err)
	}
	cpp, err := strconv.Atoi(header[3])
	if err != nil {
		return nil, fmt.Errorf("invalid chars per pixel: %w", err)
	}
	if width <= 0 || height <= 0 || ncolors < 0 || cpp <= 0 {
		return nil, errors.New("invalid XPM header values")
	}
	if err := imagelimit.Dimensions(width, height); err != nil {
		return nil, err
	}
	if _, err := imagelimit.Bytes(ncolors, cpp); err != nil {
		return nil, fmt.Errorf("invalid XPM color table size: %w", err)
	}
	rowChars, err := imagelimit.Bytes(width, cpp)
	if err != nil {
		return nil, fmt.Errorf("invalid XPM row size: %w", err)
	}
	neededStrings, err := imagelimit.Sum(1, ncolors, height)
	if err != nil {
		return nil, fmt.Errorf("invalid XPM string count: %w", err)
	}
	if len(strs) < neededStrings {
		return nil, errors.New("not enough XPM strings for colors/pixels")
	}

	var warnings []string
	var substitutions, duplicates int
	var firstSpec string
	cmap := map[string]color.NRGBA{}
	for i := 0; i < ncolors; i++ {
		line := strs[1+i]
		if len(line) < cpp {
			return nil, fmt.Errorf("color line too short: %q", line)
		}
		key := line[:cpp]
		if _, exists := cmap[key]; exists {
			duplicates++
		}
		colSpec := selectColorSpec(line[cpp:])
		if col, ok := decodeColorSpec(colSpec); ok {
			cmap[key] = col
			continue
		}
		// Record unsupported colors without reporting a separate warning per entry.
		if substitutions == 0 {
			firstSpec = colSpec
		}
		substitutions++
		cmap[key] = color.NRGBA{0, 0, 0, 255}
	}

	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	// pixel data start at strs[1+ncolors]
	if substitutions > 0 {
		warnings = append(warnings, fmt.Sprintf("XPM could not interpret %d color definitions (first value %.40q); used opaque black", substitutions, firstSpec))
	}
	if duplicates > 0 {
		warnings = append(warnings, fmt.Sprintf("XPM has %d duplicate color definitions; used the last definition for each code", duplicates))
	}
	unknownPixels := 0
	var firstCode string
	base := 1 + ncolors
	for y := 0; y < height; y++ {
		line := strs[base+y]
		if len(line) < rowChars {
			return nil, fmt.Errorf("pixel row too short: %q", line)
		}
		for x := 0; x < width; x++ {
			code := line[x*cpp : (x+1)*cpp]
			col, ok := cmap[code]
			if !ok {
				if unknownPixels == 0 {
					firstCode = code
				}
				unknownPixels++
				col = color.NRGBA{0, 0, 0, 255}
			}
			img.SetNRGBA(x, y, col)
		}
	}

	if unknownPixels > 0 {
		warnings = append(warnings, fmt.Sprintf("XPM has %d pixels with undefined color codes (first code %.40q); used opaque black", unknownPixels, firstCode))
	}
	return &picsetgo.Image{Image: img, Warnings: warnings, Format: "xpm", Meta: map[string]any{"width": width, "height": height}}, nil
}

func (Decoder) ImageConfig(data []byte) (image.Config, error) {
	start, end, ok := quotedBounds(data)
	if !ok {
		return image.Config{}, image.ErrFormat
	}
	fields := bytes.Fields(data[start:end])
	if len(fields) < 4 {
		return image.Config{}, image.ErrFormat
	}
	w, err := strconv.Atoi(string(fields[0]))
	if err != nil {
		return image.Config{}, err
	}
	h, err := strconv.Atoi(string(fields[1]))
	return image.Config{Width: w, Height: h}, err
}

func (Decoder) MatchHeader(data []byte) bool {
	return bytes.HasPrefix(bytes.TrimSpace(data), []byte("/* XPM */"))
}
