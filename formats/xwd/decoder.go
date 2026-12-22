// Package xwd decodes X11 Window Dump files.
package xwd

import (
	"bytes"
	"fmt"
	"image"
	"io"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/imagereader"
)

type Decoder struct{}

func init() { picsetgo.Register(Decoder{}) }

func (Decoder) Format() string { return "xwd" }

func (Decoder) DecoderFeatures() picsetgo.DecoderFeatures {
	return picsetgo.DecoderFeatures{
		MaxBitDepth: 16, SupportsTransparency: new(false),
		SupportsAnimation: new(false), SupportsHDR: new(false),
		SupportsMipmaps: new(false), SupportsMultipleImages: new(false),
		SupportsEmbeddedPreview: new(false),
	}
}

func (d Decoder) FormatInfo() picsetgo.FormatInfo {
	return picsetgo.FormatInfo{
		Format:      d.Format(),
		Description: "X11 Window Dump",
		Extensions:  []string{".xwd"},
		MimeTypes:   []string{"image/x-xwindowdump"},
	}
}

func (d Decoder) Match(data []byte) bool { return d.MatchStructure(data) }

func (Decoder) MatchStructure(data []byte) bool {
	h, err := parseHeader(data)
	return err == nil && len(data) >= h.rasterEnd && len(data) <= imagelimit.MaxBytes
}

// Decode reads an X11 Window Dump, including its window name if present.
func Decode(r io.Reader) (image.Image, error) {
	return imagereader.Decode(r, Decoder{})
}

// DecodeConfig reads the dimensions and color model from the fixed header.
func DecodeConfig(r io.Reader) (image.Config, error) {
	data, err := imagereader.Header(r, fixedHeaderSize)
	if err != nil {
		return image.Config{}, fmt.Errorf("xwd: read header: %w", err)
	}
	h, err := parseHeader(data)
	if err != nil {
		return image.Config{}, err
	}
	return image.Config{ColorModel: h.colorModel(), Width: h.width, Height: h.height}, nil
}

func (d Decoder) Decode(data []byte) (*picsetgo.Image, error) {
	if len(data) > imagelimit.MaxBytes {
		return nil, imagelimit.ErrInputTooLarge
	}
	h, err := parseHeader(data)
	if err != nil {
		return nil, err
	}
	if h.rasterEnd > len(data) {
		return nil, fmt.Errorf("xwd: truncated file, need %d bytes, got %d", h.rasterEnd, len(data))
	}
	img, err := h.decodeRaster(data[h.headerSize:h.rasterStart], data[h.rasterStart:h.rasterEnd])
	if err != nil {
		return nil, err
	}
	name, _, _ := bytes.Cut(data[fixedHeaderSize:h.headerSize], []byte{0})
	meta := map[string]any{
		"width": h.width, "height": h.height, "windowName": string(name),
		"depth": h.depth, "bitsPerPixel": h.bitsPerPixel,
		"pixmapFormat": [...]string{"XYBitmap", "XYPixmap", "ZPixmap"}[h.format],
		"visualClass":  [...]string{"StaticGray", "GrayScale", "StaticColor", "PseudoColor", "TrueColor", "DirectColor"}[h.visual],
		"colorCount":   (h.rasterStart - h.headerSize) / colorEntrySize,
	}
	out := &picsetgo.Image{Image: img, Format: d.Format(), Meta: meta}
	if extra := len(data) - h.rasterEnd; extra > 0 {
		out.Warnings = []string{fmt.Sprintf("xwd: ignored %d trailing bytes after the raster", extra)}
	}
	return out, nil
}

func (Decoder) ImageConfig(data []byte) (image.Config, error) {
	return DecodeConfig(bytes.NewReader(data))
}
