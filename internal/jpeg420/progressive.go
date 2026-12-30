package jpeg420

import (
	"bytes"
	"encoding/binary"
	"image"
	mbits "math/bits"
)

// Common ten-scan progression emitted by libjpeg. The initial DC scan is
// checked in header. Validate the rest before allocating coefficient planes.
var progression = [...]string{
	"\x01\x01\x00\x01\x05\x02",                 // Y, frequencies 1..5
	"\x01\x03\x01\x01\x3f\x01",                 // Cr
	"\x01\x02\x01\x01\x3f\x01",                 // Cb
	"\x01\x01\x00\x06\x3f\x02",                 // Y, frequencies 6..63
	"\x01\x01\x00\x01\x3f\x21",                 // Y refinement
	"\x03\x01\x00\x02\x00\x03\x00\x00\x00\x10", // DC refinement
	"\x01\x03\x01\x01\x3f\x10",
	"\x01\x02\x01\x01\x3f\x10",
	"\x01\x01\x00\x01\x3f\x10",
}

type scanData struct{ data, table []byte }

func splitScans(data []byte, scans *[10]scanData) bool {
	for i := range scans {
		if i > 0 {
			spec := progression[i-1]
			if len(spec) == 6 {
				if len(data) < 5 || string(data[:2]) != "\xff\xc4" || data[4] != 0x10+spec[2] {
					return false
				}
				n := int(binary.BigEndian.Uint16(data[2:]))
				if n < 19 || n > len(data)-2 {
					return false
				}
				scans[i].table = data[4 : n+2]
				data = data[n+2:]
			}
			if len(data) < 4+len(spec) || string(data[:2]) != "\xff\xda" || int(binary.BigEndian.Uint16(data[2:])) != len(spec)+2 || string(data[4:4+len(spec)]) != spec {
				return false
			}
			data = data[4+len(spec):]
		}
		scans[i].data = data
		for {
			j := bytes.IndexByte(data, 0xff)
			if j < 0 || j+1 == len(data) {
				return false
			}
			data = data[j:]
			if data[1] != 0 {
				break
			}
			data = data[2:]
		}
	}
	return string(data[:2]) == "\xff\xd9"
}

// Store quantized values in scan order. The bitmap skips zero AC terms
// during refinement runs and the final inverse transform.
type coefficients struct {
	v    [64]int16
	used uint64
}

// Each scan has its own bit position and end-of-band run. Advancing
// all scans by one MCU row lets us reuse the coefficients after IDCT.
func (d *decoder) progressiveImage(cfg image.Config, w, h int) *image.YCbCr {
	var scans [10]scanData
	if !splitScans(d.scan.data, &scans) {
		return nil
	}
	var streams [10]bits
	var tables [10]huffman
	var eob [10]int
	for i, scan := range scans {
		streams[i].data = scan.data
		if i != 0 && i != 6 {
			t := &d.tables[progression[i-1][2]]
			t.ac = huffman{}
			if !d.huffmanTables(scan.table) {
				return nil
			}
			tables[i] = t.ac
		}
	}
	dst := d.raster(cfg, w, h)
	var dc [3]int32
	cols := w / 16
	planes := [3][]coefficients{make([]coefficients, 4*cols), make([]coefficients, cols), make([]coefficients, cols)}
	for top := 0; top < h; top += 16 {
		for _, p := range planes {
			clear(p)
		}
		for i := range scans {
			s := &streams[i]
			if i == 0 || i == 6 {
				if !d.dcScan(s, planes, cols, i == 6, &dc) {
					return nil
				}
				continue
			}
			spec := progression[i-1]
			id := spec[1] - 1
			step := 8
			if id != 0 {
				step = 16
			}
			for y := 0; y < 16 && top+y < cfg.Height; y += step {
				line := planes[id][(y/step)*(w/step):]
				for x := 0; x < cfg.Width; x += step {
					if !line[x/step].acScan(s, &tables[i], spec, &eob[i]) {
						return nil
					}
				}
			}
		}
		for id, p := range [][]byte{dst.Y, dst.Cb, dst.Cr} {
			stride, width, height, base := dst.YStride, cfg.Width, min(16, cfg.Height-top), top
			blocksPerRow := 2 * cols
			if id != 0 {
				blocksPerRow = cols
				stride, width, height, base = dst.CStride, (width+1)/2, (height+1)/2, top/2
			}
			q := &d.tables[min(id, 1)].quant
			for y := 0; y < height; y += 8 {
				line := planes[id][(y/8)*blocksPerRow:]
				for x := 0; x < width; x += 8 {
					c := &line[x/8]
					var b block
					b[0] = int32(c.v[0]) * int32(q[0])
					rows := 0
					if d.shift != 3 {
						for mask := c.used; mask != 0; mask &= mask - 1 {
							k := mbits.TrailingZeros64(mask)
							j := zigzag[k]
							b[j] = int32(c.v[k]) * int32(q[k])
							rows = max(rows, int(j)/8+1)
						}
					}
					d.writeBlock(&b, rows, p[((base+y)>>d.shift)*stride+(x>>d.shift):], stride)
				}
			}
		}
	}
	for i, s := range streams {
		rest := s.data[s.pos:]
		if eob[i] != 0 || s.n < 0 || s.n > 7 || len(rest) < 2 || rest[0] != 255 || rest[1] == 0 {
			return nil
		}
	}
	return dst
}

