package iff

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"io"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

type RGB8Decoder struct{}
type RGBNDecoder struct{}
type DEEPDecoder struct{}

func (RGB8Decoder) Format() string { return "rgb8" }

func (RGBNDecoder) Format() string { return "rgbn" }

func (DEEPDecoder) Format() string { return "deep" }

func (d RGB8Decoder) FormatInfo() picsetgo.FormatInfo {
	return picsetgo.FormatInfo{Format: d.Format(), Description: "Amiga IFF RGB8 24-bit image", Extensions: []string{".iff", ".rgb8"}}
}

func (d RGBNDecoder) FormatInfo() picsetgo.FormatInfo {
	return picsetgo.FormatInfo{Format: d.Format(), Description: "Amiga IFF RGBN 12-bit image", Extensions: []string{".iff", ".rgbn"}}
}

func (d DEEPDecoder) FormatInfo() picsetgo.FormatInfo {
	return picsetgo.FormatInfo{Format: d.Format(), Description: "Amiga IFF DEEP chunky pixel image", Extensions: []string{".iff", ".deep"}}
}

func directFeatures(depth int) picsetgo.DecoderFeatures {
	f := Decoder{}.DecoderFeatures()
	f.MaxBitDepth = depth
	f.SupportsAnimation = new(false)
	return f
}

func (RGB8Decoder) DecoderFeatures() picsetgo.DecoderFeatures { return directFeatures(8) }

func (RGBNDecoder) DecoderFeatures() picsetgo.DecoderFeatures { return directFeatures(4) }

func (DEEPDecoder) DecoderFeatures() picsetgo.DecoderFeatures { return directFeatures(16) }

func (RGB8Decoder) Match(b []byte) bool { return matchFormType(b, "RGB8") }

func (RGBNDecoder) Match(b []byte) bool { return matchFormType(b, "RGBN") }

func (DEEPDecoder) Match(b []byte) bool { return matchFormType(b, "DEEP") }

func (d RGB8Decoder) MatchSignature(b []byte) bool { return d.Match(b) }

func (d RGBNDecoder) MatchSignature(b []byte) bool { return d.Match(b) }

func (d DEEPDecoder) MatchSignature(b []byte) bool { return d.Match(b) }

func (RGB8Decoder) ImageConfig(b []byte) (image.Config, error) {
	return DecodeConfig(bytes.NewReader(b))
}

func (RGBNDecoder) ImageConfig(b []byte) (image.Config, error) {
	return DecodeConfig(bytes.NewReader(b))
}

func (DEEPDecoder) ImageConfig(b []byte) (image.Config, error) {
	return DecodeConfig(bytes.NewReader(b))
}

func (d RGB8Decoder) Decode(b []byte) (*picsetgo.Image, error) { return decodeDirect(b, d) }

func (d RGBNDecoder) Decode(b []byte) (*picsetgo.Image, error) { return decodeDirect(b, d) }

func (d DEEPDecoder) Decode(b []byte) (*picsetgo.Image, error) { return decodeDirect(b, d) }

func isDirect(kind string) bool { return kind == "RGB8" || kind == "RGBN" || kind == "DEEP" }

func (p *parsed) directConfig() (image.Config, error) {
	if p.formType == "DEEP" {
		return deepConfig(p.deep)
	}
	w, h := int(p.head.W), int(p.head.H)
	if err := imagelimit.Dimensions(w, h); err != nil {
		return image.Config{}, err
	}
	planes := byte(25)
	if p.formType == "RGBN" {
		planes = 13
	}
	if p.head.NPlanes != planes || p.head.Compression != 4 {
		return image.Config{}, fmt.Errorf("unsupported %s depth %d or compression %d", p.formType, p.head.NPlanes, p.head.Compression)
	}
	return image.Config{Width: w, Height: h, ColorModel: color.NRGBAModel}, nil
}

func decodeDirect(data []byte, d picsetgo.Decoder) (*picsetgo.Image, error) {
	if !d.Match(data) {
		return nil, fmt.Errorf("not an IFF %s FORM", d.Format())
	}
	p, err := parse(data)
	if err != nil {
		return nil, err
	}
	cfg, err := p.directConfig()
	if err != nil {
		return nil, err
	}
	meta := map[string]any{"width": cfg.Width, "height": cfg.Height, "mode": d.Format()}
	var out image.Image
	if h := p.deep; h != nil {
		p.head.XAspect, p.head.YAspect = h.XAspect, h.YAspect
		meta["compression"], meta["pixelElements"] = h.Compression, h.Elements
		meta["pageWidth"], meta["pageHeight"], meta["x"], meta["y"] = h.PageWidth, h.PageHeight, h.X, h.Y
		out, err = renderDeep(h, cfg, p.body)
	} else {
		meta["compression"], meta["planes"], meta["camg"] = int(p.head.Compression), int(p.head.NPlanes), p.camg
		out, err = renderImpulse(cfg, p.body, p.formType == "RGBN")
	}
	if err != nil {
		return nil, err
	}
	p.addBitmapMetadata(meta)
	return &picsetgo.Image{Image: out, Format: d.Format(), Meta: meta, Warnings: p.warnings}, nil
}

// RGBN and RGB8 runs can span scanlines. Preserve the underlying color
// of a pixel marked for genlock by using straight alpha.
func renderImpulse(cfg image.Config, src []byte, nibbles bool) (image.Image, error) {
	// Even an extended run covers at most 65535 pixels. Reject tiny
	// payloads claiming a huge bitmap before allocating the raster.
	if len(src)/2 < (cfg.Width*cfg.Height+65534)/65535 {
		return nil, io.ErrUnexpectedEOF
	}
	img := image.NewNRGBA(image.Rect(0, 0, cfg.Width, cfg.Height))
	dst := img.Pix
	for len(dst) > 0 {
		var r, g, b, lock, count byte
		if nibbles {
			if len(src) < 2 {
				return nil, io.ErrUnexpectedEOF
			}
			r, g, b = (src[0]>>4)*17, (src[0]&15)*17, (src[1]>>4)*17
			lock, count = src[1]&8, src[1]&7
			src = src[2:]
		} else {
			if len(src) < 4 {
				return nil, io.ErrUnexpectedEOF
			}
			r, g, b, lock, count = src[0], src[1], src[2], src[3]&128, src[3]&127
			src = src[4:]
		}
		n := int(count)
		if n == 0 {
			if len(src) < 1 {
				return nil, io.ErrUnexpectedEOF
			}
			n, src = int(src[0]), src[1:]
			if n == 0 {
				if len(src) < 2 {
					return nil, io.ErrUnexpectedEOF
				}
				n, src = int(binary.BigEndian.Uint16(src)), src[2:]
			}
		}
		if n == 0 || n > len(dst)/4 {
			return nil, errors.New("invalid IFF RGB run length")
		}
		a := byte(255)
		if lock != 0 {
			a = 0
		}
		for range n {
			dst[0], dst[1], dst[2], dst[3] = r, g, b, a
			dst = dst[4:]
		}
	}
	return img, nil
}
