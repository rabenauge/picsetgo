package openexr_test

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"math"
	"testing"

	"github.com/rabenauge/picsetgo/formats/openexr"
)

func attrOffset(data []byte, name, kind string) int {
	return bytes.Index(data, []byte(name+"\x00"+kind+"\x00")) + len(name) + len(kind) + 6
}

// Build PXR24 from literal difference-byte planes, using only standard zlib.
// Two rows make predictor resets observable; HALF/FLOAT check both layouts.
func TestPXR24LiteralPlanes(t *testing.T) {
	for _, kind := range []uint32{1, 2} {
		data, end := rawEXR([]rawChannel{{"Y", kind, []uint32{0, 0}}}, -3, 7)
		data = data[:end]
		data[attrOffset(data, "compression", "compression")] = 5
		for _, name := range []string{"dataWindow", "displayWindow"} {
			off := attrOffset(data, name, "box2i")
			binary.LittleEndian.PutUint32(data[off+8:], 28) // width 32
			binary.LittleEndian.PutUint32(data[off+12:], 8)
		}
		var predicted []byte
		for row := 0; row < 2; row++ {
			if kind == 1 {
				hi := make([]byte, 32)
				hi[0] = 0x3c + byte(row)*4 // HALF 1 or 2
				predicted = append(predicted, hi...)
				predicted = append(predicted, make([]byte, 32)...)
			} else {
				hi, mid := make([]byte, 32), make([]byte, 32)
				hi[0], mid[0] = 0x3f, 0x80
				if row == 1 {
					hi[0], mid[0] = 0x40, 0
				}
				predicted = append(predicted, hi...)
				predicted = append(predicted, mid...)
				predicted = append(predicted, make([]byte, 32)...)
			}
		}
		var buf bytes.Buffer
		zw := zlib.NewWriter(&buf)
		if _, err := zw.Write(predicted); err != nil {
			t.Fatal(err)
		}
		if err := zw.Close(); err != nil {
			t.Fatal(err)
		}
		data = binary.LittleEndian.AppendUint64(data, uint64(end+8))
		data = binary.LittleEndian.AppendUint32(data, 7)
		data = binary.LittleEndian.AppendUint32(data, uint32(buf.Len()))
		data = append(data, buf.Bytes()...)
		img, err := (openexr.Decoder{}).Decode(data)
		if err != nil {
			t.Fatal(err)
		}
		raw := img.Image.(*openexr.FloatImage)
		for y := 0; y < 2; y++ {
			for x := 0; x < 32; x++ {
				r, g, b, a := raw.RGBAFloat32At(x, y)
				want := float32(y + 1)
				if r != want || g != want || b != want || a != 1 {
					t.Fatalf("type %d pixel %d,%d=%v", kind, x, y, [4]float32{r, g, b, a})
				}
			}
		}
	}
}

// Expand the hand-built 3x2 tiles to all mip/ripmap levels, with both rounding
// rules. Lower levels contain 99 so accidentally selecting them is observable.
func TestTileResolutionLevels(t *testing.T) {
	for _, mode := range []byte{1, 2} {
		for _, round := range []byte{0, 1} {
			original, end := tiledEXR()
			data := bytes.Clone(original[:end])
			data[attrOffset(data, "tiles", "tiledesc")+8] = mode | round<<4
			sizes := func(n int) []int {
				out := []int{n}
				for n > 1 {
					n = (n + int(round)) / 2
					out = append(out, n)
				}
				return out
			}
			widths, heights := sizes(3), sizes(2)
			if mode == 1 {
				for len(heights) < len(widths) {
					heights = append(heights, 1)
				}
			}
			var chunks [][]byte
			for ly, h := range heights {
				for lx, w := range widths {
					if mode == 1 && lx != ly {
						continue
					}
					for y := 0; y < h; y++ {
						for x := 0; x < (w+1)/2; x++ {
							cw := min(2, w-x*2)
							var chunk []byte
							for _, v := range []int{x, y, lx, ly, cw * 4} {
								chunk = binary.LittleEndian.AppendUint32(chunk, uint32(v))
							}
							for col := 0; col < cw; col++ {
								value := float32(99)
								if lx == 0 && ly == 0 {
									value = []float32{0, .5, 1, 2, 4, 8}[y*3+x*2+col]
								}
								chunk = binary.LittleEndian.AppendUint32(chunk, math.Float32bits(value))
							}
							chunks = append(chunks, chunk)
						}
					}
				}
			}
			offset := len(data) + 8*len(chunks)
			for _, chunk := range chunks {
				data = binary.LittleEndian.AppendUint64(data, uint64(offset))
				offset += len(chunk)
			}
			for _, chunk := range chunks {
				data = append(data, chunk...)
			}
			img, err := (openexr.Decoder{}).Decode(data)
			if err != nil {
				t.Fatalf("mode=%d rounding=%d: %v", mode, round, err)
			}
			r := img.ImportReport(data)
			if len(r.Findings) != 1 || r.Findings[0].Code != "tile_levels" {
				t.Fatal(r)
			}
			raw := img.Image.(*openexr.FloatImage)
			for i, want := range []float32{0, .5, 1, 2, 4, 8} {
				got, _, _, _ := raw.RGBAFloat32At(i%3, i/3)
				if got != want {
					t.Fatalf("mode=%d rounding=%d pixel%d=%g", mode, round, i, got)
				}
			}
		}
	}
}

func TestRejectEmptyPIZBitstream(t *testing.T) {
	data := fixture(t, "grad_half_piz")
	// Locate the first chunk through the independent wire-format header.
	pos := 8
	for data[pos] != 0 {
		pos += bytes.IndexByte(data[pos:], 0) + 1
		pos += bytes.IndexByte(data[pos:], 0) + 1
		n := int(binary.LittleEndian.Uint32(data[pos:]))
		pos += 4 + n
	}
	chunk := int(binary.LittleEndian.Uint64(data[pos+1:]))
	pos = chunk + 8
	lo, hi := int(binary.LittleEndian.Uint16(data[pos:])), int(binary.LittleEndian.Uint16(data[pos+2:]))
	pos += 4
	if lo <= hi {
		pos += hi - lo + 1
	}
	huff := pos + 4
	tableLen := int(binary.LittleEndian.Uint32(data[huff+8:]))
	binary.LittleEndian.PutUint32(data[huff+12:], 0)
	binary.LittleEndian.PutUint32(data[pos:], uint32(20+tableLen))
	binary.LittleEndian.PutUint32(data[chunk+4:], uint32(huff+20+tableLen-chunk-8))
	if img, err := (openexr.Decoder{}).Decode(data); err == nil || img != nil {
		t.Fatal("accepted empty PIZ bitstream")
	}
}
