// Package eps imports embedded TIFF and EPSI previews from Encapsulated
// PostScript files. It never interprets PostScript or renders vector graphics.
package eps

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"io"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/previewcodec/tiffcodec"
	"golang.org/x/image/tiff"
)

const (
	dosMagic      = "\xc5\xd0\xd3\xc6"
	dosHeaderSize = 30
)

// ErrNoPreview indicates that the EPS has no supported embedded preview.
var ErrNoPreview = errors.New("eps: no embedded TIFF or EPSI preview found")

var errNotEPS = errors.New("eps: missing EPSF header")

// Decoder imports an EPS at the stored preview resolution.
type Decoder struct{}

func init() { picsetgo.Register(Decoder{}) }

func (Decoder) Format() string { return "eps" }

func (Decoder) DecoderFeatures() picsetgo.DecoderFeatures {
	return picsetgo.DecoderFeatures{
		MaxBitDepth: 16, SupportsTransparency: new(true),
		SupportsAnimation: new(false), SupportsHDR: new(false),
		SupportsMipmaps: new(false), SupportsMultipleImages: new(false),
		SupportsEmbeddedPreview: new(true),
	}
}

func (d Decoder) FormatInfo() picsetgo.FormatInfo {
	return picsetgo.FormatInfo{
		Format:      d.Format(),
		Description: "Encapsulated PostScript (embedded TIFF or EPSI preview)",
		Extensions:  []string{".eps", ".epsf", ".epsi"},
		MimeTypes:   []string{"application/postscript", "image/x-eps"},
	}
}

func (d Decoder) Match(data []byte) bool { return d.MatchSignature(data) }

func (Decoder) MatchSignature(data []byte) bool {
	return bytes.HasPrefix(data, []byte(dosMagic)) || hasEPSFHeader(data)
}

func hasEPSFHeader(data []byte) bool {
	// A generic PostScript document may itself contain nested EPS files.
	if !bytes.HasPrefix(data, []byte("%!PS-Adobe-")) {
		return false
	}
	line := data[:min(len(data), 255)]
	if i := bytes.IndexAny(line, "\r\n"); i >= 0 {
		line = line[:i]
	}
	fields := bytes.Fields(line)
	return len(fields) >= 2 && bytes.HasPrefix(fields[1], []byte("EPSF-"))
}

// Decode reads the preview as a *picsetgo.Image.
func Decode(r io.Reader) (image.Image, error) {
	src, err := input(r)
	if err != nil {
		return nil, err
	}
	img, err := decode(src)
	if err != nil {
		return nil, &picsetgo.DecodeError{Format: "eps", Err: err}
	}
	return img, nil
}

// DecodeConfig reports the embedded raster dimensions and color model.
func DecodeConfig(r io.Reader) (image.Config, error) {
	src, err := input(r)
	if err != nil {
		return image.Config{}, err
	}
	p, err := readPreview(src)
	if err != nil {
		return image.Config{}, err
	}
	return p.config, nil
}

func input(r io.Reader) (*io.SectionReader, error) {
	section, err := imagelimit.InputSection(r)
	if section != nil || err != nil {
		return section, err
	}
	data, err := imagelimit.ReadInput(r)
	if err != nil {
		return nil, err
	}
	return io.NewSectionReader(bytes.NewReader(data), 0, int64(len(data))), nil
}

func (Decoder) Decode(data []byte) (*picsetgo.Image, error) {
	return decode(io.NewSectionReader(bytes.NewReader(data), 0, int64(len(data))))
}

// MatchReaderAtPrefix selects DOS EPS and PostScript candidates.
func (Decoder) MatchReaderAtPrefix(data []byte) bool {
	return bytes.HasPrefix(data, []byte(dosMagic)) || bytes.HasPrefix(data, []byte("%!PS"))
}

// DecodeReaderAt skips the PostScript body on seekable inputs.
func (Decoder) DecodeReaderAt(r io.ReaderAt, size int64) (*picsetgo.Image, bool, error) {
	img, err := decode(io.NewSectionReader(r, 0, size))
	return img, !errors.Is(err, errNotEPS), err
}

type preview struct {
	config image.Config
	tiff   *io.SectionReader
	epsi   *epsiPreview
}

func decode(src *io.SectionReader) (*picsetgo.Image, error) {
	p, err := readPreview(src)
	if err != nil {
		return nil, err
	}
	meta := map[string]any{"width": p.config.Width, "height": p.config.Height, "embeddedPreview": true}
	var pixels image.Image
	if p.tiff != nil {
		pixels, err = tiff.Decode(p.tiff)
		meta["previewEncoding"] = "tiff"
		meta["variant"] = "TIFF preview"
	} else {
		pixels, err = p.epsi.decode(p.config)
		meta["previewEncoding"] = "epsi"
		meta["variant"] = "EPSI preview"
		meta["bitsPerPixel"] = p.epsi.depth
	}
	if err != nil {
		return nil, fmt.Errorf("eps: %s preview: %w", meta["previewEncoding"], err)
	}
	return &picsetgo.Image{Image: pixels, Format: "eps", Meta: meta}, nil
}

func readPreview(src *io.SectionReader) (preview, error) {
	if src.Size() > imagelimit.MaxBytes {
		return preview{}, imagelimit.ErrInputTooLarge
	}
	var header [dosHeaderSize]byte
	n, err := src.ReadAt(header[:], 0)
	if err != nil && err != io.EOF {
		return preview{}, err
	}
	if !bytes.HasPrefix(header[:n], []byte(dosMagic)) {
		return readEPSI(src)
	}
	if n != dosHeaderSize {
		return preview{}, errors.New("eps: truncated binary header")
	}

	// DOS EPS offsets are absolute, little-endian uint32 values. Keep them
	// wide and isolate the TIFF so its own offsets cannot escape the preview.
	le := binary.LittleEndian
	psStart, psLen := int64(le.Uint32(header[4:])), int64(le.Uint32(header[8:]))
	start, length := int64(le.Uint32(header[20:])), int64(le.Uint32(header[24:]))
	if psStart < dosHeaderSize || psLen == 0 || psStart+psLen > src.Size() {
		return preview{}, errors.New("eps: invalid PostScript section")
	}
	if start == 0 && length == 0 {
		p, err := readEPSI(io.NewSectionReader(src, psStart, psLen))
		if errors.Is(err, errNotEPS) {
			return preview{}, ErrNoPreview
		}
		return p, err
	}
	if start < dosHeaderSize || length == 0 || start+length > src.Size() || (start < psStart+psLen && psStart < start+length) {
		return preview{}, errors.New("eps: invalid TIFF preview section")
	}
	section := io.NewSectionReader(src, start, length)
	cfg, err := tiffcodec.Config(section)
	if err != nil {
		return preview{}, fmt.Errorf("eps: TIFF preview: %w", err)
	}
	return preview{config: cfg, tiff: section}, nil
}

func (Decoder) ImageConfig(data []byte) (image.Config, error) {
	return DecodeConfig(bytes.NewReader(data))
}
