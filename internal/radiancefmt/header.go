// Package radiancefmt handles the Radiance picture header and scanline framing.
package radiancefmt

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

const (
	Magic          = "#?RADIANCE"
	rgbeMagic      = "#?RGBE"
	autopanoMagic  = "#?AUTOPANO"
	RGBE           = "32-bit_rle_rgbe"
	XYZE           = "32-bit_rle_xyze"
	MaxHeaderBytes = 1 << 20
)

type Axis struct {
	Tag    string
	Length int
}

type Header struct {
	Encoding      string
	Major, Minor  Axis
	Width, Height int
	RasterOffset  int
}

// LineKind identifies a line within the picture header.
type LineKind int

const (
	IdentifierLine LineKind = iota
	RecordLine
	SeparatorLine
	ResolutionLine
)

func pictureMagic(line string) bool {
	return line == Magic || line == rgbeMagic || line == autopanoMagic
}

func pictureEncoding(line string) bool {
	return line == RGBE || line == XYZE
}

// MatchPicture checks the signature and format. Radiance also uses its magic for non-image files. Check the format field
// before claiming a match. Older pictures can omit it.
func MatchPicture(data []byte) bool {
	if !bytes.HasPrefix(data, []byte("#?")) {
		return false
	}
	data = data[:min(len(data), MaxHeaderBytes)]
	line, data, ok := bytes.Cut(data, []byte{'\n'})
	if !ok || !pictureMagic(string(bytes.TrimSuffix(line, []byte{'\r'}))) {
		return false
	}
	for len(data) > 0 {
		line, data, ok = bytes.Cut(data, []byte{'\n'})
		value := bytes.TrimSpace(line)
		if encoding, found := bytes.CutPrefix(value, []byte("FORMAT=")); found {
			return pictureEncoding(string(bytes.TrimSpace(encoding)))
		}
		if ok && len(value) == 0 {
			resolution, _, _ := bytes.Cut(data, []byte{'\n'})
			return new(Header).readResolution(string(resolution)) == nil
		}
	}
	return false
}

// ReadHeader reads through the resolution line. The visitor, if supplied,
// receives each original line with its line ending.
func ReadHeader(r io.ByteReader, visit func(LineKind, string) error) (Header, error) {
	h := Header{Encoding: RGBE}
	var scratch []byte
	readLine := func() (string, error) {
		scratch = scratch[:0]
		for h.RasterOffset < MaxHeaderBytes {
			b, err := r.ReadByte()
			if err != nil {
				return "", fmt.Errorf("radiance: read header: %w", err)
			}
			h.RasterOffset++
			scratch = append(scratch, b)
			if b == '\n' {
				return string(scratch), nil
			}
		}
		return "", errors.New("radiance: header exceeds size limit")
	}
	report := func(kind LineKind, raw string) error {
		if visit != nil {
			return visit(kind, raw)
		}
		return nil
	}
	raw, err := readLine()
	if err != nil {
		return Header{}, err
	}
	if !pictureMagic(strings.TrimSpace(raw)) {
		return Header{}, errors.New("radiance: invalid picture identifier")
	}
	if err := report(IdentifierLine, raw); err != nil {
		return Header{}, err
	}

	hasFormat := false
	for {
		raw, err := readLine()
		if err != nil {
			return Header{}, err
		}
		line := strings.TrimSpace(raw)
		if line == "" {
			if err := report(SeparatorLine, raw); err != nil {
				return Header{}, err
			}
			break
		}
		if key, value, _ := strings.Cut(line, "="); key == "FORMAT" {
			value = strings.TrimSpace(value)
			if hasFormat || !pictureEncoding(value) {
				return Header{}, fmt.Errorf("radiance: unexpected picture format %q", value)
			}
			h.Encoding, hasFormat = value, true
		}
		if err := report(RecordLine, raw); err != nil {
			return Header{}, err
		}
	}
	raw, err = readLine()
	if err != nil {
		return Header{}, err
	}
	if err := h.readResolution(raw); err != nil {
		return Header{}, err
	}
	if err := report(ResolutionLine, raw); err != nil {
		return Header{}, err
	}
	return h, nil
}

func (h *Header) readResolution(line string) error {
	fields := strings.Fields(line)
	if len(fields) != 4 {
		return errors.New("radiance: invalid resolution")
	}
	for i, a := range []*Axis{&h.Major, &h.Minor} {
		tag := fields[2*i]
		switch tag {
		case "+X", "-X", "+Y", "-Y":
		default:
			return errors.New("radiance: invalid resolution axis")
		}
		n, err := strconv.Atoi(fields[2*i+1])
		if err != nil || n <= 0 {
			return errors.New("radiance: invalid resolution dimension")
		}
		*a = Axis{Tag: tag, Length: n}
	}
	if h.Major.Tag[1] == h.Minor.Tag[1] {
		return errors.New("radiance: repeated resolution axis")
	}
	h.Width, h.Height = h.Minor.Length, h.Major.Length
	if h.Major.Tag[1] == 'X' {
		h.Width, h.Height = h.Height, h.Width
	}
	if err := imagelimit.Dimensions(h.Width, h.Height); err != nil {
		return fmt.Errorf("radiance: %w", err)
	}
	return nil
}

func (h Header) rasterOrder() (start, rowStep, pixelStep int) {
	step := func(a Axis) int {
		stride := 1
		if a.Tag[1] == 'Y' {
			stride = h.Width
		}
		if a.Tag == "-X" || a.Tag == "+Y" {
			start += (a.Length - 1) * stride
			return -stride
		}
		return stride
	}
	rowStep, pixelStep = step(h.Major), step(h.Minor)
	return
}
