// Package ctpk imports Nintendo 3DS CTR Texture Packages.
package ctpk

import (
	"bytes"
	"image"
	"image/color"
	"io"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/ctrtexture"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/imagereader"
)

const Magic = "CTPK"

type Decoder struct{}

func init() { picsetgo.Register(Decoder{}) }

func (Decoder) Format() string { return "ctpk" }

func (d Decoder) FormatInfo() picsetgo.FormatInfo {
	return picsetgo.FormatInfo{
		Format: d.Format(), Description: "Nintendo 3DS CTR Texture Package",
		Extensions: []string{".ctpk"}, MimeTypes: []string{"image/x-ctpk"},
	}
}

func (Decoder) DecoderFeatures() picsetgo.DecoderFeatures {
	return picsetgo.DecoderFeatures{
		MaxBitDepth: 8, SupportsTransparency: new(true),
		SupportsAnimation: new(false), SupportsHDR: new(false),
		SupportsMipmaps: new(true), SupportsMultipleImages: new(true),
		SupportsEmbeddedPreview: new(false),
	}
}

func (d Decoder) Match(b []byte) bool { return d.MatchSignature(b) }

func (Decoder) MatchSignature(b []byte) bool { return bytes.HasPrefix(b, []byte(Magic)) }

func (d Decoder) MatchReaderAtPrefix(b []byte) bool { return d.MatchSignature(b) }

func directory(r io.ReaderAt, size int64) (*ctrtexture.Directory, error) {
	if size > imagelimit.MaxBytes {
		return nil, imagelimit.ErrInputTooLarge
	}
	d, err := ctrtexture.OpenCTPK(func(off int64, n int) ([]byte, error) {
		if off+int64(n) > size {
			return nil, io.ErrUnexpectedEOF
		}
		b := make([]byte, n)
		_, err := r.ReadAt(b, off)
		return b, err
	})
	if err != nil {
		return nil, err
	}
	if d.Start+d.Size > size {
		return nil, io.ErrUnexpectedEOF
	}
	return d, nil
}

func open(r io.Reader) (*io.SectionReader, error) {
	s, err := imagelimit.InputSection(r)
	if err != nil || s != nil {
		return s, err
	}
	b, err := imagelimit.ReadInput(r)
	if err != nil {
		return nil, err
	}
	return io.NewSectionReader(bytes.NewReader(b), 0, int64(len(b))), nil
}

func (d Decoder) Decode(data []byte) (*picsetgo.Image, error) {
	return d.DecodeLimited(data, picsetgo.DecodeLimits{})
}

func (d Decoder) DecodeLimited(data []byte, l picsetgo.DecodeLimits) (*picsetgo.Image, error) {
	return decode(bytes.NewReader(data), int64(len(data)), 0, 0, l)
}

func (d Decoder) DecodeReaderAt(r io.ReaderAt, size int64) (*picsetgo.Image, bool, error) {
	var sig [4]byte
	if _, err := r.ReadAt(sig[:], 0); err != nil {
		return nil, false, err
	}
	if !d.Match(sig[:]) {
		return nil, false, nil
	}
	img, err := decode(r, size, 0, 0, picsetgo.DecodeLimits{})
	return img, true, err
}

// Decode reads the base level of the first texture.
func Decode(r io.Reader) (image.Image, error) {
	img, err := DecodeTexture(r, 0, 0)
	if err != nil {
		return nil, err
	}
	return img, nil
}

// DecodeTexture selects a zero-based texture and mip level. Seekable inputs
// need only the selected directory entry, name and visible tile rows.
func DecodeTexture(r io.Reader, index, level int) (*picsetgo.Image, error) {
	s, err := open(r)
	if err != nil {
		return nil, err
	}
	return decode(s, s.Size(), index, level, picsetgo.DecodeLimits{})
}

func decode(r io.ReaderAt, size int64, index, level int, l picsetgo.DecodeLimits) (*picsetgo.Image, error) {
	d, err := directory(r, size)
	if err != nil {
		return nil, err
	}
	t, err := d.Texture(index)
	if err != nil {
		return nil, err
	}
	return render(r, t, level, l)
}

func render(r io.ReaderAt, t ctrtexture.Texture, level int, l picsetgo.DecodeLimits) (*picsetgo.Image, error) {
	s, err := t.Level(level)
	if err != nil {
		return nil, err
	}
	if err := l.CheckRaster(s.Width, s.Height, 4); err != nil {
		return nil, err
	}
	img, err := s.Pixels(r)
	if err != nil {
		return nil, err
	}
	return &picsetgo.Image{Image: img, Format: "ctpk", Meta: t.Fields(s, level)}, nil
}

// DecodeConfig only reads the header and first descriptor.
func DecodeConfig(r io.Reader) (image.Config, error) {
	b, err := imagereader.Header(r, 64)
	if err != nil {
		return image.Config{}, err
	}
	return Decoder{}.ImageConfig(b)
}

func (Decoder) ImageConfig(b []byte) (image.Config, error) {
	t, err := ctrtexture.FirstCTPK(b)
	if err != nil {
		return image.Config{}, err
	}
	if _, err = t.Level(0); err != nil {
		return image.Config{}, err
	}
	return image.Config{Width: t.Width, Height: t.Height, ColorModel: color.NRGBAModel}, nil
}

func (Decoder) CollectionEntries(data []byte) ([]picsetgo.CollectionEntry, error) {
	r := bytes.NewReader(data)
	d, err := directory(r, int64(len(data)))
	if err != nil {
		return nil, err
	}
	var entries []picsetgo.CollectionEntry
	for i := range d.Count {
		t, err := d.Texture(i)
		if err != nil {
			return nil, err
		}
		if t.Levels > picsetgo.MaxCollectionEntries-len(entries) {
			return nil, picsetgo.ErrDecodeLimit
		}
		for level := range t.Levels {
			info := picsetgo.EntryInfo{
				Kind: picsetgo.EntryTexture, SourceIndex: i, Name: t.Name, Level: level,
				Width: max(1, t.Width>>level), Height: max(1, t.Height>>level),
			}
			if level != 0 {
				info.Kind = picsetgo.EntryMipLevel
			}
			entries = append(entries, picsetgo.CollectionEntry{Info: info, Decode: func(l picsetgo.DecodeLimits) (*picsetgo.Image, error) {
				return render(r, t, level, l)
			}})
		}
	}
	return entries, nil
}
