// Package jpeg420 accelerates common baseline and progressive JPEGs with
// 4:2:0 sampling. Other encodings use image/jpeg in the caller.
package jpeg420

import (
	"encoding/binary"
	"image"
	"image/color"
)

type table struct {
	quant  [64]byte
	dc, ac huffman
}

type decoder struct {
	tables      [2]table
	scan        bits
	progressive bool
	shift       uint
}

// Decode requires a config from image/jpeg and a checked padded plane budget.
// Return nil for any unsupported marker, table layout or incomplete scan.
func Decode(data []byte, cfg image.Config) *image.YCbCr {
	return DecodeTo(data, cfg, image.Pt(cfg.Width, cfg.Height))
}

// DecodeTo reconstructs at 1, 1/2, 1/4 or 1/8 resolution. Round the
// intermediate raster up so even partial edge blocks remain visible.
func DecodeTo(data []byte, cfg image.Config, out image.Point) *image.YCbCr {
	if cfg.ColorModel != color.YCbCrModel || cfg.Width*cfg.Height < 64*1024 ||
		len(data) < 2 || string(data[:2]) != "\xff\xd8" {
		return nil
	}
	var d decoder
	if !d.header(data[2:], cfg) {
		return nil
	}
	w, h := (cfg.Width+15)&^15, (cfg.Height+15)&^15
	for d.shift < 3 && cfg.Width>>(d.shift+1) >= out.X && cfg.Height>>(d.shift+1) >= out.Y {
		d.shift++
	}
	if d.progressive {
		return d.progressiveImage(cfg, w, h)
	}
	dst := d.raster(cfg, w, h)
	size := 8 >> d.shift
	stride := dst.YStride
	var ydc, cbdc, crdc int32
	for y := 0; y < h>>d.shift; y += 2 * size {
		for x := 0; x < stride; x += 2 * size {
			luma := dst.Y[y*stride+x:]
			i := y/2*dst.CStride + x/2
			if !d.block(0, &ydc, luma, stride) || !d.block(0, &ydc, luma[size:], stride) ||
				!d.block(0, &ydc, luma[size*stride:], stride) || !d.block(0, &ydc, luma[size*stride+size:], stride) ||
				!d.block(1, &cbdc, dst.Cb[i:], dst.CStride) || !d.block(1, &crdc, dst.Cr[i:], dst.CStride) {
				return nil
			}
		}
	}
	// Only the alignment bits may remain. Additional scans and markers
	// need the full JPEG parser.
	rest := d.scan.data[d.scan.pos:]
	if d.scan.n > 7 || len(rest) < 2 || string(rest[:2]) != "\xff\xd9" {
		return nil
	}
	return dst
}

func (d *decoder) raster(cfg image.Config, w, h int) *image.YCbCr {
	dst := image.NewYCbCr(image.Rect(0, 0, w>>d.shift, h>>d.shift), image.YCbCrSubsampleRatio420)
	dst.Rect = image.Rect(0, 0, ((cfg.Width-1)>>d.shift)+1, ((cfg.Height-1)>>d.shift)+1)
	return dst
}

func (d *decoder) header(data []byte, cfg image.Config) bool {
	var frame bool
	var quant [2]bool
	for len(data) >= 4 && data[0] == 0xff {
		marker := data[1]
		n := int(binary.BigEndian.Uint16(data[2:]))
		if n < 2 || n > len(data)-2 {
			return false
		}
		p := data[4 : 2+n]
		data = data[2+n:]
		switch marker {
		case 0xe0, 0xe1, 0xe2, 0xfe: // APP0, EXIF/XMP, ICC/MPF and comments
		case 0xdb: // DQT
			if len(p) == 0 || len(p)%65 != 0 {
				return false
			}
			for len(p) > 0 {
				id := p[0]
				if id > 1 {
					return false
				}
				copy(d.tables[id].quant[:], p[1:65])
				quant[id] = true
				p = p[65:]
			}
		case 0xc4: // DHT
			if !d.huffmanTables(p) {
				return false
			}
		case 0xc0, 0xc2: // SOF0 or SOF2, 8-bit Y/Cb/Cr with 2x2, 1x1, 1x1 blocks
			if frame || len(p) != 15 || p[0] != 8 || int(binary.BigEndian.Uint16(p[1:])) != cfg.Height ||
				int(binary.BigEndian.Uint16(p[3:])) != cfg.Width ||
				string(p[5:]) != "\x03\x01\x22\x00\x02\x11\x01\x03\x11\x01" {
				return false
			}
			frame = true
			d.progressive = marker == 0xc2
		case 0xda: // SOS
			if !frame || !quant[0] || !quant[1] {
				return false
			}
			if d.progressive {
				d.scan.data = data
				return string(p) == "\x03\x01\x00\x02\x10\x03\x10\x00\x00\x01" && d.tables[0].dc.values != nil && d.tables[1].dc.values != nil
			}
			if string(p) != "\x03\x01\x00\x02\x11\x03\x11\x00\x3f\x00" {
				return false
			}
			for i := range d.tables {
				if d.tables[i].dc.values == nil || d.tables[i].ac.values == nil {
					return false
				}
			}
			d.scan.data = data
			return true
		default:
			return false
		}
	}
	return false
}

var zigzag = [64]byte{
	0, 1, 8, 16, 9, 2, 3, 10,
	17, 24, 32, 25, 18, 11, 4, 5,
	12, 19, 26, 33, 40, 48, 41, 34,
	27, 20, 13, 6, 7, 14, 21, 28,
	35, 42, 49, 56, 57, 50, 43, 36,
	29, 22, 15, 23, 30, 37, 44, 51,
	58, 59, 52, 45, 38, 31, 39, 46,
	53, 60, 61, 54, 47, 55, 62, 63,
}

// Dequantize only the transmitted coefficients. Many blocks have no AC
// coefficients, so their entire inverse transform is a constant fill.
func (d *decoder) block(id int, dc *int32, dst []byte, stride int) bool {
	t := &d.tables[id]
	size := d.scan.symbol(&t.dc)
	if size > 11 {
		return false
	}
	*dc += d.scan.extend(size)
	var b block
	b[0] = *dc * int32(t.quant[0])
	rows := 0
	for k := 1; k < 64; {
		rs, value := d.scan.acValue(&t.ac)
		if rs == 0 {
			break
		}
		if rs == 0xf0 {
			k += 16
			continue
		}
		k += int(rs >> 4)
		size = rs & 15
		if k >= 64 || size == 0 || size > 10 {
			return false
		}
		i := zigzag[k]
		b[i] = value * int32(t.quant[k])
		rows = max(rows, int(i)/8+1)
		k++
	}
	if d.scan.n < 0 {
		return false
	}
	d.writeBlock(&b, rows, dst, stride)
	return true
}

func (d *decoder) writeBlock(b *block, rows int, dst []byte, stride int) {
	if d.shift != 0 {
		reducedIDCT(b, d.shift, dst, stride)
		return
	}
	if rows == 0 {
		// Match the fixed-point rounding in idctRows and idctCols.
		v := clip(((b[0] << 17) + (1 << 19)) >> 20)
		row := uint64(v) * 0x0101010101010101
		for i := range 8 {
			binary.LittleEndian.PutUint64(dst[i*stride:], row)
		}
		return
	}
	idctRows(b, rows)
	idctCols(b)
	for i := range 8 {
		row := dst[i*stride:][:8]
		for j := range 8 {
			row[j] = clip(b[8*i+j])
		}
	}
}

func clip(v int32) byte { return byte(min(255, max(0, v+128))) }
