package picsetgo

import (
	"bufio"
	"compress/zlib"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/color"
	"image/png"
	"io"
	"math"

	"github.com/rabenauge/picsetgo/internal/rasterconvert"
)

// pngStream writes truecolor rows for PNG and APNG.
// Each frame starts a fresh zlib stream using the same compressor and buffers.
type pngStream struct {
	out   io.Writer
	bpp   int
	level int
	seq   uint32
	data  *bufio.Writer
	z     *zlib.Writer
	rows  [4][]byte
	head  [12]byte
}

func (s *pngStream) start(w io.Writer, size image.Point, bpp int, level png.CompressionLevel) error {
	if size.X <= 0 || size.Y <= 0 || int64(size.X) > math.MaxUint32 || int64(size.Y) > math.MaxUint32 || size.X > (math.MaxInt-1)/bpp {
		return png.FormatError("invalid RGBA image dimensions")
	}
	s.out, s.bpp = w, bpp
	switch level {
	case png.NoCompression:
		s.level = zlib.NoCompression
	case png.BestSpeed:
		s.level = zlib.BestSpeed
	case png.BestCompression:
		s.level = zlib.BestCompression
	default:
		s.level = zlib.DefaultCompression
	}
	if err := writePNGBytes(w, []byte("\x89PNG\r\n\x1a\n")); err != nil {
		return err
	}
	var header [13]byte
	binary.BigEndian.PutUint32(header[:], uint32(size.X))
	binary.BigEndian.PutUint32(header[4:], uint32(size.Y))
	header[8], header[9] = 8, 6
	if bpp > 4 {
		header[8] = 16
	}
	if bpp == 3 || bpp == 6 {
		header[9] = 2
	}
	return s.chunk("IHDR", nil, header[:])
}

func (s *pngStream) sequence(dst []byte) {
	binary.BigEndian.PutUint32(dst, s.seq)
	s.seq++
}

// Write receives compressed data from the buffered zlib stream. The default
// image uses IDAT. Subsequent frames prepend a sequence number to each fdAT.
func (s *pngStream) Write(data []byte) (int, error) {
	// A still has no fcTL. The first APNG fcTL consumes sequence 0.
	var err error
	if s.seq <= 1 {
		err = s.chunk("IDAT", nil, data)
	} else {
		var seq [4]byte
		s.sequence(seq[:])
		err = s.chunk("fdAT", seq[:], data)
	}
	if err != nil {
		return 0, err
	}
	return len(data), nil
}

func (s *pngStream) frame(src image.Image, r image.Rectangle) error {
	if s.z == nil {
		s.data = bufio.NewWriterSize(s, 1<<15)
		z, err := zlib.NewWriterLevel(s.data, s.level)
		if err != nil {
			return err
		}
		s.z = z
		n := r.Dx()*s.bpp + 1
		rows := s.rows[:]
		if s.level == zlib.NoCompression {
			rows = rows[:2]
		}
		if n > math.MaxInt/len(rows) {
			return png.FormatError("oversized scanline")
		}
		buf := make([]byte, n*len(rows))
		for i := range rows {
			rows[i], buf = buf[:n:n], buf[n:]
		}
	} else {
		s.z.Reset(s.data)
	}

	n := r.Dx()*s.bpp + 1
	prev, cur := s.rows[0][:n], s.rows[1][:n]
	clear(prev)
	var palette []byte
	if p, ok := src.(*image.Paletted); ok {
		// Indexed rasters use byte indices. Unused slots may be empty.
		colors := p.Palette[:min(len(p.Palette), 256)]
		palette = make([]byte, len(colors)*s.bpp)
		for i, c := range colors {
			if c != nil {
				putPNGColor(palette[i*s.bpp:], s.bpp, c)
			}
		}
	}
	for y := r.Min.Y; y < r.Max.Y; y++ {
		pngRow(cur[1:], src, r.Min.X, y, s.bpp, palette)
		line := cur
		if s.level != zlib.NoCompression {
			line = filterPNGRow(cur, prev, s.rows[2][:n], s.rows[3][:n], s.bpp)
		}
		if _, err := s.z.Write(line); err != nil {
			return err
		}
		cur, prev = prev, cur
	}
	if err := s.z.Close(); err != nil {
		return err
	}
	return s.data.Flush()
}

