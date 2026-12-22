// Package sunras decodes Sun rasterfiles.
package sunras

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"io"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/bitplane"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/imagereader"
	"github.com/rabenauge/picsetgo/internal/rasterconvert"
)

// Magic identifies a Sun rasterfile.
const Magic = "\x59\xa6\x6a\x95"
const headerSize = 32

// Decoder identifies and reads Sun Raster image files.
type Decoder struct{}

func init() { picsetgo.Register(Decoder{}) }

func (Decoder) Format() string { return "sunras" }

func (Decoder) DecoderFeatures() picsetgo.DecoderFeatures {
	return picsetgo.DecoderFeatures{
		MaxBitDepth: 8, SupportsTransparency: new(false),
		SupportsAnimation: new(false), SupportsHDR: new(false),
		SupportsMipmaps: new(false), SupportsMultipleImages: new(false),
		SupportsEmbeddedPreview: new(false),
	}
}

func (d Decoder) FormatInfo() picsetgo.FormatInfo {
	return picsetgo.FormatInfo{
		Format:      d.Format(),
		Description: "Sun Raster image",
		Extensions:  []string{".ras", ".sun", ".sunras"},
		MimeTypes:   []string{"image/x-sun-raster"},
	}
}

func (d Decoder) Match(data []byte) bool        { return d.MatchSignature(data) }
func (Decoder) MatchSignature(data []byte) bool { return bytes.HasPrefix(data, []byte(Magic)) }

// Decode reads a Sun rasterfile with its optional palette.
func Decode(r io.Reader) (image.Image, error) { return imagereader.Decode(r, Decoder{}) }

// DecodeConfig reads the header and optional palette without consuming pixel data.
func DecodeConfig(r io.Reader) (image.Config, error) {
	data, err := imagereader.Header(r, headerSize)
	if err != nil {
		return image.Config{}, err
	}
	h, err := parseHeader(data)
	if err != nil {
		return image.Config{}, err
	}
	m, err := imagereader.Header(r, h.mapBytes)
	if err != nil {
		return image.Config{}, err
	}
	var model color.Model = color.GrayModel
	if h.mapBytes > 0 {
		model = readPalette(m)
	} else if h.depth >= 24 {
		model = color.RGBAModel
	}
	return image.Config{Width: h.width, Height: h.height, ColorModel: model}, nil
}

type fileHeader struct {
	width, height, depth, kind, stride, mapBytes, rasterBytes int
	length                                                    uint32
}

func parseHeader(data []byte) (fileHeader, error) {
	if len(data) < headerSize {
		return fileHeader{}, io.ErrUnexpectedEOF
	}
	if !(Decoder{}).MatchSignature(data) {
		return fileHeader{}, errors.New("invalid Sun rasterfile signature")
	}
	u32 := binary.BigEndian.Uint32
	h := fileHeader{
		width: int(u32(data[4:])), height: int(u32(data[8:])), depth: int(u32(data[12:])),
		length: u32(data[16:]), kind: int(u32(data[20:])), mapBytes: int(u32(data[28:])),
	}
	if err := imagelimit.Dimensions(h.width, h.height); err != nil {
		return h, err
	}
	if h.kind < 0 || h.kind > 3 {
		return h, fmt.Errorf("sunras: unsupported raster type %d", h.kind)
	}
	switch h.depth {
	case 1, 4, 8, 24, 32:
	default:
		return h, fmt.Errorf("sunras: unsupported depth %d", h.depth)
	}
	mapType := u32(data[24:])
	switch mapType {
	case 0:
		if h.mapBytes != 0 {
			return h, errors.New("sunras: unexpected colormap data")
		}
	case 1:
		if h.mapBytes < 0 || h.mapBytes%3 != 0 || h.mapBytes > 768 || h.mapBytes != 0 && (h.depth > 8 || h.mapBytes/3 > 1<<h.depth) {
			return h, errors.New("sunras: invalid or unsupported RGB colormap")
		}
	default:
		return h, fmt.Errorf("sunras: unsupported colormap type %d", mapType)
	}
	// Width is already pixel-limited. Its bit count can still exceed a 32-bit int.
	bits := int64(h.width) * int64(h.depth)
	h.stride = int((bits+15)/16) * 2
	var err error
	h.rasterBytes, err = imagelimit.Bytes(h.height, h.stride)
	if err != nil {
		return h, err
	}
	if h.kind != 2 && h.length != 0 {
		// ImageMagick writers can omit the word-alignment padding from ras_length.
		packed := uint32((bits+7)/8) * uint32(h.height)
		if h.length != uint32(h.rasterBytes) && h.length != packed {
			return h, errors.New("sunras: invalid raster length")
		}
	}
	return h, nil
}

func readPalette(data []byte) color.Palette {
	n := len(data) / 3
	p := make(color.Palette, n)
	for i := range p {
		p[i] = color.RGBA{R: data[i], G: data[n+i], B: data[2*n+i], A: 255}
	}
	return p
}

