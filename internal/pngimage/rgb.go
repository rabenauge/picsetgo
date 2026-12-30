package pngimage

import (
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/png"
	"io"

	"github.com/klauspost/compress/zlib"
)

// decodeRGB handles large non-interlaced RGB8 files containing only IHDR,
// IDAT and IEND. FitsHeader has already checked the dimensions and budget.
// Leave every other layout (in particular tRNS) to image/png.
func decodeRGB(data []byte) (image.Image, error) {
	w := int(binary.BigEndian.Uint32(data[16:]))
	h := int(binary.BigEndian.Uint32(data[20:]))
	if len(data) < 58 || w*h < 64*1024 || string(data[24:29]) != "\x08\x02\x00\x00\x00" ||
		string(data[len(data)-12:]) != "\x00\x00\x00\x00IEND\xaeB\x60\x82" {
		return nil, nil
	}
	if crc32.ChecksumIEEE(data[12:29]) != binary.BigEndian.Uint32(data[29:]) {
		return nil, nil
	}
	chunks := data[33 : len(data)-12]
	for p := chunks; len(p) > 0; {
		if len(p) < 12 || string(p[4:8]) != "IDAT" {
			return nil, nil
		}
		n := int(binary.BigEndian.Uint32(p))
		if n <= 0 || n > len(p)-12 || crc32.ChecksumIEEE(p[4:8+n]) != binary.BigEndian.Uint32(p[8+n:]) {
			return nil, nil
		}
		p = p[12+n:]
	}
	stream := &idatReader{chunks: chunks}
	r, err := zlib.NewReader(stream)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	line := make([]byte, 1+w*3)
	prev := out.Pix[:out.Stride] // Initially zero, including on the first row.
	for y := range h {
		if _, err := io.ReadFull(r, line); err != nil {
			return nil, png.FormatError(err.Error())
		}
		dst := out.Pix[y*out.Stride:][:out.Stride]
		if !expandRGB(dst, prev, line[1:], line[0]) {
			return nil, png.FormatError("bad filter type")
		}
		prev = dst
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
