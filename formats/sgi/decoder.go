// Package sgi decodes Silicon Graphics RGB images.
package sgi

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
	"github.com/rabenauge/picsetgo/internal/imagereader"
)

// Magic identifies SGI image files.
const Magic = "\x01\xda"
const headerSize = 512

// Decoder identifies and reads Silicon Graphics RGB image files.
type Decoder struct{}

func init() { picsetgo.Register(Decoder{}) }

func (Decoder) Format() string { return "sgi" }

func (Decoder) DecoderFeatures() picsetgo.DecoderFeatures {
	return picsetgo.DecoderFeatures{
		MaxBitDepth: 16, SupportsTransparency: new(true),
		SupportsAnimation: new(false), SupportsHDR: new(false),
		SupportsMipmaps: new(false), SupportsMultipleImages: new(false),
		SupportsEmbeddedPreview: new(false),
	}
}

func (d Decoder) FormatInfo() picsetgo.FormatInfo {
	return picsetgo.FormatInfo{
		Format:      d.Format(),
		Description: "Silicon Graphics RGB image",
		Extensions:  []string{".sgi", ".rgb", ".rgba", ".bw"},
		MimeTypes:   []string{"image/sgi", "image/x-sgi"},
	}
}

func (d Decoder) Match(data []byte) bool        { return d.MatchSignature(data) }
func (Decoder) MatchSignature(data []byte) bool { return bytes.HasPrefix(data, []byte(Magic)) }

// Decode reads an SGI image, preserving 16-bit samples and straight alpha.
func Decode(r io.Reader) (image.Image, error) { return imagereader.Decode(r, Decoder{}) }

// DecodeConfig reads the fixed header and leaves the raster and row tables unread.
func DecodeConfig(r io.Reader) (image.Config, error) {
	data, err := imagereader.Header(r, headerSize)
	if err != nil {
		return image.Config{}, err
	}
	h, err := parseHeader(data)
	if err != nil {
		return image.Config{}, err
	}
	var model color.Model
	switch {
	case h.channels == 1 && h.bpc == 1:
		model = color.GrayModel
	case h.channels == 1:
		model = color.Gray16Model
	case h.bpc == 1:
		model = color.NRGBAModel
	default:
		model = color.NRGBA64Model
	}
	return image.Config{Width: h.width, Height: h.height, ColorModel: model}, nil
}

type fileHeader struct{ storage, bpc, width, height, channels int }

func parseHeader(data []byte) (fileHeader, error) {
	if len(data) < headerSize {
		return fileHeader{}, io.ErrUnexpectedEOF
	}
	if !(Decoder{}).MatchSignature(data) {
		return fileHeader{}, errors.New("invalid SGI signature")
	}
	u16 := binary.BigEndian.Uint16
	h := fileHeader{
		storage: int(data[2]), bpc: int(data[3]), width: int(u16(data[6:])),
		height: int(u16(data[8:])), channels: int(u16(data[10:])),
	}
	if h.storage > 1 || h.bpc < 1 || h.bpc > 2 {
		return h, fmt.Errorf("sgi: unsupported storage %d or bytes per channel %d", h.storage, h.bpc)
	}
	dim := u16(data[4:])
	if dim < 1 || dim > 3 || dim == 1 && h.height != 1 || dim < 3 && h.channels != 1 {
		return h, fmt.Errorf("sgi: invalid dimension %d for %dx%dx%d", dim, h.width, h.height, h.channels)
	}
	if h.channels < 1 || h.channels > 4 {
		return h, fmt.Errorf("sgi: unsupported channel count %d", h.channels)
	}
	if cmap := binary.BigEndian.Uint32(data[104:]); cmap != 0 {
		return h, fmt.Errorf("sgi: unsupported colormap mode %d", cmap)
	}
	if err := imagelimit.Dimensions(h.width, h.height); err != nil {
		return h, err
	}
	outChannels := 4
	if h.channels == 1 {
		outChannels = 1
	}
	_, err := imagelimit.Bytes(h.width, h.height, outChannels, h.bpc)
	return h, err
}

