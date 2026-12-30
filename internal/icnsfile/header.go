// Package icnsfile inspects Apple icon families and ranks their representations.
package icnsfile

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"slices"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/jpeg2000"
)

const (
	headerSize   = 8
	maxIconSide  = 1024
	maxIconParts = 1024
)

// Inspect ranks headers without invoking a pixel decoder. Keep diagnostics
// for corrupt entries so a readable fallback can report them.
func Inspect(data []byte) ([]Element, MaskSet, error) {
	if len(data) < headerSize || string(data[:4]) != "icns" {
		return nil, nil, errors.New("invalid ICNS header")
	}
	if len(data) > imagelimit.MaxBytes {
		return nil, nil, imagelimit.ErrInputTooLarge
	}
	if length := binary.BigEndian.Uint32(data[4:8]); uint64(length) != uint64(len(data)) {
		return nil, nil, fmt.Errorf("ICNS header declares %d bytes, got %d", length, len(data))
	}

	candidates, masks, err := readElements(data[headerSize:])
	if err != nil {
		return nil, nil, err
	}
	var firstErr error
	for i := range candidates {
		item := &candidates[i]
		item.Width, item.Height, err = item.dimensions()
		if err != nil && firstErr == nil {
			firstErr = fmt.Errorf("%s: %w", item.Kind, err)
		}
	}
	slices.SortStableFunc(candidates, func(a, b Element) int {
		if delta := b.Width*b.Height - a.Width*a.Height; delta != 0 {
			return delta
		}
		return b.quality() - a.quality()
	})

	if len(candidates) == 0 || candidates[0].Width == 0 {
		if firstErr == nil {
			firstErr = errors.New("no supported ICNS rendition")
		}
		return nil, nil, firstErr
	}
	return candidates, masks, firstErr
}

type encoding uint8

const (
	Monochrome encoding = iota + 1
	Indexed4
	Indexed8
	LegacyRGB
	CompressedARGB
	EmbeddedPNG
	EmbeddedJP2
)

type Element struct {
	Offset        int
	model         color.Model
	JP2           jpeg2000.Header
	Kind          string
	Data          []byte
	Encoding      encoding
	Width, Height int
}

func (e Element) quality() int {
	if e.Encoding >= CompressedARGB {
		return int(CompressedARGB)
	}
	return int(e.Encoding)
}

type MaskSet map[string][]byte

func readElements(data []byte) ([]Element, MaskSet, error) {
	offset := headerSize
	var candidates []Element
	masks := make(MaskSet)
	for count := 0; len(data) != 0; count++ {
		if count >= 65536 {
			return nil, nil, errors.New("too many ICNS elements")
		}

		if len(data) < headerSize {
			return nil, nil, errors.New("truncated ICNS element header")
		}
		kind := string(data[:4])
		length := binary.BigEndian.Uint32(data[4:8])
		if length < headerSize || uint64(length) > uint64(len(data)) {
			return nil, nil, fmt.Errorf("invalid %q element length %d", kind, length)
		}
		payload := data[headerSize:int(length)]
		data = data[int(length):]

		if isMask(kind, len(payload)) {
			if masks[kind] == nil {
				masks[kind] = payload
			}
		}
		if item := recognizeElement(kind, payload); item.Encoding != 0 {
			if len(candidates) == maxIconParts {
				return nil, nil, errors.New("too many ICNS renditions")
			}
			item.Offset = offset + headerSize
			candidates = append(candidates, item)
		}
		offset += int(length)
	}
	return candidates, masks, nil
}

