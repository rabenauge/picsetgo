// Package icns reads and writes Apple Icon Image files.
package icns

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"slices"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/imagereader"
	"github.com/rabenauge/picsetgo/internal/jpeg2000"
)

const (
	magic        = "icns"
	headerSize   = 8
	maxIconSide  = 1024
	maxIconParts = 1024
)

// Decoder reads the largest supported rendition of an Apple icon family.
type Decoder struct{}

func init() { picsetgo.Register(Decoder{}) }

func (Decoder) Format() string { return magic }

func (Decoder) DecoderFeatures() picsetgo.DecoderFeatures {
	return picsetgo.DecoderFeatures{
		MaxBitDepth: 16, SupportsTransparency: new(true),
		SupportsAnimation: new(false), SupportsHDR: new(false),
		SupportsMipmaps: new(false), SupportsMultipleImages: new(true),
		SupportsEmbeddedPreview: new(false),
	}
}

func (Decoder) FormatInfo() picsetgo.FormatInfo {
	return picsetgo.FormatInfo{
		Format:      magic,
		Description: "Apple Icon Image",
		Extensions:  []string{".icns"},
		MimeTypes:   []string{"image/x-icns"},
	}
}

func (d Decoder) Match(data []byte) bool { return d.MatchSignature(data) }

func (Decoder) MatchSignature(data []byte) bool {
	return bytes.HasPrefix(data, []byte(magic))
}

// Decode reads an ICNS icon family and returns the largest readable rendition.
func Decode(r io.Reader) (image.Image, error) { return imagereader.Decode(r, Decoder{}) }

// DecodeConfig reports the dimensions and color model of the selected rendition.
// It validates the selected pixel data so damaged renditions fall back to the
// same dimensions as Decode.
func DecodeConfig(r io.Reader) (image.Config, error) {
	img, err := Decode(r)
	if err != nil {
		return image.Config{}, err
	}
	return image.Config{ColorModel: img.ColorModel(), Width: img.Bounds().Dx(), Height: img.Bounds().Dy()}, nil
}

func (d Decoder) Decode(data []byte) (*picsetgo.Image, error) {
	return d.DecodeLimited(data, picsetgo.DecodeLimits{})
}

func (d Decoder) DecodeLimited(data []byte, limits picsetgo.DecodeLimits) (*picsetgo.Image, error) {
	candidates, masks, firstErr := d.inspect(data)
	for _, item := range candidates {
		if item.width == 0 || item.height == 0 {
			break
		}
		if _, err := limits.RasterBytes(item.config()); err != nil {
			return nil, err
		}
		pixels, err := item.decode(masks)
		if err != nil {
			if firstErr == nil {
				firstErr = fmt.Errorf("%s: %w", item.kind, err)
			}
			continue
		}
		bounds := pixels.Bounds()
		var warnings []string
		if firstErr != nil {
			warnings = append(warnings, fmt.Sprintf("ICNS rendition %v; using %s (%dx%d)", firstErr, item.kind, bounds.Dx(), bounds.Dy()))
		}
		return &picsetgo.Image{Warnings: warnings,
			Image: pixels, Format: magic,
			Meta: map[string]any{"width": bounds.Dx(), "height": bounds.Dy(), "element": item.kind},
		}, nil
	}
	if firstErr != nil {
		return nil, fmt.Errorf("no readable ICNS rendition: %w", firstErr)
	}
	return nil, errors.New("no supported ICNS rendition")
}

// inspect ranks headers without invoking a pixel decoder. Keep diagnostics
// for corrupt entries so a readable fallback can report them.
func (d Decoder) inspect(data []byte) ([]element, maskSet, error) {
	if len(data) < headerSize || !d.MatchSignature(data) {
		return nil, nil, errors.New("invalid ICNS header")
	}
	if len(data) > imagelimit.MaxBytes {
		return nil, nil, picsetgo.ErrInputTooLarge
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
		item.width, item.height, err = item.dimensions()
		if err != nil && firstErr == nil {
			firstErr = fmt.Errorf("%s: %w", item.kind, err)
		}
	}
	slices.SortStableFunc(candidates, func(a, b element) int {
		if delta := b.width*b.height - a.width*a.height; delta != 0 {
			return delta
		}
		return b.quality() - a.quality()
	})

	if len(candidates) == 0 || candidates[0].width == 0 {
		if firstErr == nil {
			firstErr = errors.New("no supported ICNS rendition")
		}
		return nil, nil, firstErr
	}
	return candidates, masks, firstErr
}

type encoding uint8

const (
	monochrome encoding = iota + 1
	indexed4
	indexed8
	legacyRGB
	compressedARGB
	embeddedPNG
	embeddedJP2
)

type element struct {
	model         color.Model
	jp2           jpeg2000.Header
	kind          string
	data          []byte
	encoding      encoding
	width, height int
}

func (e element) quality() int {
	if e.encoding >= compressedARGB {
		return int(compressedARGB)
	}
	return int(e.encoding)
}

type maskSet map[string][]byte

