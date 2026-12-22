// Package xbm reads and writes monochrome X Bitmap files.
package xbm

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"io"
	"strconv"
	"strings"
	"text/scanner"
	"unicode"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/bitplane"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/imagereader"
)

const maxHeaderSize = 1024 * 1024

type Decoder struct{}

func init() { picsetgo.Register(Decoder{}) }

func (Decoder) Format() string { return "xbm" }

func (Decoder) DecoderFeatures() picsetgo.DecoderFeatures {
	return picsetgo.DecoderFeatures{
		MaxBitDepth: 1, SupportsTransparency: new(false),
		SupportsAnimation: new(false), SupportsHDR: new(false),
		SupportsMipmaps: new(false), SupportsMultipleImages: new(false),
		SupportsEmbeddedPreview: new(false),
	}
}

func (Decoder) FormatInfo() picsetgo.FormatInfo {
	return picsetgo.FormatInfo{
		Format:      "xbm",
		Description: "X Bitmap monochrome bitmap",
		Extensions:  []string{".xbm"},
		MimeTypes:   []string{"image/x-xbitmap"},
	}
}

func (d Decoder) Match(data []byte) bool { return d.MatchSignature(data) }

func (Decoder) MatchSignature(data []byte) bool {
	prefix := bytes.TrimLeft(data[:min(len(data), maxHeaderSize)], " \t\n\r")
	if len(prefix) == 0 || (prefix[0] != '#' && prefix[0] != '/' && prefix[0] != 0xef) {
		return false
	}
	_, err := readHeader(bitmapScanner(bytes.NewReader(prefix)))
	return err == nil
}

// Decode reads an X10 or X11 bitmap. The returned *picsetgo.Image includes
// any x_hot and y_hot cursor hotspot coordinates declared in the source.
func Decode(r io.Reader) (image.Image, error) {
	return imagereader.Decode(r, Decoder{})
}

// DecodeConfig reads the dimensions and color model without decoding pixels.
func DecodeConfig(r io.Reader) (image.Config, error) {
	if r == nil {
		return image.Config{}, errors.New("xbm: nil reader")
	}
	h, err := readHeader(bitmapScanner(io.LimitReader(r, maxHeaderSize)))
	if err == nil {
		err = imagelimit.Dimensions(h.width, h.height)
	}
	if err != nil {
		return image.Config{}, err
	}
	return image.Config{ColorModel: color.GrayModel, Width: h.width, Height: h.height}, nil
}

func (Decoder) Decode(data []byte) (*picsetgo.Image, error) {
	if len(data) > imagelimit.MaxBytes {
		return nil, imagelimit.ErrInputTooLarge
	}
	s := bitmapScanner(bytes.NewReader(data[:min(len(data), maxHeaderSize)]))
	h, err := readHeader(s)
	if err != nil {
		return nil, err
	}
	if err := imagelimit.Dimensions(h.width, h.height); err != nil {
		return nil, err
	}
	remaining := data[s.Pos().Offset:]
	// Each literal requires at least one digit and a comma or closing brace.
	// Check the available bytes before allocating the decoded image.
	valuesPerRow := (h.width + h.bitsPerValue - 1) / h.bitsPerValue
	if valuesPerRow*h.height > len(remaining)/2 {
		return nil, errors.New("xbm: truncated bitmap data")
	}
	img := image.NewGray(image.Rect(0, 0, h.width, h.height))
	for y := range h.height {
		row := img.Pix[y*img.Stride:][:h.width]
		for x := 0; x < h.width; x += h.bitsPerValue {
			value, rest, err := readBitmapValue(remaining, h.bitsPerValue)
			if err != nil {
				return nil, err
			}
			// X10 packs words per row. Bits past the row width, including
			// the high padding byte of a short word, do not carry over.
			for bit := 0; bit < min(h.bitsPerValue, h.width-x); bit += 8 {
				// XBM draws the low bit first, with set bits black.
				white := bitplane.Expand(^byte(value>>bit)) * 255
				dst := row[x+bit:]
				if len(dst) >= 8 {
					binary.BigEndian.PutUint64(dst, white)
				} else {
					var tail [8]byte
					binary.BigEndian.PutUint64(tail[:], white)
					copy(dst, tail[:])
				}
			}
			remaining = rest
			if len(remaining) > 0 && remaining[0] == ',' {
				remaining = remaining[1:]
			} else if x+h.bitsPerValue < h.width || y+1 < h.height {
				return nil, errors.New("xbm: missing bitmap value separator")
			}
		}
	}
	remaining = skipSpaceAndComments(remaining)
	if len(remaining) == 0 || remaining[0] != '}' {
		return nil, errors.New("xbm: expected end of bitmap array")
	}
	meta := map[string]any{"width": h.width, "height": h.height}
	for _, key := range []string{"x_hot", "y_hot"} {
		if coordinate, ok := h.fields[key]; ok {
			meta[key] = coordinate
		}
	}
	return &picsetgo.Image{Image: img, Format: "xbm", Meta: meta}, nil
}

