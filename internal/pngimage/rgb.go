package pngimage

import (
	"context"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/png"
	"io"

	"github.com/klauspost/compress/zlib"
	"github.com/rabenauge/picsetgo/internal/previewscale"
)

// decodeRGB handles large non-interlaced RGB8 and RGBA8 rasters.
// FitsHeader has already checked the dimensions and budget.
func decodeRGB(data []byte) (image.Image, error) {
	return decodeRows(context.Background(), data, image.Point{})
}

// Preview decodes supported truecolor images into two scanlines. A nil
// result with no error requests the regular decoder.
func Preview(ctx context.Context, data []byte, box image.Point) (image.Image, error) {
	if !FitsHeader(data) {
		return nil, nil
	}
	return decodeRows(ctx, data, box)
}

func decodeRows(ctx context.Context, data []byte, box image.Point) (image.Image, error) {
	w := int(binary.BigEndian.Uint32(data[16:]))
	h := int(binary.BigEndian.Uint32(data[20:]))
	if len(data) < 58 || w*h < 64*1024 || data[24] != 8 || (data[25] != 2 && data[25] != 6) || string(data[26:29]) != "\x00\x00\x00" ||
		string(data[len(data)-12:]) != "\x00\x00\x00\x00IEND\xaeB\x60\x82" {
		return nil, nil
	}
	if crc32.ChecksumIEEE(data[12:29]) != binary.BigEndian.Uint32(data[29:]) {
		return nil, nil
	}
	alpha := data[25] == 6
	chunks, key := imageData(data[33:len(data)-12], alpha)
	if chunks == nil {
		return nil, nil
	}
	stream := &idatReader{chunks: chunks}
	r, err := zlib.NewReader(stream)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	var out image.Image
	var pix, prev []byte
	rect := image.Rect(0, 0, w, h)
	var rows *previewscale.Rows
	if size := previewscale.Fit(rect.Size(), box); size != rect.Size() {
		rows = previewscale.NewRows(rect.Size(), size)
		out, prev = rows.Output, rows.Previous.Pix
	} else if alpha || key != nil {
		dst := image.NewNRGBA(rect)
		out, pix = dst, dst.Pix
	} else {
		dst := image.NewRGBA(rect)
		out, pix = dst, dst.Pix
	}
	channels := 3
	if alpha {
		channels = 4
	}
	line := make([]byte, 1+w*channels)
	if rows == nil {
		prev = pix[:w*4]
	} // Zero on the first row.
	for y := range h {
		if _, err := io.ReadFull(r, line); err != nil {
			return nil, png.FormatError(err.Error())
		}
		var dst []byte
		if rows != nil {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			dst = rows.Current.Pix
		} else {
			dst = pix[y*w*4:][:w*4]
		}
		if alpha {
			if !expandRGBA(dst, prev, line[1:], line[0]) {
				return nil, png.FormatError("bad filter type")
			}
		} else {
			if !expandRGB(dst, prev, line[1:], line[0]) {
				return nil, png.FormatError("bad filter type")
			}
			if key != nil {
				for i := 0; i < len(dst); i += 4 {
					if dst[i] == key[1] && dst[i+1] == key[3] && dst[i+2] == key[5] {
						dst[i+3] = 0
					}
				}
			}
		}
		prev = dst
		if rows != nil {
			rows.Commit()
		}
	}
	// Read through the zlib checksum and reject excess pixel data.
	n, err := r.Read(line[:1])
	if err != nil && err != io.EOF {
		return nil, png.FormatError(err.Error())
	}
	if n != 0 || err != io.EOF || len(stream.payload) != 0 {
		return nil, png.FormatError("too much pixel data")
	}
	return out, nil
}

// imageData selects a run of consecutive IDAT chunks. Check every CRC,
// including metadata that does not affect the raster. Leave APNG, unknown
// layouts, invalid ordering and malformed lengths to image/png.
func imageData(chunks []byte, alpha bool) (idat, key []byte) {
	start, end := -1, 0
	for pos := 0; pos < len(chunks); {
		p := chunks[pos:]
		if len(p) < 12 {
			return nil, nil
		}
		n := int(binary.BigEndian.Uint32(p))
		if n < 0 || n > len(p)-12 || crc32.ChecksumIEEE(p[4:8+n]) != binary.BigEndian.Uint32(p[8+n:]) {
			return nil, nil
		}
		switch string(p[4:8]) {
		case "IDAT":
			if n == 0 || (start >= 0 && pos != end) {
				return nil, nil
			}
			if start < 0 {
				start = pos
			}
			end = pos + n + 12
		case "tRNS":
			if alpha || key != nil || start >= 0 || n != 6 {
				return nil, nil
			}
			key = p[8:14]
		case "tEXt", "iTXt", "zTXt", "pHYs", "tIME", "eXIf", "iCCP", "sRGB", "gAMA", "cHRM", "bKGD", "sBIT":
		default:
			return nil, nil
		}
		pos += n + 12
	}
	if start < 0 {
		return nil, nil
	}
	return chunks[start:end], key
}