// DC scans are interleaved and include padding blocks at the image edges.
func (d *decoder) dcScan(s *bits, planes [3][]coefficients, cols int, refine bool, dc *[3]int32) bool {
	for i := range planes[1] {
		for k, id := range [...]int{0, 0, 0, 0, 1, 2} {
			j := i
			if id == 0 {
				j = 2*i + (k/2)*2*cols + k%2
			}
			v := &planes[id][j].v[0]
			if refine {
				*v |= int16(s.take(1))
			} else {
				size := s.symbol(&d.tables[min(id, 1)].dc)
				if size > 11 {
					return false
				}
				dc[id] += s.extend(size)
				if dc[id] < -16384 || dc[id] > 16383 {
					return false
				}
				*v = int16(dc[id] * 2)
			}
		}
		if s.n < 0 {
			return false
		}
	}
	return true
}

func (s *bits) take(n byte) int {
	if n == 0 || s.n < 0 {
		return 0
	}
	if s.n < int(n) {
		s.fill()
	}
	v := s.word >> (64 - n)
	s.word <<= n
	s.n -= int(n)
	return int(v)
}

func (c *coefficients) refine(s *bits, k int, delta int16) {
	if s.take(1) != 0 {
		if c.v[k] < 0 {
			delta = -delta
		}
		c.v[k] += delta
	}
}

func (c *coefficients) acScan(s *bits, h *huffman, spec string, eob *int) bool {
	k, end := int(spec[3]), int(spec[4])
	shift := spec[5] & 15
	if spec[5] < 16 {
		if *eob > 0 {
			*eob--
			return true
		}
		for k <= end {
			rs, value := s.acValue(h)
			run, size := int(rs>>4), rs&15
			if size == 0 && run != 15 {
				*eob = (1 << run) + s.take(byte(run)) - 1
				break
			}
			k += run
			if k > end || size > 10 {
				return false
			}
			if size != 0 {
				c.v[k] = int16(value << shift)
				c.used |= 1 << k
			}
			k++
		}
		return s.n >= 0
	}
	delta := int16(1) << shift
	for *eob == 0 && k <= end {
		rs := s.symbol(h)
		run, size := int(rs>>4), rs&15
		if size == 0 && run != 15 {
			*eob = 1<<run + s.take(byte(run))
			break
		}
		if size > 1 {
			return false
		}
		v := delta
		if size == 1 && s.take(1) == 0 {
			v = -v
		}
		// Only zeros count toward the run. Existing coefficients consume
		// refinement bits even when no new coefficient is introduced.
		for ; k <= end; k++ {
			if c.v[k] != 0 {
				c.refine(s, k, delta)
			} else if run == 0 {
				break
			} else {
				run--
			}
		}
		if k > end {
			return false
		}
		if size == 1 {
			c.v[k] = v
			c.used |= 1 << k
		}
		k++
	}
	if *eob != 0 {
		*eob--
		// All refinement scans in this progression end at coefficient 63.
		for mask := c.used & (^uint64(0) << k); mask != 0; mask &= mask - 1 {
			c.refine(s, mbits.TrailingZeros64(mask), delta)
		}
	}
	return s.n >= 0
}