func recognizeElement(kind string, data []byte) Element {
	e := Element{Kind: kind, Data: data}
	switch kind {
	case "is32", "ic04", "icp4":
		e.Width, e.Height = 16, 16
	case "il32", "ic05", "icp5", "ic11":
		e.Width, e.Height = 32, 32
	case "icsb":
		e.Width, e.Height = 18, 18
	case "icsB":
		e.Width, e.Height = 36, 36
	case "sb24":
		e.Width, e.Height = 24, 24
	case "ih32", "SB24":
		e.Width, e.Height = 48, 48
	case "icp6", "ic12":
		e.Width, e.Height = 64, 64
	case "it32", "ic07":
		e.Width, e.Height = 128, 128
	case "ic08", "ic13":
		e.Width, e.Height = 256, 256
	case "ic09", "ic14":
		e.Width, e.Height = 512, 512
	case "ic10":
		e.Width, e.Height = 1024, 1024
	case "ICON", "ICN#", "icl4", "icl8":
		e.Width, e.Height = 32, 32
	case "icm#", "icm4", "icm8":
		e.Width, e.Height = 16, 12
	case "ics#", "ics4", "ics8":
		e.Width, e.Height = 16, 16
	case "ich#", "ich4", "ich8":
		e.Width, e.Height = 48, 48
	default:
		return e
	}
	switch kind {
	case "ICON", "ICN#", "icm#", "ics#", "ich#":
		e.Encoding = Monochrome
	case "icm4", "ics4", "icl4", "ich4":
		e.Encoding = Indexed4
	case "icm8", "ics8", "icl8", "ich8":
		e.Encoding = Indexed8
	default:
		switch {
		case bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")):
			e.Encoding = EmbeddedPNG
		case bytes.HasPrefix(data, []byte(jpeg2000.JP2Signature)), bytes.HasPrefix(data, []byte(jpeg2000.J2KSignature)):
			e.Encoding = EmbeddedJP2
		case bytes.HasPrefix(data, []byte("ARGB")):
			e.Encoding = CompressedARGB
		default:
			switch kind {
			case "is32", "il32", "ih32", "it32", "icp4", "icp5":
				e.Encoding = LegacyRGB
			}
		}
	}
	return e
}

func (e *Element) dimensions() (int, int, error) {
	w, h := e.Width, e.Height
	switch e.Encoding {
	case EmbeddedPNG:
		cfg, err := png.DecodeConfig(bytes.NewReader(e.Data))
		if err != nil {
			return 0, 0, err
		}
		e.model = cfg.ColorModel
		w, h = cfg.Width, cfg.Height
	case EmbeddedJP2:
		header, err := jpeg2000.Inspect(e.Data)
		if err != nil {
			return 0, 0, err
		}
		e.JP2 = header
		if header.BitDepth > 8 {
			e.model = color.NRGBA64Model
		}
		w, h = header.Width, header.Height
	}
	if w <= 0 || h <= 0 || w > maxIconSide || h > maxIconSide {
		return 0, 0, fmt.Errorf("invalid ICNS rendition dimensions %dx%d", w, h)
	}
	return w, h, nil
}

func (e Element) Config() image.Config {
	model := e.model
	if model == nil {
		model = color.NRGBAModel
	}
	return image.Config{Width: e.Width, Height: e.Height, ColorModel: model}
}

func isMask(kind string, length int) bool {
	switch kind {
	case "s8mk":
		return length == 16*16
	case "l8mk":
		return length == 32*32
	case "h8mk":
		return length == 48*48
	case "t8mk":
		return length == 128*128
	case "icm#":
		return length == 16*12/4
	case "ics#":
		return length == 16*16/4
	case "ICN#":
		return length == 32*32/4
	case "ich#":
		return length == 48*48/4
	}
	return false
}

func (m MaskSet) Alpha(width, height int) (mask8, mask1 []byte) {
	switch image.Pt(width, height) {
	case image.Pt(16, 12):
		mask1 = m["icm#"]
	case image.Pt(16, 16):
		mask8, mask1 = m["s8mk"], m["ics#"]
	case image.Pt(32, 32):
		mask8, mask1 = m["l8mk"], m["ICN#"]
	case image.Pt(48, 48):
		mask8, mask1 = m["h8mk"], m["ich#"]
	case image.Pt(128, 128):
		mask8 = m["t8mk"]
	}
	if mask1 != nil {
		mask1 = mask1[len(mask1)/2:]
	}
	return mask8, mask1
}