func pngRow(dst []byte, src image.Image, x, y, bpp int, palette []byte) {
	switch p := src.(type) {
	case *image.NRGBA64:
		row := p.Pix[p.PixOffset(x, y):]
		if bpp == 6 {
			for len(dst) >= 6 {
				copy(dst[:6], row[:6])
				dst, row = dst[6:], row[8:]
			}
		} else {
			copy(dst, row)
		}
		return
	case *image.NRGBA:
		if bpp == 3 {
			row := p.Pix[p.PixOffset(x, y):]
			for len(dst) >= 3 {
				dst[0], dst[1], dst[2] = row[0], row[1], row[2]
				dst, row = dst[3:], row[4:]
			}
		} else if bpp == 4 {
			copy(dst, p.Pix[p.PixOffset(x, y):])
		} else {
			i := p.PixOffset(x, y)
			for j, c := range p.Pix[i : i+len(dst)/2] {
				dst[2*j], dst[2*j+1] = c, c
			}
		}
		return
	case *image.Paletted:
		i := p.PixOffset(x, y)
		for _, index := range p.Pix[i : i+len(dst)/bpp] {
			offset := int(index) * bpp
			copy(dst[:bpp], palette[offset:offset+bpp])
			dst = dst[bpp:]
		}
		return
	case *image.RGBA64, *image.RGBA:
		// Convert premultiplied samples once, in 16-bit precision.
		pixels := p.(image.RGBA64Image)
		for len(dst) > 0 {
			putPNGRGBA(dst, bpp, rasterconvert.Straight64(pixels.RGBA64At(x, y)))
			dst = dst[bpp:]
			x++
		}
		return
	}
	for len(dst) > 0 {
		putPNGColor(dst, bpp, src.At(x, y))
		dst = dst[bpp:]
		x++
	}
}

func putPNGColor(dst []byte, bpp int, c color.Color) {
	if n, ok := c.(color.NRGBA); ok {
		putPNGRGBA(dst, bpp, rasterconvert.Expand(n))
		return
	}
	putPNGRGBA(dst, bpp, color.NRGBA64Model.Convert(c).(color.NRGBA64))
}

func putPNGRGBA(dst []byte, bpp int, v color.NRGBA64) {
	if bpp == 4 {
		dst[0], dst[1], dst[2], dst[3] = byte(v.R>>8), byte(v.G>>8), byte(v.B>>8), byte(v.A>>8)
		return
	}
	be := binary.BigEndian
	be.PutUint16(dst, v.R)
	be.PutUint16(dst[2:], v.G)
	be.PutUint16(dst[4:], v.B)
	be.PutUint16(dst[6:], v.A)
}

// Match image/png's signed-byte cost and tie order. Stop evaluating each
// candidate as soon as it cannot beat the current best row.
func filterPNGRow(raw, prior, best, tmp []byte, step int) []byte {
	row, up := raw[1:], prior[1:]
	best[0] = 2 // Up
	score := 0
	for i, c := range row {
		d := c - up[i]
		best[i+1] = d
		score += pngMagnitude(d)
	}
	if score == 0 {
		return best
	}
	tmp[0] = 4 // Paeth
	copy(tmp[1:1+step], best[1:1+step])
	sum := 0
	for _, v := range tmp[1 : 1+step] {
		sum += pngMagnitude(v)
	}
	for i := step; i < len(row) && sum < score; i++ {
		d := row[i] - pngPaeth(row[i-step], up[i], up[i-step])
		tmp[i+1] = d
		sum += pngMagnitude(d)
	}
	if sum < score {
		score, best, tmp = sum, tmp, best
	}
	sum = 0
	for _, v := range row {
		sum += pngMagnitude(v)
		if sum >= score {
			break
		}
	}
	none := sum < score
	if none {
		score = sum
	}
	tmp[0] = 1 // Sub
	sum = 0
	for i, c := range row {
		if i >= step {
			c -= row[i-step]
		}
		tmp[i+1] = c
		sum += pngMagnitude(c)
		if sum >= score {
			break
		}
	}
	if sum < score {
		none = false
		score, best, tmp = sum, tmp, best
	}
	tmp[0] = 3 // Average
	sum = 0
	for i, c := range row {
		v := int(up[i])
		if i >= step {
			v += int(row[i-step])
		}
		d := c - byte(v/2)
		tmp[i+1] = d
		sum += pngMagnitude(d)
		if sum >= score {
			break
		}
	}
	if sum < score {
		return tmp
	}
	if none {
		return raw
	}
	return best
}

func pngMagnitude(d byte) int {
	return min(int(d), 256-int(d))
}

func pngPaeth(a, b, c byte) byte {
	x, y := int(b)-int(c), int(a)-int(c)
	pa, pb, pc := max(x, -x), max(y, -y), max(x+y, -x-y)
	if pa <= pb && pa <= pc {
		return a
	}
	if pb <= pc {
		return b
	}
	return c
}

// Include the fdAT sequence number in the header without copying the
// compressed data. Both the prefix and payload contribute to the CRC.
func (s *pngStream) chunk(kind string, prefix, data []byte) error {
	head, w := s.head[:], s.out
	n := 8 + copy(head[8:], prefix)
	binary.BigEndian.PutUint32(head[:], uint32(len(data)+len(prefix)))
	copy(head[4:8], kind)
	sum := crc32.Update(crc32.ChecksumIEEE(head[4:n]), crc32.IEEETable, data)
	if err := writePNGBytes(w, head[:n]); err != nil {
		return err
	}
	if len(data) > 0 {
		if err := writePNGBytes(w, data); err != nil {
			return err
		}
	}
	binary.BigEndian.PutUint32(head[:], sum)
	return writePNGBytes(w, head[:4])
}

func writePNGBytes(w io.Writer, b []byte) error {
	n, err := w.Write(b)
	if n != len(b) && err == nil {
		return io.ErrShortWrite
	}
	return err
}