func (d Decoder) Decode(data []byte) (*picsetgo.Image, error) {
	if len(data) > imagelimit.MaxBytes {
		return nil, imagelimit.ErrInputTooLarge
	}
	h, err := parseHeader(data)
	if err != nil {
		return nil, err
	}
	start := headerSize + h.mapBytes
	if start > len(data) {
		return nil, io.ErrUnexpectedEOF
	}
	p := readPalette(data[headerSize:start])
	payload := data[start:]
	if h.kind == 2 {
		if h.length != 0 {
			if uint64(h.length) > uint64(len(payload)) {
				return nil, io.ErrUnexpectedEOF
			}
			payload = payload[:h.length]
		}
		if len(payload) < (h.rasterBytes+255)/256 {
			return nil, io.ErrUnexpectedEOF
		}
	} else if len(payload) < h.rasterBytes {
		return nil, io.ErrUnexpectedEOF
	}
	img, err := h.decodeRaster(payload, p)
	if err != nil {
		return nil, err
	}
	return &picsetgo.Image{Image: img, Format: d.Format(), Meta: map[string]any{
		"width": h.width, "height": h.height, "depth": h.depth, "rasterType": h.kind, "colorCount": len(p),
	}}, nil
}

func (h fileHeader) decodeRaster(data []byte, p color.Palette) (image.Image, error) {
	rect := image.Rect(0, 0, h.width, h.height)
	var img image.Image
	var pixels []byte
	switch {
	case len(p) > 0:
		dst := image.NewPaletted(rect, p)
		img, pixels = dst, dst.Pix
	case h.depth <= 8:
		dst := image.NewGray(rect)
		img, pixels = dst, dst.Pix
	default:
		dst := image.NewRGBA(rect)
		img, pixels = dst, dst.Pix
	}
	cursor := rleCursor{data: data}
	var row []byte
	if h.kind == 2 {
		row = make([]byte, h.stride)
	}
	for y := range h.height {
		if h.kind == 2 {
			if err := cursor.readRow(row); err != nil {
				return nil, err
			}
		} else {
			row = data[y*h.stride : (y+1)*h.stride]
		}
		if h.depth <= 8 {
			dst := pixels[y*h.width : (y+1)*h.width]
			switch h.depth {
			case 1:
				if len(p) == 0 {
					bitplane.DecodeMonoRow(dst, row, 255, 0)
				} else {
					bitplane.DecodeMonoRow(dst, row, 0, 1)
				}
			case 4:
				scale := byte(1)
				if len(p) == 0 {
					scale = 17
				}
				for i, pair := range row[:len(dst)/2] {
					dst[2*i], dst[2*i+1] = (pair>>4)*scale, (pair&15)*scale
				}
				if len(dst)%2 != 0 {
					dst[len(dst)-1] = (row[len(dst)/2] >> 4) * scale
				}
			case 8:
				copy(dst, row)
			}
			if len(p) > 0 && len(p) < 1<<h.depth {
				for _, v := range dst {
					if int(v) >= len(p) {
						return nil, fmt.Errorf("sunras: palette index %d outside %d colors", v, len(p))
					}
				}
			}
		} else {
			dst := pixels[4*y*h.width : 4*(y+1)*h.width]
			step := h.depth / 8
			// At depth 32 the unused byte precedes the three color channels.
			red, blue := step-3, step-1
			if h.kind != 3 {
				red, blue = blue, red
			}
			rasterconvert.OpaqueRGBRow(dst, row, step, red, step-2, blue)
		}
	}
	if h.kind == 2 && (cursor.remaining != 0 || h.length != 0 && len(cursor.data) != 0) {
		return nil, errors.New("sunras: RLE data exceeds raster size")
	}
	return img, nil
}

// Runs apply to the byte stream including row padding and may cross scanlines.
type rleCursor struct {
	data      []byte
	remaining int
	value     byte
}

func (c *rleCursor) readRow(dst []byte) error {
	for len(dst) > 0 {
		if c.remaining > 0 {
			n := min(c.remaining, len(dst))
			for i := range n {
				dst[i] = c.value
			}
			c.remaining -= n
			dst = dst[n:]
			continue
		}
		if len(c.data) == 0 {
			return io.ErrUnexpectedEOF
		}
		if c.data[0] != 0x80 {
			n := min(len(dst), len(c.data))
			if i := bytes.IndexByte(c.data[:n], 0x80); i >= 0 {
				n = i
			}
			copy(dst, c.data[:n])
			dst = dst[n:]
			c.data = c.data[n:]
			continue
		}
		if len(c.data) < 2 {
			return io.ErrUnexpectedEOF
		}
		count := int(c.data[1])
		c.data = c.data[2:]
		if count == 0 {
			dst[0] = 0x80
			dst = dst[1:]
			continue
		}
		if len(c.data) == 0 {
			return io.ErrUnexpectedEOF
		}
		c.remaining = count + 1
		c.value = c.data[0]
		c.data = c.data[1:]
	}
	return nil
}

func (Decoder) ImageConfig(data []byte) (image.Config, error) {
	return DecodeConfig(bytes.NewReader(data))
}