type bitmapHeader struct {
	width, height int
	bitsPerValue  int
	fields        map[string]int
}

func bitmapScanner(r io.Reader) *scanner.Scanner {
	var s scanner.Scanner
	s.Init(r)
	s.Mode = scanner.ScanIdents | scanner.ScanInts | scanner.ScanStrings | scanner.ScanChars | scanner.ScanComments | scanner.SkipComments
	s.Whitespace &^= 1 << '\n'
	// Xlib accepts dots in names, as used in the Ghostscript bitmaps.
	s.IsIdentRune = func(r rune, i int) bool {
		return r == '_' || unicode.IsLetter(r) || i > 0 && (r == '.' || unicode.IsDigit(r))
	}
	s.Error = func(*scanner.Scanner, string) {}
	return &s
}

func readHeader(s *scanner.Scanner) (bitmapHeader, error) {
	var stem string
	fields := make(map[string]int, 4)
	token := s.Scan()
	for token == '\n' || token == '#' {
		if token == '#' {
			if s.Scan() != scanner.Ident {
				return bitmapHeader{}, errors.New("xbm: invalid bitmap directive")
			}
			directive := s.TokenText()
			if directive == "ifndef" && s.Scan() == scanner.Ident && s.Scan() == '\n' {
				token = s.Scan()
				continue
			}
			if directive != "define" || s.Scan() != scanner.Ident {
				return bitmapHeader{}, errors.New("xbm: invalid bitmap definition")
			}
			name := s.TokenText()
			var field string
			for _, key := range []string{"width", "height", "x_hot", "y_hot"} {
				if prefix, ok := strings.CutSuffix(name, "_"+key); ok && prefix != "" {
					if stem != "" && prefix != stem {
						return bitmapHeader{}, errors.New("xbm: inconsistent bitmap names")
					}
					stem, field = prefix, key
					break
				}
			}
			if field == "" {
				skipMacro(s)
				token = s.Scan()
				continue
			}
			if _, repeated := fields[field]; repeated {
				return bitmapHeader{}, fmt.Errorf("xbm: unexpected definition %q", name)
			}
			value := ""
			token = s.Scan()
			if token == '-' || token == '+' {
				value = s.TokenText()
				token = s.Scan()
			}
			if token != scanner.Int {
				return bitmapHeader{}, fmt.Errorf("xbm: invalid %s", field)
			}
			literal := s.TokenText()
			if isIntegerSuffixRune(s.Peek()) {
				s.Scan()
				if !validIntegerSuffix(s.TokenText()) {
					return bitmapHeader{}, fmt.Errorf("xbm: invalid integer suffix for %s", name)
				}
			}
			if s.Scan() != '\n' {
				return bitmapHeader{}, fmt.Errorf("xbm: invalid %s", field)
			}
			n, err := strconv.Atoi(value + literal)
			if err != nil {
				return bitmapHeader{}, fmt.Errorf("xbm: invalid %s", field)
			}
			fields[field] = n
		}
		token = s.Scan()
	}
	width, hasWidth := fields["width"]
	height, hasHeight := fields["height"]
	if !hasWidth || !hasHeight {
		return bitmapHeader{}, errors.New("xbm: missing bitmap dimensions")
	}
	if token != scanner.Ident || s.TokenText() != "static" {
		return bitmapHeader{}, errors.New("xbm: missing bitmap array")
	}
	s.Whitespace |= 1 << '\n'
	s.Scan()
	if s.TokenText() == "const" {
		s.Scan()
	}
	if s.TokenText() == "unsigned" || s.TokenText() == "signed" {
		s.Scan()
	}
	var bits int
	switch s.TokenText() {
	case "char":
		bits = 8
	case "short":
		bits = 16
	default:
		return bitmapHeader{}, errors.New("xbm: invalid bitmap array type")
	}
	token = s.Scan()
	if bits == 16 && s.TokenText() == "int" {
		token = s.Scan()
	}
	if s.TokenText() == "const" {
		token = s.Scan()
	}
	if token != scanner.Ident || !strings.HasSuffix(s.TokenText(), "_bits") ||
		s.Scan() != '[' || s.Scan() != ']' || s.Scan() != '=' || s.Scan() != '{' {
		return bitmapHeader{}, errors.New("xbm: invalid bitmap array declaration")
	}
	return bitmapHeader{width: width, height: height, bitsPerValue: bits, fields: fields}, nil
}

