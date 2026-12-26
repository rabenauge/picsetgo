// Package nindecode provides common decoder operations for Nintendo textures.
package nindecode

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"io"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/gxtexture"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/nintex"
)

type source struct {
	key      string
	r        io.ReaderAt
	data     []byte
	textures []nintex.Texture
}

func fromBytes(key string, b []byte) (source, error) {
	ts, err := nintex.Open(key, bytes.NewReader(b))
	return source{key: key, data: b, textures: ts}, err
}

func (s source) read(off int64, n int) ([]byte, error) {
	if s.data != nil {
		return s.data[off : off+int64(n)], nil
	}
	b := make([]byte, n)
	_, err := s.r.ReadAt(b, off)
	return b, err
}

func Decode(key string, b []byte, l picsetgo.DecodeLimits) (*picsetgo.Image, error) {
	s, err := fromBytes(key, b)
	if err != nil {
		return nil, err
	}
	return s.decode(0, 0, l)
}

func DecodeTexture(key string, r io.Reader, index, level int) (*picsetgo.Image, error) {
	section, err := imagelimit.InputSection(r)
	if err != nil {
		return nil, err
	}
	var s source
	if section != nil {
		s.key, s.r = key, section
		s.textures, err = nintex.Open(key, section)
	} else {
		b, e := imagelimit.ReadInput(r)
		if e != nil {
			return nil, e
		}
		s, err = fromBytes(key, b)
	}
	if err != nil {
		return nil, err
	}
	return s.decode(index, level, picsetgo.DecodeLimits{})
}

func Config(key string, r io.Reader) (image.Config, error) {
	t, err := nintex.First(key, r)
	if err != nil {
		return image.Config{}, err
	}
	if _, _, err = layout(key, t, 0); err != nil {
		return image.Config{}, err
	}
	model := color.NRGBAModel
	if t.Format.HDR || t.Format.Name == "RGB10A2" {
		model = color.NRGBA64Model
	}
	return image.Config{Width: t.Width, Height: t.Height, ColorModel: model}, nil
}

func (s source) decode(index, level int, l picsetgo.DecodeLimits) (*picsetgo.Image, error) {
	if index < 0 || index >= len(s.textures) {
		return nil, fmt.Errorf("%s texture index %d out of range", s.key, index)
	}
	t := s.textures[index]
	if level < 0 || level >= len(t.Levels) {
		return nil, fmt.Errorf("%s mip level %d out of range", s.key, level)
	}
	w, h := t.Dimensions(level)
	bpp := 4
	if t.Format.HDR {
		bpp = 6
	} else if t.Format.Name == "RGB10A2" {
		bpp = 8
	}
	if err := l.CheckRaster(w, h, bpp); err != nil {
		return nil, err
	}
	offset, n, err := layout(s.key, t, level)
	if err != nil {
		return nil, err
	}
	b, err := s.read(t.Levels[level].Start, n)
	if err != nil {
		return nil, err
	}
	fields := map[string]any{
		"width": w, "height": h, "baseWidth": t.Width, "baseHeight": t.Height,
		"textureCount": len(s.textures), "textureIndex": index, "mipmapCount": len(t.Levels), "mipmapLevel": level,
		"formatID": t.ID,
	}
	var img image.Image
	if s.key == "txtr" {
		fields["pixelFormat"] = t.GX.String()
		var palette []color.NRGBA
		if t.Entries != 0 {
			raw, e := s.read(20, 2*t.Entries)
			if e != nil {
				return nil, e
			}
			palette, err = gxtexture.DecodePalette(t.Palette, raw)
			if err != nil {
				return nil, err
			}
			fields["paletteFormat"], fields["paletteEntries"] = t.Palette.String(), t.Entries
		}
		img, err = gxtexture.DecodePixels(t.GX, w, h, b, palette)
	} else {
		fields["pixelFormat"], fields["sRGB"], fields["swizzle"] = t.Format.Name, t.Format.SRGB, t.ChannelOrder()
		fields["byteOrder"] = t.ByteOrder()
		if t.Format.Width == 1 {
			fields["bitCount"] = t.Format.Bytes * 8
		}
		for k, v := range t.Flags(s.key, index) {
			fields[k] = v
		}
		img, err = Pixels(b, offset, t.Channels, t.Format, w, h)
	}
	if err != nil {
		return nil, err
	}
	return &picsetgo.Image{Image: img, Format: s.key, Meta: fields}, nil
}

func Entries(key string, b []byte) ([]picsetgo.CollectionEntry, error) {
	s, err := fromBytes(key, b)
	if err != nil {
		return nil, err
	}
	var entries []picsetgo.CollectionEntry
	for i, t := range s.textures {
		if len(t.Levels) > picsetgo.MaxCollectionEntries-len(entries) {
			return nil, picsetgo.ErrDecodeLimit
		}
		for level := range t.Levels {
			w, h := t.Dimensions(level)
			info := picsetgo.EntryInfo{Kind: picsetgo.EntryTexture, SourceIndex: i, Level: level, Width: w, Height: h}
			if level != 0 {
				info.Kind = picsetgo.EntryMipLevel
			}
			entries = append(entries, picsetgo.CollectionEntry{Info: info, Decode: func(l picsetgo.DecodeLimits) (*picsetgo.Image, error) {
				return s.decode(i, level, l)
			}})
		}
	}
	return entries, nil
}
