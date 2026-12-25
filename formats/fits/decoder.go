// Package fits reads astronomical FITS images and exposes their native samples.
package fits

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"io"

	"github.com/rabenauge/picsetgo"
	native "github.com/rabenauge/picsetgo/internal/fits"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

// Magic identifies a FITS primary header.
const Magic = native.Magic

// Header is the typed value of Image.Meta["fits"].
type Header = native.Info

type Decoder struct{}

func init()                    { picsetgo.Register(Decoder{}) }
func (Decoder) Format() string { return "fits" }
func (Decoder) FormatInfo() picsetgo.FormatInfo {
	return picsetgo.FormatInfo{
		Format: "fits", Description: "Flexible Image Transport System astronomical images",
		Extensions: []string{".fits", ".fit", ".fts", ".fits.gz", ".fit.gz", ".fts.gz", ".fz"},
		MimeTypes:  []string{"image/fits", "application/fits"},
	}
}
func (Decoder) DecoderFeatures() picsetgo.DecoderFeatures {
	return picsetgo.DecoderFeatures{
		MaxBitDepth:             64,
		SupportsTransparency:    new(false),
		SupportsAnimation:       new(false),
		SupportsHDR:             new(true),
		SupportsMipmaps:         new(false),
		SupportsMultipleImages:  new(true),
		SupportsEmbeddedPreview: new(false),
	}
}
func (d Decoder) Match(b []byte) bool { return d.MatchSignature(b) }
func (Decoder) MatchSignature(b []byte) bool {
	return bytes.HasPrefix(b, []byte(native.Magic)) || native.IsGzip(b) && native.MatchGzip(bytes.NewReader(b))
}
func (Decoder) MatchReaderAtPrefix(b []byte) bool {
	return bytes.HasPrefix(b, []byte(native.Magic[:4]))
}
func (d Decoder) DecodeReaderAt(r io.ReaderAt, size int64) (*picsetgo.Image, bool, error) {
	var sig [len(native.Magic)]byte
	if size < int64(len(sig)) {
		return nil, false, nil
	}
	if _, err := r.ReadAt(sig[:], 0); err != nil || !d.MatchSignature(sig[:]) {
		return nil, false, err
	}
	v, err := DecodeHDU(io.NewSectionReader(r, 0, size), -1, 0)
	return v, true, err
}

func (d Decoder) Decode(data []byte) (*picsetgo.Image, error) {
	return d.DecodeLimited(data, picsetgo.DecodeLimits{})
}
func (Decoder) DecodeLimited(data []byte, l picsetgo.DecodeLimits) (*picsetgo.Image, error) {
	return decode(bytes.NewReader(data), -1, 0, l)
}
func (Decoder) ImageConfig(data []byte) (image.Config, error) {
	return DecodeConfig(bytes.NewReader(data))
}

// DecodeConfig reads through the header of the first image.
func DecodeConfig(r io.Reader) (image.Config, error) {
	h, err := native.SelectHeader(r, -1)
	if err != nil {
		return image.Config{}, err
	}
	w, height := h.Axes[0], h.Axes[1]
	if err := imagelimit.Dimensions(w, height); err != nil {
		return image.Config{}, err
	}
	return image.Config{Width: w, Height: height, ColorModel: model(h.Channels)}, nil
}
func model(channels int) color.Model {
	if channels == 3 {
		return color.NRGBA64Model
	}
	return color.Gray16Model
}

// Decode reads the first available image or plane.
func Decode(r io.Reader) (image.Image, error) {
	v, err := DecodeHDU(r, -1, 0)
	if err != nil {
		return nil, err
	}
	return v, nil
}

// DecodeHDU selects a zero-based header/data unit and plane. Use -1 to
// locate the first image. Tables and empty units count toward the HDU index.
func DecodeHDU(r io.Reader, index, plane int) (*picsetgo.Image, error) {
	return decode(r, index, plane, picsetgo.DecodeLimits{})
}