func (d Decoder) Decode(data []byte) (*picsetgo.Image, error) {
	if len(data) > imagelimit.MaxBytes {
		return nil, imagelimit.ErrInputTooLarge
	}
	h, err := parseHeader(data)
	if err != nil {
		return nil, err
	}
	rows := h.height * h.channels
	rowBytes := h.width * h.bpc
	tableEnd := headerSize + 8*rows
	if h.storage == 0 {
		if len(data)-headerSize < rows*rowBytes {
			return nil, io.ErrUnexpectedEOF
		}
	} else {
		if tableEnd > len(data) {
			return nil, errors.New("sgi: truncated RLE row tables")
		}
		// Each run covers at most 127 samples and needs a control and a value.
		minRowSize := uint64((2*((h.width+126)/127) + 1) * h.bpc)
		for i := range rows {
			offset, length := rowLocation(data, rows, i)
			if offset < uint64(tableEnd) || length < minRowSize || length%uint64(h.bpc) != 0 || offset+length > uint64(len(data)) {
				return nil, fmt.Errorf("sgi: invalid RLE extent for row %d", i)
			}
		}
	}

	img, pix := h.newRaster()
	var scratch []byte
	if h.storage != 0 {
		scratch = make([]byte, rowBytes)
	}
	for i := range rows {
		var row []byte
		if h.storage == 0 {
			start := headerSize + i*rowBytes
			row = data[start : start+rowBytes]
		} else {
			off, n := rowLocation(data, rows, i)
			if err := expandRow(scratch, data[off:off+n], h.bpc); err != nil {
				return nil, fmt.Errorf("sgi: RLE row %d: %w", i, err)
			}
			row = scratch
		}
		h.writeRow(pix, h.height-1-i%h.height, i/h.height, row)
	}
	compression := "verbatim"
	if h.storage == 1 {
		compression = "RLE"
	}
	return &picsetgo.Image{Image: img, Format: d.Format(), Meta: map[string]any{
		"width": h.width, "height": h.height, "channels": h.channels, "bitsPerChannel": h.bpc * 8, "compression": compression,
	}}, nil
}

func rowLocation(data []byte, rows, i int) (uint64, uint64) {
	off := binary.BigEndian.Uint32(data[headerSize+4*i:])
	n := binary.BigEndian.Uint32(data[headerSize+4*(rows+i):])
	return uint64(off), uint64(n)
}

func (h fileHeader) newRaster() (image.Image, []byte) {
	r := image.Rect(0, 0, h.width, h.height)
	switch {
	case h.channels == 1 && h.bpc == 1:
		img := image.NewGray(r)
		return img, img.Pix
	case h.channels == 1:
		img := image.NewGray16(r)
		return img, img.Pix
	case h.bpc == 1:
		img := image.NewNRGBA(r)
		return img, img.Pix
	default:
		img := image.NewNRGBA64(r)
		return img, img.Pix
	}
}

func (h fileHeader) writeRow(pix []byte, y, channel int, row []byte) {
	if h.channels == 1 {
		copy(pix[y*len(row):], row)
		return
	}
	// SGI and Go store 16-bit samples in big-endian byte order.
	stride := h.width * 4 * h.bpc
	dst := pix[y*stride : (y+1)*stride]
	first, last := channel, channel
	if h.channels == 2 {
		if channel == 0 {
			last = 2 // Grayscale supplies all three color components.
		} else {
			first, last = 3, 3
		}
	}
	for c := first; c <= last; c++ {
		if h.bpc == 1 {
			for x, v := range row {
				dst[4*x+c] = v
			}
		} else {
			for i := 0; i < len(row); i += 2 {
				offset := 4*i + 2*c
				copy(dst[offset:offset+2], row[i:i+2])
			}
		}
	}
	if h.channels == 3 && channel == 0 {
		for i := 3 * h.bpc; i < len(dst); i += 4 * h.bpc {
			for j := range h.bpc {
				dst[i+j] = 255
			}
		}
	}
}

func expandRow(dst, src []byte, bpc int) error {
	for len(src) >= bpc {
		control := src[bpc-1]
		src = src[bpc:]
		n := int(control&127) * bpc
		if n == 0 {
			if len(dst) != 0 {
				return errors.New("short scanline")
			}
			return nil
		}
		if n > len(dst) {
			return errors.New("run exceeds scanline width")
		}
		if control&128 != 0 {
			if n > len(src) {
				return io.ErrUnexpectedEOF
			}
			copy(dst[:n], src[:n])
			src = src[n:]
		} else {
			if len(src) < bpc {
				return io.ErrUnexpectedEOF
			}
			run := dst[:n]
			copy(run, src[:bpc])
			for filled := bpc; filled < len(run); {
				filled += copy(run[filled:], run[:filled])
			}
			src = src[bpc:]
		}
		dst = dst[n:]
	}
	return errors.New("missing scanline terminator")
}

func (Decoder) ImageConfig(data []byte) (image.Config, error) {
	return DecodeConfig(bytes.NewReader(data))
}
