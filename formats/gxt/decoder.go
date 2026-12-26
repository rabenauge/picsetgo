// Package gxt imports PlayStation Vita GXT texture packages.
package gxt

import (
	"bytes"
	"image"
	"image/color"
	"io"

	"github.com/rabenauge/picsetgo"
	native "github.com/rabenauge/picsetgo/internal/gxt"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/imagereader"
)

const Magic = native.Magic

type Decoder struct{}

func init() { picsetgo.Register(Decoder{}) }

func (Decoder) Format() string { return "gxt" }

func (d Decoder) FormatInfo() picsetgo.FormatInfo {
	return picsetgo.FormatInfo{
		Format: d.Format(), Description: "PlayStation Vita GXT textures",
		Extensions: []string{".gxt"}, MimeTypes: []string{"image/x-gxt"},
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

func memory(b []byte) native.ReadFunc {
	return func(off int64, n int) ([]byte, error) {
		if off+int64(n) > int64(len(b)) {
			return nil, io.ErrUnexpectedEOF
		}
		return b[off : off+int64(n)], nil
	}
}

func file(r io.ReaderAt) native.ReadFunc {
	return func(off int64, n int) ([]byte, error) {
		b := make([]byte, n)
		_, err := r.ReadAt(b, off)
		return b, err
	}
}

func directory(read native.ReadFunc, size int64) (native.Directory, error) {
	if size > imagelimit.MaxBytes {
		return native.Directory{}, imagelimit.ErrInputTooLarge
	}
	d, err := native.Open(read)
	if err == nil && d.End > size {
		err = io.ErrUnexpectedEOF
	}
	return d, err
}

func (d Decoder) Decode(data []byte) (*picsetgo.Image, error) {
	return d.DecodeLimited(data, picsetgo.DecodeLimits{})
}

func (d Decoder) DecodeLimited(data []byte, l picsetgo.DecodeLimits) (*picsetgo.Image, error) {
	return decode(memory(data), int64(len(data)), 0, 0, l)
}

func (d Decoder) DecodeReaderAt(r io.ReaderAt, size int64) (*picsetgo.Image, bool, error) {
	var sig [4]byte
	if _, err := r.ReadAt(sig[:], 0); err != nil {
		return nil, false, err
	}
	if !d.Match(sig[:]) {
		return nil, false, nil
	}
	img, err := decode(file(r), size, 0, 0, picsetgo.DecodeLimits{})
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

// DecodeTexture selects a zero-based texture and mip level. A seekable
// source only needs the selected descriptor, palette and level.
func DecodeTexture(r io.Reader, index, level int) (*picsetgo.Image, error) {
	s, err := imagelimit.InputSection(r)
	if err != nil {
		return nil, err
	}
	if s != nil {
		return decode(file(s), s.Size(), index, level, picsetgo.DecodeLimits{})
	}
	b, err := imagelimit.ReadInput(r)
	if err != nil {
		return nil, err
	}
	return decode(memory(b), int64(len(b)), index, level, picsetgo.DecodeLimits{})
}

func decode(r native.ReadFunc, size int64, index, level int, l picsetgo.DecodeLimits) (*picsetgo.Image, error) {
	d, err := directory(r, size)
	if err != nil {
		return nil, err
	}
	t, err := d.ReadTexture(r, index)
	if err != nil {
		return nil, err
	}
	return render(r, t, level, l)
}

func render(r native.ReadFunc, t native.Texture, level int, l picsetgo.DecodeLimits) (*picsetgo.Image, error) {
	s, err := t.Level(level)
	if err != nil {
		return nil, err
	}
	if err := l.CheckRaster(s.Width, s.Height, 4); err != nil {
		return nil, err
	}
	img, err := pixels(r, t, s)
	if err != nil {
		return nil, err
	}
	return &picsetgo.Image{Image: img, Format: "gxt", Meta: fields(t, s, level)}, nil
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
	read := memory(b)
	d, err := native.Open(read)
	if err != nil {
		return image.Config{}, err
	}
	t, err := d.ReadTexture(read, 0)
	if err != nil {
		return image.Config{}, err
	}
	if _, err = t.Level(0); err != nil {
		return image.Config{}, err
	}
	return image.Config{Width: t.Width, Height: t.Height, ColorModel: color.NRGBAModel}, nil
}

func (Decoder) CollectionEntries(data []byte) ([]picsetgo.CollectionEntry, error) {
	r := memory(data)
	d, err := directory(r, int64(len(data)))
	if err != nil {
		return nil, err
	}
	if d.Count > picsetgo.MaxCollectionEntries {
		return nil, picsetgo.ErrDecodeLimit
	}
	var entries []picsetgo.CollectionEntry
	for i := range d.Count {
		t, err := d.ReadTexture(r, i)
		if err != nil {
			return nil, err
		}
		if t.Levels > picsetgo.MaxCollectionEntries-len(entries) {
			return nil, picsetgo.ErrDecodeLimit
		}
		for level := range t.Levels {
			info := picsetgo.EntryInfo{
				Kind: picsetgo.EntryTexture, SourceIndex: i, Level: level,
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

func fields(t native.Texture, s native.Surface, level int) map[string]any {
	m := map[string]any{
		"version": uint32(native.Version), "textureIndex": t.Index, "textureCount": t.Count,
		"textureType": t.Layout, "flags": t.Flags, "formatID": t.ID, "pixelFormat": t.Name,
		"bitCount": t.Bits, "byteOrder": "little", "swizzle": t.Channels, "layout": t.LayoutName(),
		"width": s.Width, "height": s.Height, "baseWidth": t.Width, "baseHeight": t.Height,
		"mipmapCount": t.Levels, "mipmapLevel": level,
	}
	if t.Colors != 0 {
		m["paletteIndex"], m["paletteCount"] = t.PaletteIndex, t.PaletteCount
		m["paletteEntries"], m["paletteFormat"] = uint32(t.Colors)*t.PaletteCount, t.Channels+"8888"
	}
	return m
}