func skipMacro(s *scanner.Scanner) {
	var previous rune
	for token := s.Scan(); token != scanner.EOF; token = s.Scan() {
		if token == '\n' && previous != '\\' {
			return
		}
		previous = token
	}
}

func readBitmapValue(data []byte, bits int) (uint64, []byte, error) {
	data = skipSpaceAndComments(data)
	if len(data) == 0 {
		return 0, nil, errors.New("xbm: missing bitmap value")
	}
	negative := data[0] == '-'
	if negative || data[0] == '+' {
		data = skipSpaceAndComments(data[1:])
	}
	const maxLiteralSize = 64
	var end int
	for end < min(maxLiteralSize, len(data)) {
		c := data[end]
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '_') {
			break
		}
		end++
	}
	if end == 0 || end == maxLiteralSize {
		return 0, nil, errors.New("xbm: missing or invalid bitmap value")
	}
	digitEnd := end
	for digitEnd > 0 && isIntegerSuffixRune(rune(data[digitEnd-1])) {
		digitEnd--
	}
	if !validIntegerSuffix(string(data[digitEnd:end])) {
		return 0, nil, fmt.Errorf("xbm: invalid bitmap value %q", data[:end])
	}
	value, err := strconv.ParseUint(string(data[:digitEnd]), 0, bits)
	if err != nil || (negative && value > 1<<(bits-1)) {
		return 0, nil, fmt.Errorf("xbm: invalid %d-bit bitmap value %q", bits, data[:end])
	}
	if negative {
		value = -value
	}
	return value, skipSpaceAndComments(data[end:]), nil
}

func isIntegerSuffixRune(r rune) bool {
	return r == 'u' || r == 'U' || r == 'l' || r == 'L'
}

func validIntegerSuffix(s string) bool {
	// An optional U may precede or follow L or LL.
	if len(s) > 0 && (s[0] == 'u' || s[0] == 'U') {
		s = s[1:]
	} else if len(s) > 0 && (s[len(s)-1] == 'u' || s[len(s)-1] == 'U') {
		s = s[:len(s)-1]
	}
	switch s {
	case "", "l", "L", "ll", "LL":
		return true
	}
	return false
}

func skipSpaceAndComments(data []byte) []byte {
	for {
		for len(data) > 0 && (data[0] == ' ' || data[0] >= '\t' && data[0] <= '\r') {
			data = data[1:]
		}
		switch {
		case bytes.HasPrefix(data, []byte("/*")):
			end := bytes.Index(data[2:], []byte("*/"))
			if end < 0 {
				return nil
			}
			data = data[end+4:]
		case bytes.HasPrefix(data, []byte("//")):
			end := bytes.IndexByte(data, '\n')
			if end < 0 {
				return nil
			}
			data = data[end+1:]
		default:
			return data
		}
	}
}

func (Decoder) ImageConfig(data []byte) (image.Config, error) {
	return DecodeConfig(bytes.NewReader(data))
}
