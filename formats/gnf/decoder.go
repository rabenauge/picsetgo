// Package gnf reads and writes PlayStation 4 GNF texture containers.
package gnf

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"io"

	"github.com/rabenauge/picsetgo"
	native "github.com/rabenauge/picsetgo/internal/gnf"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

type Decoder struct{}

func init() { picsetgo.Register(Decoder{}) }

func (Decoder) Format() string { return "gnf" }

func (Decoder) FormatInfo() picsetgo.FormatInfo {
	return picsetgo.FormatInfo{
		Format: "gnf", Description: "PlayStation 4 GNF textures",
		Extensions: []string{".gnf"}, MimeTypes: []string{"image/x-gnf"},
	}
}

func (Decoder) DecoderFeatures() picsetgo.DecoderFeatures {
	return picsetgo.DecoderFeatures{
		MaxBitDepth: 16, SupportsTransparency: new(true),
		SupportsAnimation: new(false), SupportsHDR: new(true),
		SupportsMipmaps: new(true), SupportsMultipleImages: new(true),
		SupportsEmbeddedPreview: new(false),
	}
}

func (d Decoder) Match(b []byte) bool { return d.MatchSignature(b) }

func (Decoder) MatchSignature(b []byte) bool { return bytes.HasPrefix(b, []byte("GNF ")) }

func (d Decoder) MatchReaderAtPrefix(b []byte) bool { return d.MatchSignature(b) }

type archive struct {
	*native.Directory
	r io.ReaderAt
}

func openAt(r io.ReaderAt, size int64) (archive, error) {
	if size > imagelimit.MaxBytes {
		return archive{}, imagelimit.ErrInputTooLarge
	}
	d, err := native.Open(func(off int64, n int) ([]byte, error) {
		b := make([]byte, n)
		_, err := r.ReadAt(b, off)
		return b, err
	})
	if err == nil && d.Size > size {
		err = io.ErrUnexpectedEOF
	}
	return archive{d, r}, err
}

func open(r io.Reader) (archive, error) {
	section, err := imagelimit.InputSection(r)
	if err != nil {
		return archive{}, err
	}
	if section != nil {
		return openAt(section, section.Size())
	}
	data, err := imagelimit.ReadInput(r)
	if err != nil {
		return archive{}, err
	}
	return openAt(bytes.NewReader(data), int64(len(data)))
}

func (d Decoder) Decode(data []byte) (*picsetgo.Image, error) {
	return d.DecodeLimited(data, picsetgo.DecodeLimits{})
}

func (Decoder) DecodeLimited(data []byte, l picsetgo.DecodeLimits) (*picsetgo.Image, error) {
	a, err := openAt(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, err
	}
	return a.decode(0, 0, 0, l)
}

func (d Decoder) DecodeReaderAt(r io.ReaderAt, size int64) (*picsetgo.Image, bool, error) {
	var sig [4]byte
	if _, err := r.ReadAt(sig[:], 0); err != nil || !d.MatchSignature(sig[:]) {
		return nil, false, nil
	}
	a, err := openAt(r, size)
	if err != nil {
		return nil, true, err
	}
	img, err := a.decode(0, 0, 0, picsetgo.DecodeLimits{})
	return img, true, err
}

// Decode reads the base level of the first texture and face.
func Decode(r io.Reader) (image.Image, error) {
	v, err := DecodeTexture(r, 0, 0)
	if err != nil {
		return nil, err
	}
	return v.Image, nil
}

// DecodeTexture reads a zero-based texture and mip level from its first face.
func DecodeTexture(r io.Reader, index, level int) (*picsetgo.Image, error) {
	return DecodeFace(r, index, 0, level)
}

// DecodeFace reads a single 2D image or cube face. Seekable inputs only need
// the directory, the selected descriptor and the requested level's pixels.
func DecodeFace(r io.Reader, index, face, level int) (*picsetgo.Image, error) {
	a, err := open(r)
	if err != nil {
		return nil, err
	}
	return a.decode(index, face, level, picsetgo.DecodeLimits{})
}

func (Decoder) ImageConfig(b []byte) (image.Config, error) { return DecodeConfig(bytes.NewReader(b)) }

// DecodeConfig reads the base image geometry and color model.
func DecodeConfig(r io.Reader) (image.Config, error) {
	a, err := open(r)
	if err != nil {
		return image.Config{}, err
	}
	t, err := a.Texture(0)
	if err != nil {
		return image.Config{}, err
	}
	f := t.Format()
	_, _, err = layout(t, f)
	if err != nil {
		return image.Config{}, err
	}
	model := color.NRGBAModel
	if f.HDR {
		model = color.NRGBA64Model
	}
	return image.Config{Width: t.Width, Height: t.Height, ColorModel: model}, nil
}

func (a archive) decode(index, face, level int, l picsetgo.DecodeLimits) (*picsetgo.Image, error) {
	t, err := a.Texture(index)
	if err != nil {
		return nil, err
	}
	if face < 0 || face >= t.Faces || level < 0 || level >= t.Levels {
		return nil, fmt.Errorf("GNF face %d or mip level %d out of range", face, level)
	}
	f := t.Format()
	levels, size, err := layout(t, f)
	if err != nil {
		return nil, err
	}
	if size > t.Size {
		return nil, errors.New("GNF surfaces exceed texture size")
	}
	s := levels[level]
	bpp := 4
	if f.HDR {
		bpp = 6
	}
	if err = l.CheckRaster(s.width, s.height, bpp); err != nil {
		return nil, err
	}
	s.start += int64(face) * s.size
	out, err := pixels(a.r, s, t, f)
	if err != nil {
		return nil, err
	}
	meta := map[string]any{
		"width": s.width, "height": s.height, "baseWidth": t.Width, "baseHeight": t.Height,
		"pixelFormat": f.Name, "sRGB": f.SRGB, "textureCount": a.Count, "textureIndex": index,
		"faceCount": t.Faces, "layer": face, "mipmapCount": t.Levels, "mipmapLevel": level,
		"swizzle": t.Swizzle, "byteOrder": "little", "formatID": t.ID, "numberFormat": t.Number,
		"tileMode": t.TileMode, "textureType": t.Type, "pitch": t.Pitch, "alignment": a.Alignment, "version": 2,
	}
	if f.Block == 1 {
		meta["bitCount"] = 8 * f.Bytes
	}
	return &picsetgo.Image{Image: out, Format: "gnf", Meta: meta}, nil
}

func (Decoder) CollectionEntries(data []byte) ([]picsetgo.CollectionEntry, error) {
	a, err := openAt(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, err
	}
	var entries []picsetgo.CollectionEntry

	for i := range a.Count {
		t, err := a.Texture(i)
		if err != nil {
			return nil, err
		}

		if t.Faces*t.Levels > picsetgo.MaxCollectionEntries-len(entries) {
			return nil, picsetgo.ErrDecodeLimit
		}
		for face := range t.Faces {
			for level := range t.Levels {
				info := picsetgo.EntryInfo{
					Kind: picsetgo.EntryTexture, SourceIndex: i,
					Width: max(1, t.Width>>level), Height: max(1, t.Height>>level),
					Level: level, Layer: face,
				}
				if level > 0 {
					info.Kind = picsetgo.EntryMipLevel
				}
				entries = append(entries, picsetgo.CollectionEntry{Info: info, Decode: func(l picsetgo.DecodeLimits) (*picsetgo.Image, error) {
					return a.decode(i, face, level, l)
				}})
			}
		}
	}
	return entries, nil
}
