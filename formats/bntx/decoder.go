// Package bntx reads and writes Nintendo Switch BNTX texture containers.
package bntx

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"io"

	"github.com/rabenauge/picsetgo"
	native "github.com/rabenauge/picsetgo/internal/bntx"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/nindecode"
)

type Decoder struct{}

func init() { picsetgo.Register(Decoder{}) }

func (Decoder) Format() string { return "bntx" }

func (Decoder) FormatInfo() picsetgo.FormatInfo {
	return picsetgo.FormatInfo{
		Format: "bntx", Description: "Nintendo Switch BNTX textures",
		Extensions: []string{".bntx"}, MimeTypes: []string{"image/x-bntx"},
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

func (Decoder) MatchSignature(b []byte) bool { return bytes.HasPrefix(b, []byte("BNTX")) }

func (d Decoder) MatchReaderAtPrefix(b []byte) bool { return d.MatchSignature(b) }

type archive struct {
	*native.Directory
	read native.ReadFunc
}

func openAt(r io.ReaderAt, size int64, data []byte) (archive, error) {
	if size > imagelimit.MaxBytes {
		return archive{}, imagelimit.ErrInputTooLarge
	}
	read := func(off int64, n int) ([]byte, error) {
		if off < 0 || n < 0 || off > size-int64(n) {
			return nil, io.ErrUnexpectedEOF
		}
		if data != nil {
			return data[off : off+int64(n)], nil
		}
		b := make([]byte, n)
		_, err := r.ReadAt(b, off)
		return b, err
	}
	d, err := native.Open(read)
	return archive{d, read}, err
}

func open(r io.Reader) (archive, error) {
	section, err := imagelimit.InputSection(r)
	if err != nil {
		return archive{}, err
	}
	if section != nil {
		return openAt(section, section.Size(), nil)
	}
	data, err := imagelimit.ReadInput(r)
	if err != nil {
		return archive{}, err
	}
	return openAt(nil, int64(len(data)), data)
}

func (d Decoder) Decode(data []byte) (*picsetgo.Image, error) {
	return d.DecodeLimited(data, picsetgo.DecodeLimits{})
}

func (Decoder) DecodeLimited(data []byte, l picsetgo.DecodeLimits) (*picsetgo.Image, error) {
	a, err := openAt(nil, int64(len(data)), data)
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
	a, err := openAt(r, size, nil)
	if err != nil {
		return nil, true, err
	}
	img, err := a.decode(0, 0, 0, picsetgo.DecodeLimits{})
	return img, true, err
}

// Decode reads the base level of the first texture and layer.
func Decode(r io.Reader) (image.Image, error) {
	v, err := DecodeTexture(r, 0, 0)
	if err != nil {
		return nil, err
	}
	return v.Image, nil
}

// DecodeTexture reads a zero-based texture and mip level from its first layer.
func DecodeTexture(r io.Reader, index, level int) (*picsetgo.Image, error) {
	return DecodeLayer(r, index, 0, level)
}

// DecodeLayer reads a single layer or cube face. Seekable inputs only need
// the directory, the selected descriptor and the requested level's pixels.
func DecodeLayer(r io.Reader, index, layer, level int) (*picsetgo.Image, error) {
	a, err := open(r)
	if err != nil {
		return nil, err
	}
	return a.decode(index, layer, level, picsetgo.DecodeLimits{})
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
	f, err := format(t)
	if err != nil {
		return image.Config{}, err
	}
	model := color.NRGBAModel
	if f.HDR {
		model = color.NRGBA64Model
	}
	return image.Config{Width: t.Width, Height: t.Height, ColorModel: model}, nil
}

func format(t native.Texture) (native.Format, error) {
	f := native.PixelFormat(t.ID)
	switch {
	case f.Bytes == 0:
		return f, fmt.Errorf("unsupported BNTX pixel format %#x", t.ID)
	case t.Dimension > 2 || t.Depth != 1 || t.Type == 2 || t.Samples > 1:
		return f, errors.New("unsupported BNTX volume or multisample texture")
	case t.TileMode > 1 || t.TileMode == 0 && t.Layout&7 > 5:
		return f, errors.New("unsupported BNTX tile layout")
	case f.HDR && t.Channels[3] != 5 && t.Channels[3] != 1:
		return f, errors.New("unsupported BC6H alpha selector")
	}
	return f, nil
}

func (a archive) decode(index, layer, level int, l picsetgo.DecodeLimits) (*picsetgo.Image, error) {
	t, err := a.Texture(index)
	if err != nil {
		return nil, err
	}
	if layer < 0 || layer >= t.Layers || level < 0 || level >= len(t.Offsets) {
		return nil, fmt.Errorf("BNTX layer %d or mip level %d out of range", layer, level)
	}
	f, err := format(t)
	if err != nil {
		return nil, err
	}
	w, h := max(1, t.Width>>level), max(1, t.Height>>level)
	bpp := 4
	if f.HDR {
		bpp = 6
	}
	if err = l.CheckRaster(w, h, bpp); err != nil {
		return nil, err
	}
	start, end := t.Offsets[level], t.Offsets[0]+t.Stride
	if level+1 < len(t.Offsets) {
		end = t.Offsets[level+1]
	}
	layout, n, err := surfaceLayout(t, f, w, h, level, end-start)
	if err != nil {
		return nil, err
	}
	data, err := a.read(start+int64(layer)*t.Stride, n)
	if err != nil {
		return nil, err
	}
	out, err := nindecode.Pixels(data, layout.Offset, t.Channels, f, w, h)
	if err != nil {
		return nil, err
	}
	size, faces := t.Array()
	meta := map[string]any{
		"width": w, "height": h, "baseWidth": t.Width, "baseHeight": t.Height, "pixelFormat": f.Name, "sRGB": f.SRGB,
		"textureCount": a.Count, "textureIndex": index, "textureName": t.Name, "arraySize": size, "faceCount": faces, "layer": layer,
		"mipmapCount": len(t.Offsets), "mipmapLevel": level, "swizzle": t.Swizzle, "byteOrder": a.ByteOrder,
		"formatID": t.ID, "tileMode": t.TileMode, "layout": t.Layout, "textureType": t.Type, "flags": t.Flags, "alignment": t.Alignment, "version": a.Version,
	}
	if f.Width == 1 {
		meta["bitCount"] = 8 * f.Bytes
	}
	return &picsetgo.Image{Image: out, Format: "bntx", Meta: meta}, nil
}

func (Decoder) CollectionEntries(data []byte) ([]picsetgo.CollectionEntry, error) {
	a, err := openAt(nil, int64(len(data)), data)
	if err != nil {
		return nil, err
	}
	var entries []picsetgo.CollectionEntry
	nameBytes := 0
	for i := range a.Count {
		t, err := a.Texture(i)
		if err != nil {
			return nil, err
		}
		nameBytes += len(t.Name)
		if nameBytes > 16<<20 || t.Layers*len(t.Offsets) > picsetgo.MaxCollectionEntries-len(entries) {
			return nil, picsetgo.ErrDecodeLimit
		}
		for layer := range t.Layers {
			for level := range t.Offsets {
				info := picsetgo.EntryInfo{
					Kind: picsetgo.EntryTexture, SourceIndex: i, Name: t.Name,
					Width: max(1, t.Width>>level), Height: max(1, t.Height>>level),
					Level: level, Layer: layer,
				}
				if level > 0 {
					info.Kind = picsetgo.EntryMipLevel
				}
				entries = append(entries, picsetgo.CollectionEntry{Info: info, Decode: func(l picsetgo.DecodeLimits) (*picsetgo.Image, error) {
					return a.decode(i, layer, level, l)
				}})
			}
		}
	}
	return entries, nil
}
