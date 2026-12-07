package iff

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

func TestILBMByteRun1PacketsAcrossRows(t *testing.T) {
	// Two bytes of bitplane data plus two bytes of mask per row. A literal
	// packet starts on row zero and a repeat packet ends past the final row.
	literal := []byte{0x80, 0, 0x80, 0, 0x40, 0}
	compressed := append([]byte{0x80, 5}, literal...)
	compressed = append(compressed, 0xfa, 0xff)
	raw := append(bytes.Clone(literal), bytes.Repeat([]byte{0xff}, 6)...)
	makeBitmap := func(compression byte, body []byte) []byte {
		return makeIFFBitmapForTestWithMasking(t, "ILBM", 3, 3, 1, 1, 0, 0, compression, nil, body)
	}
	want, err := (Decoder{}).Decode(makeBitmap(0, raw))
	if err != nil {
		t.Fatal(err)
	}
	got, err := (Decoder{}).Decode(makeBitmap(1, compressed))
	if err != nil || !reflect.DeepEqual(got.Image, want.Image) {
		t.Fatalf("compressed bitmap differs from uncompressed, error %v", err)
	}
	_, err = (Decoder{}).Decode(makeBitmap(1, compressed[:len(compressed)-1]))
	if err == nil || !strings.Contains(err.Error(), "ByteRun1 repeat missing byte") {
		t.Fatalf("truncated packet error = %v", err)
	}
}

func TestILBMByteRun1UsesOnePlanarRow(t *testing.T) {
	const width, height = 1024, 1024
	data := solidByteRunILBM(width, height)
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	img, err := (Decoder{}).Decode(data)
	runtime.ReadMemStats(&after)
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds().Size() != image.Pt(width, height) {
		t.Fatalf("bounds = %v", img.Bounds())
	}
	const limit = width*height*4 + 1024*1024
	if allocated := after.TotalAlloc - before.TotalAlloc; allocated > limit {
		t.Errorf("allocated %d bytes, want at most %d including the output", allocated, limit)
	}
}

func BenchmarkILBMByteRun1(b *testing.B) {
	data := solidByteRunILBM(1024, 1024)
	b.ReportAllocs()
	for b.Loop() {
		if _, err := (Decoder{}).Decode(data); err != nil {
			b.Fatal(err)
		}
	}
}

func FuzzByteRun1Spans(f *testing.F) {
	f.Add([]byte{0x80, 5, 1, 2, 3, 4, 5, 6, 0xfa, 0xff}, uint8(12), uint8(4))
	f.Add([]byte{0x81, 0x33, 2, 0}, uint8(132), uint8(56))
	f.Fuzz(func(t *testing.T, encoded []byte, size, span uint8) {
		rle := byteRun1{encoded: encoded, expected: int(size)}
		whole := rle
		want, wantErr := whole.unpack()
		got := make([]byte, int(size))
		var err error
		for start := 0; start < len(got); {
			end := min(len(got), start+int(span)+1)
			if err = rle.expand(got[start:end], end-start); err != nil {
				break
			}
			start = end
		}
		if fmt.Sprint(err) != fmt.Sprint(wantErr) || err == nil && !bytes.Equal(got, want) {
			t.Fatalf("spanned decode gave %x, %v, want %x, %v", got, err, want, wantErr)
		}
	})
}

func solidByteRunILBM(width, height int) []byte {
	header := make([]byte, 20)
	binary.BigEndian.PutUint16(header, uint16(width))
	binary.BigEndian.PutUint16(header[2:], uint16(height))
	const planes = 24
	header[8] = planes
	header[10] = 1
	rasterBytes := ((width + 15) / 16) * 2 * planes * height
	body := bytes.Repeat([]byte{0x81, 0x33}, (rasterBytes+127)/128)
	return animTestForm("ILBM", testChunk{"BMHD", header}, testChunk{"BODY", body})
}
