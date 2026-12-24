package iff

import (
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"io"

	"github.com/rabenauge/picsetgo/internal/iffdata"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

func (p *parsed) deepChunk(id string, data []byte) error {
	if p.bitmapChunkID != "" {
		if id == "DBOD" && len(p.warnings) == 0 {
			p.warnings = append(p.warnings, "DEEP: only the first DBOD image was decoded")
		}
		return nil
	}
	if id == "DBOD" {
		p.body, p.bitmapChunkID = data, id
		return nil
	}
	return p.deep.Header(id, data)
}

func deepConfig(h *iffdata.Deep) (image.Config, error) {
	cfg := image.Config{Width: h.Width, Height: h.Height, ColorModel: color.NRGBAModel}
	if h.PageWidth == 0 || h.PageHeight == 0 {
		return image.Config{}, errors.New("missing or invalid DEEP DGBL")
	}
	if err := imagelimit.Dimensions(h.Width, h.Height); err != nil {
		return image.Config{}, err
	}
	switch h.Compression {
	case 0, 1:
	case 5:
		if len(h.Table) != 32 {
			return image.Config{}, errors.New("missing DEEP TVDC table")
		}
	default:
		return image.Config{}, fmt.Errorf("unsupported DEEP compression %d", h.Compression)
	}
	var seen [4]bool
	for _, e := range h.Elements {
		if h.Compression == 5 && e.Bits != 8 {
			return image.Config{}, errors.New("DEEP TVDC requires 8-bit components")
		}
		i := e.Channel()
		if i < 0 {
			continue // Auxiliary element such as a Z buffer.
		}
		if seen[i] || e.Bits > 16 {
			return image.Config{}, errors.New("duplicate or unsupported DEEP component")
		}
		seen[i] = true
		if e.Bits > 8 {
			cfg.ColorModel = color.NRGBA64Model
		}
	}
	if !seen[0] || !seen[1] || !seen[2] {
		return image.Config{}, errors.New("DEEP requires RGB elements in DPEL")
	}
	if _, err := imagelimit.Bytes(h.Width, h.Height, h.PixelBytes); err != nil {
		return image.Config{}, err
	}
	if cfg.ColorModel == color.NRGBA64Model {
		if _, err := imagelimit.Bytes(h.Width, h.Height, 8); err != nil {
			return image.Config{}, err
		}
	}
	if h.Premultiplied() {
		if cfg.ColorModel == color.NRGBA64Model {
			cfg.ColorModel = color.RGBA64Model
		} else {
			cfg.ColorModel = color.RGBAModel
		}
	}
	return cfg, nil
}

func renderDeep(h *iffdata.Deep, cfg image.Config, src []byte) (image.Image, error) {
	size := h.Width * h.Height * h.PixelBytes
	switch h.Compression {
	case 0:
		if len(src) < size {
			return nil, io.ErrUnexpectedEOF
		}
	case 1:
		// A repeat packet covers at most 129 complete pixels.
		if len(src) < ((h.Width*h.Height+128)/129)*(1+h.PixelBytes) {
			return nil, io.ErrUnexpectedEOF
		}
	case 5:
		if len(src) < ((h.Width+15)/16)*h.Height*h.PixelBytes {
			return nil, io.ErrUnexpectedEOF
		}
	}
	rect := image.Rect(0, 0, h.Width, h.Height)
	var img image.Image
	var dst []byte
	wide := cfg.ColorModel == color.NRGBA64Model || cfg.ColorModel == color.RGBA64Model
	switch cfg.ColorModel {
	case color.RGBAModel:
		out := image.NewRGBA(rect)
		img, dst = out, out.Pix
	case color.RGBA64Model:
		out := image.NewRGBA64(rect)
		img, dst = out, out.Pix
	case color.NRGBA64Model:
		out := image.NewNRGBA64(rect)
		img, dst = out, out.Pix
	default:
		out := image.NewNRGBA(rect)
		img, dst = out, out.Pix
	}
	// DPEL offsets count from the most significant bit. Each pixel
	// starts at a byte boundary even when its elements are packed.
	put := func(pixel []byte) {
		var rgba [4]uint16
		rgba[3] = 0xffff
		for _, e := range h.Elements {
			i := e.Channel()
			if i < 0 {
				continue
			}
			b := pixel[e.Offset/8:]
			if e.Bits == 8 && e.Offset%8 == 0 {
				rgba[i] = uint16(b[0]) * 257
				continue
			}
			shift := e.Offset%8 + e.Bits
			var v uint32
			for _, part := range b[:(shift+7)/8] {
				v = v<<8 | uint32(part)
			}
			mask := (uint32(1) << e.Bits) - 1
			v = v >> ((-shift) & 7) & mask
			rgba[i] = uint16((v*65535 + mask/2) / mask)
		}
		if wide {
			for _, v := range rgba {
				binary.BigEndian.PutUint16(dst, v)
				dst = dst[2:]
			}
		} else {
			dst[0], dst[1], dst[2], dst[3] = byte(rgba[0]>>8), byte(rgba[1]>>8), byte(rgba[2]>>8), byte(rgba[3]>>8)
			dst = dst[4:]
		}
	}
	if h.Compression == 5 {
		row := make([]byte, h.Width*h.PixelBytes)
		for range h.Height {
			for i := range h.Elements {
				n, err := tvdcLine(src, h.Table, row[i:], h.PixelBytes)
				if err != nil {
					return nil, err
				}
				src = src[n:]
			}
			for x := 0; x < len(row); x += h.PixelBytes {
				put(row[x:])
			}
		}
		return img, nil
	}
	// DEEP RLE operates on entire pixels and can cross row boundaries.
	for remaining := h.Width * h.Height; remaining > 0; {
		n, repeat := remaining, false
		if h.Compression == 1 {
			if len(src) == 0 {
				return nil, io.ErrUnexpectedEOF
			}
			op := int(int8(src[0]))
			src = src[1:]
			n = 1 + op
			if op < 0 {
				n, repeat = 1-op, true
			}
			if n > remaining {
				return nil, errors.New("DEEP run exceeds image")
			}
		}
		count := n
		if repeat {
			count = 1
		}
		if len(src) < count*h.PixelBytes {
			return nil, io.ErrUnexpectedEOF
		}
		for range n {
			put(src)
			if !repeat {
				src = src[h.PixelBytes:]
			}
		}
		if repeat {
			src = src[h.PixelBytes:]
		}
		remaining -= n
	}
	return img, nil
}

// TVDC starts a fresh delta accumulator and aligns to the next byte
// for each component on each row. Zero delta introduces a repeat count.
func tvdcLine(src, table, dst []byte, step int) (int, error) {
	pos := 0
	nibble := func() int {
		b := src[pos/2]
		pos++
		if pos%2 == 1 {
			return int(b >> 4)
		}
		return int(b & 15)
	}
	var v byte
	for x := 0; x < len(dst); {
		if pos/2 >= len(src) {
			return 0, io.ErrUnexpectedEOF
		}
		delta := binary.BigEndian.Uint16(table[2*nibble():])
		v += byte(delta)
		n := 1
		if delta == 0 {
			if pos/2 >= len(src) {
				return 0, io.ErrUnexpectedEOF
			}
			n += nibble()
		}
		for range n {
			if x >= len(dst) {
				return 0, errors.New("DEEP TVDC run exceeds row")
			}
			dst[x] = v
			x += step
		}
	}
	return (pos + 1) / 2, nil
}
