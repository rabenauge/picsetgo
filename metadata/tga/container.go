package tga

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

type document struct {
	data            []byte
	width, height   int
	id, extension   []byte
	palette, raster []byte
	extOffset       int
	hasFooter       bool
	crossRowRun     bool
}

func parseDocument(ctx context.Context, data []byte) (*document, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(data) > imagelimit.MaxBytes {
		return nil, imagelimit.ErrInputTooLarge
	}

	d := &document{data: data}
	body := data
	var extOffset, dirOffset uint32
	if len(data) >= 26 {
		footer := data[len(data)-26:]
		if string(footer[8:24]) == "TRUEVISION-XFILE" {
			if footer[24] != '.' || footer[25] != 0 {
				return nil, errors.New("tga: invalid footer terminator")
			}
			d.hasFooter = true
			body = data[:len(data)-26]
			extOffset = binary.LittleEndian.Uint32(footer)
			dirOffset = binary.LittleEndian.Uint32(footer[4:])
		}
	}
	if len(body) < 18 {
		return nil, errors.New("tga: incomplete image header")
	}
	// Original TGA also defined two-way and four-way scan-line interleaving.
	if body[17]>>6 == 3 {
		return nil, errors.New("tga: reserved image interleave mode")
	}
	d.width = int(binary.LittleEndian.Uint16(body[12:]))
	d.height = int(binary.LittleEndian.Uint16(body[14:]))
	pixels, err := imagelimit.PixelCount(d.width, d.height)
	if err != nil {
		return nil, fmt.Errorf("tga: %w", err)
	}
	paletteBytes, err := colorMapSize(body)
	if err != nil {
		return nil, err
	}
	idEnd := 18 + int(body[0])
	start := idEnd + paletteBytes
	if start > len(body) {
		return nil, errors.New("tga: truncated image ID or color map")
	}
	d.id = body[18:idEnd:idEnd]
	d.palette = body[idEnd:start:start]
	pixelBytes := (int(body[16]) + 7) / 8
	n, err := d.rasterSize(ctx, body[start:], body[2] >= 9, pixels, pixelBytes)
	if err != nil {
		return nil, err
	}

	d.raster = body[start : start+n : start+n]

	// All referenced metadata must fit between the raster and footer. The
	// extension itself must also be disjoint from any other referenced bytes
	// because the writer can replace fields at their original offsets.
	tail := metadataTail{body: body, rasterStart: uint32(start), rasterEnd: uint32(start + n)}
	if extOffset != 0 {
		header, err := tail.block("extension size", extOffset, 2)
		if err != nil {
			return nil, err
		}
		size := uint32(binary.LittleEndian.Uint16(header))
		if size < 2 {
			return nil, errors.New("tga: extension size excludes its own length field")
		}
		d.extension, err = tail.block("extension", extOffset, size)
		if err != nil {
			return nil, err
		}
		d.extOffset = int(extOffset)
		tail.extStart, tail.extEnd = extOffset, extOffset+size
		if len(d.extension) == standardExtensionSize {
			if err := tail.checkAuxiliary(ctx, d.extension, pixelBytes, d.height); err != nil {
				return nil, err
			}
		}
	}
	if dirOffset != 0 {
		if err := tail.checkDirectory(ctx, dirOffset); err != nil {
			return nil, err
		}
	}
	return d, nil
}

// Validate the supported image layouts without reading or expanding their pixels.
func colorMapSize(h []byte) (int, error) {
	kind, depth := h[2], h[16]
	switch kind {
	case 1, 9:
		if h[1] != 1 || (depth != 8 && depth != 16) {
			return 0, errors.New("tga: invalid color-mapped image header")
		}
	case 2, 10:
		if depth != 15 && depth != 16 && depth != 24 && depth != 32 {
			return 0, errors.New("tga: unsupported true-color pixel depth")
		}
	case 3, 11:
		if depth != 8 && depth != 16 {
			return 0, errors.New("tga: unsupported grayscale pixel depth")
		}
	default:
		return 0, fmt.Errorf("tga: unsupported image type %d", kind)
	}
	switch h[1] {
	case 0:
		return 0, nil
	case 1:
		count := int(binary.LittleEndian.Uint16(h[5:]))
		first := int(binary.LittleEndian.Uint16(h[3:]))
		if count == 0 || first+count > 65536 || ((kind == 1 || kind == 9) && first+count > 1<<depth) {
			return 0, errors.New("tga: invalid color map index range")
		}
		switch h[7] {
		case 15, 16, 24, 32:
			return count * ((int(h[7]) + 7) / 8), nil
		default:
			return 0, errors.New("tga: unsupported color map depth")
		}
	default:
		return 0, errors.New("tga: unsupported color map type")
	}
}