func decode(r io.Reader, index, plane int, l picsetgo.DecodeLimits) (*picsetgo.Image, error) {
	s, err := imagelimit.InputSection(r)
	if err != nil {
		return nil, err
	}
	if s == nil {
		data, err := imagelimit.ReadInput(r)
		if err != nil {
			return nil, err
		}
		s = io.NewSectionReader(bytes.NewReader(data), 0, int64(len(data)))
	}
	if l.MaxInputBytes > 0 && s.Size() > l.MaxInputBytes {
		return nil, picsetgo.ErrDecodeLimit
	}
	var prefix [3]byte
	s.ReadAt(prefix[:], 0)
	if native.IsGzip(prefix[:]) {
		data, err := native.Expand(s)
		if err != nil {
			return nil, err
		}
		s = io.NewSectionReader(bytes.NewReader(data), 0, int64(len(data)))
	}
	h, err := native.Select(s, index)
	if err != nil {
		return nil, err
	}
	return readPlane(s, h, plane, l)
}

func readPlane(s *io.SectionReader, h native.Header, plane int, l picsetgo.DecodeLimits) (*picsetgo.Image, error) {
	if plane < 0 || plane >= h.Planes {
		return nil, fmt.Errorf("FITS: plane %d out of range", plane)
	}
	w, height := h.Axes[0], h.Axes[1]
	if err := l.CheckRaster(w, height, h.Bytes*h.Channels); err != nil {
		return nil, err
	}
	size := w * height * h.Bytes * h.Channels
	start := int64(h.Offset + plane*size)
	if h.Compression == "" && start+int64(size) > s.Size() || h.Compression != "" && int64(h.Offset+h.Size) > s.Size() {
		return nil, io.ErrUnexpectedEOF
	}
	im := &Image{
		Pix: make([]byte, size), rect: image.Rect(0, 0, w, height),
		bitpix: h.Bitpix, channels: h.Channels,
		scale: h.BScale, zero: h.BZero, blank: h.Blank,
	}
	if h.Compression != "" {
		if err := h.ReadTiles(s, plane, im.Pix); err != nil {
			return nil, err
		}
	} else if _, err := s.ReadAt(im.Pix, start); err != nil {
		return nil, err
	}
	im.displayRange()
	return &picsetgo.Image{Image: im, Format: "fits", Meta: map[string]any{
		"width": w, "height": height, "fits": h.Info.Clone(), "plane": plane, "planeCount": h.Planes,
		"displayMin": im.low, "displayMax": im.high,
	}}, nil
}

// CollectionEntries indexes image HDUs in file order and flattens additional
// axes into planes with the third axis varying fastest.
func (Decoder) CollectionEntries(data []byte) ([]picsetgo.CollectionEntry, error) {
	if len(data) > imagelimit.MaxBytes {
		return nil, imagelimit.ErrInputTooLarge
	}
	if native.IsGzip(data) {
		var err error
		data, err = native.Expand(bytes.NewReader(data))
		if err != nil {
			return nil, err
		}
	}
	s := io.NewSectionReader(bytes.NewReader(data), 0, int64(len(data)))
	scan := native.Scanner{R: s}
	var entries []picsetgo.CollectionEntry
	for {
		h, err := scan.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		if h.Offset+h.Size > len(data) {
			return nil, io.ErrUnexpectedEOF
		}
		if h.Planes > picsetgo.MaxCollectionEntries-len(entries) {
			return nil, picsetgo.ErrDecodeLimit
		}
		for plane := range h.Planes {
			name := h.Value("EXTNAME")
			if name == "" {
				name = fmt.Sprintf("HDU %d", h.HDU)
			}
			if h.Planes > 1 {
				name += fmt.Sprintf(" / plane %d", plane)
			}
			info := picsetgo.EntryInfo{Kind: picsetgo.EntryPart, SourceIndex: h.HDU, Name: name, Layer: plane, Width: h.Axes[0], Height: h.Axes[1]}
			entries = append(entries, picsetgo.CollectionEntry{Info: info, Decode: func(l picsetgo.DecodeLimits) (*picsetgo.Image, error) { return readPlane(s, h, plane, l) }})
		}
	}
	if len(entries) == 0 {
		return nil, errors.New("FITS: no image HDU")
	}
	return entries, nil
}