func readElements(data []byte) ([]element, maskSet, error) {
	var candidates []element
	masks := make(maskSet)
	for len(data) != 0 {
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
		if item := recognizeElement(kind, payload); item.encoding != 0 {
			if len(candidates) == maxIconParts {
				return nil, nil, errors.New("too many ICNS renditions")
			}
			candidates = append(candidates, item)
		}
	}
	return candidates, masks, nil
}

func recognizeElement(kind string, data []byte) element {
	e := element{kind: kind, data: data}
	switch kind {
	case "is32", "ic04", "icp4":
		e.width, e.height = 16, 16
	case "il32", "ic05", "icp5", "ic11":
		e.width, e.height = 32, 32
	case "icsb":
		e.width, e.height = 18, 18
	case "icsB":
		e.width, e.height = 36, 36
	case "sb24":
		e.width, e.height = 24, 24
	case "ih32", "SB24":
		e.width, e.height = 48, 48
	case "icp6", "ic12":
		e.width, e.height = 64, 64
	case "it32", "ic07":
		e.width, e.height = 128, 128
	case "ic08", "ic13":
		e.width, e.height = 256, 256
	case "ic09", "ic14":
		e.width, e.height = 512, 512
	case "ic10":
		e.width, e.height = 1024, 1024
	case "ICON", "ICN#", "icl4", "icl8":
		e.width, e.height = 32, 32
	case "icm#", "icm4", "icm8":
		e.width, e.height = 16, 12
	case "ics#", "ics4", "ics8":
		e.width, e.height = 16, 16
	case "ich#", "ich4", "ich8":
		e.width, e.height = 48, 48
	default:
		return e
	}
	switch kind {
	case "ICON", "ICN#", "icm#", "ics#", "ich#":
		e.encoding = monochrome
	case "icm4", "ics4", "icl4", "ich4":
		e.encoding = indexed4
	case "icm8", "ics8", "icl8", "ich8":
		e.encoding = indexed8
	default:
		switch {
		case bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")):
			e.encoding = embeddedPNG
		case bytes.HasPrefix(data, []byte(jpeg2000.JP2Signature)), bytes.HasPrefix(data, []byte(jpeg2000.J2KSignature)):
			e.encoding = embeddedJP2
		case bytes.HasPrefix(data, []byte("ARGB")):
			e.encoding = compressedARGB
		default:
			switch kind {
			case "is32", "il32", "ih32", "it32", "icp4", "icp5":
				e.encoding = legacyRGB
			}
		}
	}
	return e
}

func (e *element) dimensions() (int, int, error) {
	w, h := e.width, e.height
	switch e.encoding {
	case embeddedPNG:
		cfg, err := png.DecodeConfig(bytes.NewReader(e.data))
		if err != nil {
			return 0, 0, err
		}
		e.model = cfg.ColorModel
		w, h = cfg.Width, cfg.Height
	case embeddedJP2:
		header, err := jpeg2000.Inspect(e.data)
		if err != nil {
			return 0, 0, err
		}
		e.jp2 = header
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

func (e element) decode(masks maskSet) (image.Image, error) {
	switch e.encoding {
	case embeddedPNG:
		return png.Decode(bytes.NewReader(e.data))
	case embeddedJP2:
		return e.jp2.Decode(e.data)
	case compressedARGB:
		pix := image.NewNRGBA(image.Rect(0, 0, e.width, e.height))
		return pix, unpackChannels(pix.Pix, e.data[4:], []int{3, 0, 1, 2})
	case legacyRGB:
		return e.decodeRGB(masks)
	default:
		return e.decodeIndexed(masks)
	}
}

func (e element) config() image.Config {
	model := e.model
	if model == nil {
		model = color.NRGBAModel
	}
	return image.Config{Width: e.width, Height: e.height, ColorModel: model}
}

// ImageConfig reports the preferred header. Decode can fall back if its
// pixels are damaged. DecodeConfig retains its pixel-validated selection.
func (d Decoder) ImageConfig(data []byte) (image.Config, error) {
	candidates, _, err := d.inspect(data)
	if len(candidates) == 0 {
		return image.Config{}, err
	}
	return candidates[0].config(), nil
}

func (d Decoder) CollectionEntries(data []byte) ([]picsetgo.CollectionEntry, error) {
	candidates, masks, err := d.inspect(data)
	if len(candidates) == 0 {
		return nil, err
	}
	var entries []picsetgo.CollectionEntry
	for i, item := range candidates {
		if item.width == 0 || item.height == 0 {
			continue
		}
		info := picsetgo.EntryInfo{Kind: picsetgo.EntryIcon, SourceIndex: i, Width: item.width, Height: item.height, Name: item.kind}
		entries = append(entries, picsetgo.CollectionEntry{Info: info, Decode: func(l picsetgo.DecodeLimits) (*picsetgo.Image, error) {
			if _, err := l.RasterBytes(item.config()); err != nil {
				return nil, err
			}
			pixels, err := item.decode(masks)
			if err != nil {
				return nil, err
			}
			return &picsetgo.Image{Image: pixels, Format: magic, Meta: map[string]any{"width": item.width, "height": item.height, "element": item.kind}}, nil
		}})
	}
	return entries, nil
}
