// Package vtf decodes PC Valve Texture Format 7.0–7.6 textures.
package vtf

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"io"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

// Magic is the four-byte PC VTF signature.
const Magic = "VTF\x00"

// Decoder reads the first frame, face and depth slice at full resolution.
type Decoder struct{}

func init() { picsetgo.Register(Decoder{}) }

func (Decoder) Format() string { return "vtf" }

func (Decoder) DecoderFeatures() picsetgo.DecoderFeatures {
	return picsetgo.DecoderFeatures{
		MaxBitDepth: 16, SupportsTransparency: new(true),
		SupportsAnimation: new(false), SupportsHDR: new(true),
		SupportsMipmaps: new(false), SupportsMultipleImages: new(false),
		SupportsEmbeddedPreview: new(false),
	}
}

func (Decoder) FormatInfo() picsetgo.FormatInfo {
	return picsetgo.FormatInfo{
		Format: "vtf", Description: "Valve Texture Format 7 PC textures",
		Extensions: []string{".vtf"}, MimeTypes: []string{"image/x-vtf"},
	}
}

func (d Decoder) Match(data []byte) bool                 { return d.MatchSignature(data) }
func (Decoder) MatchSignature(data []byte) bool          { return bytes.HasPrefix(data, []byte(Magic)) }
func (d Decoder) MatchReaderAtPrefix(prefix []byte) bool { return d.MatchSignature(prefix) }

func (Decoder) Decode(data []byte) (*picsetgo.Image, error) {
	return decodeAt(bytes.NewReader(data), int64(len(data)))
}

func (d Decoder) DecodeReaderAt(r io.ReaderAt, size int64) (*picsetgo.Image, bool, error) {
	var prefix [len(Magic)]byte
	if n, _ := r.ReadAt(prefix[:], 0); n != len(prefix) || !d.MatchSignature(prefix[:]) {
		return nil, false, nil
	}
	img, err := decodeAt(r, size)
	return img, true, err
}

// Decode reads the first full-resolution image. Seekable inputs skip other surfaces.
func Decode(r io.Reader) (image.Image, error) {
	section, err := imagelimit.InputSection(r)
	if err != nil {
		return nil, err
	}
	var img *picsetgo.Image
	if section != nil {
		img, err = decodeAt(section, section.Size())
	} else {
		var data []byte
		data, err = imagelimit.ReadInput(r)
		if err == nil {
			img, err = (Decoder{}).Decode(data)
		}
	}
	if err != nil {
		if errors.Is(err, imagelimit.ErrInputTooLarge) {
			return nil, err
		}
		return nil, &picsetgo.DecodeError{Format: "vtf", Err: err}
	}
	return img, nil
}

// DecodeConfig reports the full-resolution geometry without reading image data.
func DecodeConfig(r io.Reader) (image.Config, error) {
	h, err := readHeader(r)
	if err != nil {
		return image.Config{}, err
	}
	if h.aux.start == 0 {
		if _, err := h.rawBase(false); err != nil {
			return image.Config{}, err
		}
	}
	model := color.NRGBAModel
	if h.format.hdr() {
		model = color.NRGBA64Model
	}
	return image.Config{Width: h.width, Height: h.height, ColorModel: model}, nil
}

func decodeAt(r io.ReaderAt, size int64) (*picsetgo.Image, error) {
	if size > imagelimit.MaxBytes {
		return nil, imagelimit.ErrInputTooLarge
	}
	h, err := readHeader(io.NewSectionReader(r, 0, size))
	if err != nil {
		return nil, err
	}
	h.image.end = min(size, h.image.end)
	h.aux.end = min(size, h.aux.end)
	pixels, err := h.decodeBase(r)
	if err != nil {
		return nil, err
	}
	var warnings []string
	if h.format.hdr() {
		warnings = append(warnings, "VTF BC6H image.Image output is an SDR preview. Native HDR samples are available in *vtf.FloatImage.")
	}
	if h.frames > 1 || h.faces > 1 || h.depth > 1 {
		warnings = append(warnings, fmt.Sprintf("Showing VTF frame 1 of %d, face 1 of %d and depth slice 1 of %d.", h.frames, h.faces, h.depth))
	}
	return &picsetgo.Image{Image: pixels, Format: "vtf", Warnings: warnings, Meta: map[string]any{
		"version": fmt.Sprintf("7.%d", h.minor), "width": h.width, "height": h.height,
		"depth": h.depth, "mipmapCount": h.mips, "frameCount": h.frames, "faceCount": h.faces,
		"pixelFormat": formats[h.format].Name, "flags": h.flags,
	}}, nil
}

func (Decoder) ImageConfig(data []byte) (image.Config, error) {
	return DecodeConfig(bytes.NewReader(data))
}