func (d *document) rasterSize(ctx context.Context, data []byte, rle bool, pixels, pixelBytes int) (int, error) {
	if !rle {
		size := pixels * pixelBytes // pixels <= imagelimit.MaxPixels, pixelBytes <= 4.
		if size > len(data) {
			return 0, errors.New("tga: truncated image raster")
		}
		return size, nil
	}
	pos := 0
	for packets, done := 0, 0; done < pixels; packets++ {
		if packets%4096 == 0 {
			if err := ctx.Err(); err != nil {
				return 0, err
			}
		}
		if pos == len(data) {
			return 0, errors.New("tga: missing RLE packet")
		}
		header := data[pos]
		pos++
		count, stored := rlePacketCounts(header)
		if count > pixels-done {
			return 0, errors.New("tga: RLE packet exceeds pixel count")
		}
		size := stored * pixelBytes
		if header&128 != 0 && count > 1 && count > d.width-(done%d.width) {
			d.crossRowRun = true
		}
		if size > len(data)-pos {
			return 0, errors.New("tga: truncated RLE packet")
		}
		pos += size
		done += count
	}
	return pos, nil
}

// A repeated packet stores one sample for the entire decoded run.
func rlePacketCounts(header byte) (count, stored int) {
	count = int(header&127) + 1
	if header&128 != 0 {
		return count, 1
	}
	return count, count
}

type metadataTail struct {
	body                   []byte // Entire input up to the footer.
	rasterStart, rasterEnd uint32 // Absolute range of encoded image pixels.
	extStart, extEnd       uint32
}

func (t metadataTail) block(name string, offset, size uint32) ([]byte, error) {
	end := uint64(offset) + uint64(size)
	if offset < t.rasterEnd || end > uint64(len(t.body)) {
		return nil, fmt.Errorf("tga: %s outside metadata area", name)
	}
	if size != 0 && offset < t.extEnd && end > uint64(t.extStart) {
		return nil, fmt.Errorf("tga: %s overlaps extension", name)
	}
	return t.body[offset:end:end], nil
}

func (t metadataTail) checkAuxiliary(ctx context.Context, ext []byte, pixelBytes, height int) error {
	if offset := binary.LittleEndian.Uint32(ext[482:]); offset != 0 {
		if _, err := t.block("color correction table", offset, 256*4*2); err != nil {
			return err
		}
	}
	if offset := binary.LittleEndian.Uint32(ext[486:]); offset != 0 {
		header, err := t.block("postage stamp dimensions", offset, 2)
		if err != nil {
			return err
		}
		size := 2 + int(header[0])*int(header[1])*pixelBytes
		if _, err := t.block("postage stamp", offset, uint32(size)); err != nil {
			return err
		}
	}
	if offset := binary.LittleEndian.Uint32(ext[490:]); offset != 0 {
		table, err := t.block("scan line table", offset, uint32(height)*4)
		if err != nil {
			return err
		}
		for row := range height {
			if row%4096 == 0 {
				if err := ctx.Err(); err != nil {
					return err
				}
			}
			pos := binary.LittleEndian.Uint32(table[row*4:])
			if pos < t.rasterStart || pos >= t.rasterEnd {
				return fmt.Errorf("tga: scan line %d points outside image raster", row)
			}
		}
	}
	return nil
}

func (t metadataTail) checkDirectory(ctx context.Context, offset uint32) error {
	header, err := t.block("developer directory", offset, 2)
	if err != nil {
		return err
	}
	count := uint32(binary.LittleEndian.Uint16(header))
	dir, err := t.block("developer directory", offset, 2+count*10)
	if err != nil {
		return err
	}
	for i := uint32(0); i < count; i++ {
		if i%4096 == 0 {
			if err := ctx.Err(); err != nil {
				return err
			}
		}
		entry := dir[2+i*10:]
		start := binary.LittleEndian.Uint32(entry[2:])
		size := binary.LittleEndian.Uint32(entry[6:])
		if size == 0 && start == 0 {
			continue
		}
		if _, err := t.block("developer field", start, size); err != nil {
			return err
		}
	}
	return nil
}