func expandRGBA(dst, prev, src []byte, filter byte) bool {
	switch filter {
	case 0:
		copy(dst, src)
	case 1:
		copy(dst[:4], src[:4])
		for i := 4; i < len(src); i++ {
			dst[i] = src[i] + dst[i-4]
		}
	case 2:
		for i, v := range src {
			dst[i] = v + prev[i]
		}
	case 3:
		for i := range 4 {
			dst[i] = src[i] + prev[i]/2
		}
		for i := 4; i < len(src); i++ {
			dst[i] = src[i] + avg(dst[i-4], prev[i])
		}
	case 4:
		var r, g, b, a, ur, ug, ub, ua byte
		for i := 0; i+3 < len(src); i += 4 {
			_ = prev[i+3]
			pr, pg, pb, pa := prev[i], prev[i+1], prev[i+2], prev[i+3]
			r = src[i] + paeth(r, pr, ur)
			g = src[i+1] + paeth(g, pg, ug)
			b = src[i+2] + paeth(b, pb, ub)
			a = src[i+3] + paeth(a, pa, ua)
			ur, ug, ub, ua = pr, pg, pb, pa
			_ = dst[i+3]
			dst[i], dst[i+1], dst[i+2], dst[i+3] = r, g, b, a
		}
	default:
		return false
	}
	return true
}

// idatReader joins validated chunks without copying compressed bytes. ReadByte
// keeps flate from buffering past the end of the zlib stream.
type idatReader struct {
	chunks, payload []byte
}

func (r *idatReader) ready() bool {
	if len(r.payload) == 0 && len(r.chunks) != 0 {
		n := int(binary.BigEndian.Uint32(r.chunks))
		r.payload, r.chunks = r.chunks[8:8+n], r.chunks[12+n:]
	}
	return len(r.payload) > 0
}

func (r *idatReader) Read(p []byte) (int, error) {
	if !r.ready() {
		return 0, io.EOF
	}
	n := copy(p, r.payload)
	r.payload = r.payload[n:]
	return n, nil
}

func (r *idatReader) ReadByte() (byte, error) {
	if !r.ready() {
		return 0, io.EOF
	}
	v := r.payload[0]
	r.payload = r.payload[1:]
	return v, nil
}

// Expand RGB while reversing the filter. Keeping the last pixel and the
// upper-left pixel in registers avoids a second pass over the scanline.
func expandRGB(dst, prev, src []byte, filter byte) bool {
	var r, g, b byte
	if filter > 4 {
		return false
	}
	if filter == 4 {
		var ur, ug, ub byte
		for i, j := 0, 0; i+2 < len(src); i, j = i+3, j+4 {
			_ = prev[j+2]
			pr, pg, pb := prev[j], prev[j+1], prev[j+2]
			r = src[i] + paeth(r, pr, ur)
			g = src[i+1] + paeth(g, pg, ug)
			b = src[i+2] + paeth(b, pb, ub)
			ur, ug, ub = pr, pg, pb
			_ = dst[j+3]
			dst[j], dst[j+1], dst[j+2], dst[j+3] = r, g, b, 255
		}
		return true
	}
	for i, j := 0, 0; i+2 < len(src); i, j = i+3, j+4 {
		switch filter {
		case 0:
			r, g, b = 0, 0, 0
		case 1: // Sub uses the previous pixel.
		case 2:
			r, g, b = prev[j], prev[j+1], prev[j+2]
		case 3:
			r, g, b = avg(r, prev[j]), avg(g, prev[j+1]), avg(b, prev[j+2])
		}
		r, g, b = r+src[i], g+src[i+1], b+src[i+2]
		_ = dst[j+3]
		dst[j], dst[j+1], dst[j+2], dst[j+3] = r, g, b, 255
	}
	return true
}

func avg(a, b byte) byte { return byte((uint16(a) + uint16(b)) >> 1) }

// The Paeth predictor chooses the opposite endpoint when c is in either
// outer third of the interval [a,b], including ties. Otherwise it chooses c.
func paeth(a, b, c byte) byte {
	x, y, z := int32(a), int32(b), int32(c)
	lo, hi := min(x, y), max(x, y)
	t := 3*z - x - y
	if t <= lo {
		z = hi
	}
	if t >= hi {
		z = lo
	}
	return byte(z)
}
