package pcx

import (
	"bytes"
	"image"
	"runtime"
	"testing"
)

func TestDecodePCXRunLengths(t *testing.T) {
	const maxRun = 63
	data := makePCXHeader(5, 1, 8, 1, maxRun*(maxRun+1)/2, 1, nil)
	var want []byte
	for length := 1; length <= maxRun; length++ {
		value := byte(255 - length)
		data = append(data, 0xc0|byte(length), value)
		want = append(want, bytes.Repeat([]byte{value}, length)...)
	}
	img, err := (Decoder{}).Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(img.Image.(*image.Paletted).Pix, want) {
		t.Fatal("decoded indices differ from the encoded runs")
	}
}

func TestIndexedRLEContinuesAcrossRowsAndPadding(t *testing.T) {
	// Each three-pixel row has one padding byte. The first nonempty run
	// crosses the first row boundary and the last run extends past the raster.
	data := append(makePCXHeader(5, 1, 8, 1, 3, 2, nil), 0xc0, 99, 0xc5, 142, 17, 18, 0xc4, 33, 0x0c)
	data = append(data, makeVGAPalette()...)
	img, err := (Decoder{}).Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	paletted := img.Image.(*image.Paletted)
	for i, want := range []byte{142, 142, 142, 142, 17, 18} {
		if got := paletted.Pix[i]; got != want {
			t.Errorf("pixel %d = %d, want %d", i, got, want)
		}
	}
}

func TestDecodeRGB24KeepsOnlyOneIntermediateRow(t *testing.T) {
	const width, height = 1024, 1024
	data := solidPCX(width, height, 3)
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	img, err := (Decoder{}).Decode(data)
	runtime.ReadMemStats(&after)
	if err != nil {
		t.Fatal(err)
	}
	if got := img.Bounds().Size(); got != image.Pt(width, height) {
		t.Fatalf("size = %v", got)
	}
	const limit = width*height*4 + 1024*1024
	if allocated := after.TotalAlloc - before.TotalAlloc; allocated > limit {
		t.Errorf("RGB decode allocated %d bytes, want at most %d including the output", allocated, limit)
	}
}

func BenchmarkDecodePCX(b *testing.B) {
	const width, height = 2048, 2048
	for _, test := range []struct {
		name   string
		planes int
	}{{"indexed-8", 1}, {"rgb-24", 3}} {
		b.Run(test.name, func(b *testing.B) {
			data := solidPCX(width, height, test.planes)
			b.ReportAllocs()
			for b.Loop() {
				img, err := (Decoder{}).Decode(data)
				if err != nil {
					b.Fatal(err)
				}
				if got := img.Bounds().Size(); got != image.Pt(width, height) {
					b.Fatalf("size = %v", got)
				}
			}
		})
	}
}

func solidPCX(width, height, planes int) []byte {
	data := makePCXHeader(5, 1, 8, planes, width, height, nil)
	for remaining := width * height * planes; remaining > 0; {
		count := min(63, remaining)
		data = append(data, 0xc0|byte(count), 42)
		remaining -= count
	}
	return data
}
