package iff

import (
	"bytes"
	"image"
	"image/color"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/rabenauge/picsetgo"
)

func TestIFFBitmapDecodersAvoidExtraFullRasters(t *testing.T) {
	const width, height = 1024, 1024
	const frameWidth, frameHeight, frameCount = 256, 256, 96
	for _, tc := range []struct {
		name        string
		data        []byte
		decode      func([]byte) (*picsetgo.Image, error)
		outputBytes uint64
	}{
		{
			"ByteRun1 PBM",
			makeIFFBitmapForTest(t, "PBM ", width, height, 8, 0, 1, nil, bytes.Repeat([]byte{0x81, 42}, width*height/128)),
			PBMDecoder{}.Decode,
			width * height,
		},
		{
			"ACBM",
			makeIFFBitmapForTest(t, "ACBM", width, height, 8, 0, 0, nil, make([]byte, width*height)),
			ACBMDecoder{}.Decode,
			width * height,
		},
		{
			"ANIM-5",
			longANIMForTest(t, frameWidth, frameHeight, frameCount),
			ANIMDecoder{}.Decode,
			frameWidth * frameHeight * frameCount,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var before, after runtime.MemStats
			runtime.ReadMemStats(&before)
			img, err := tc.decode(tc.data)
			runtime.ReadMemStats(&after)
			if err != nil || img == nil || img.Bounds().Empty() {
				t.Fatalf("decode returned %v, %v", img, err)
			}
			// Returned animation frames also own their individual palettes.
			limit := tc.outputBytes + max(512*1024, tc.outputBytes/4)
			allocated := after.TotalAlloc - before.TotalAlloc
			t.Logf("allocated %d bytes for %d output pixel bytes", allocated, tc.outputBytes)
			if allocated > limit {
				t.Errorf("allocated %d bytes, want at most %d including output", allocated, limit)
			}
		})
	}
}

func TestPBMCompressedPaddedRowsAndMask(t *testing.T) {
	for _, masking := range []byte{maskNone, maskHasMask, maskHasTransparent} {
		var raw []byte
		for y := range 2 {
			raw = append(raw, byte(1+3*y), byte(2+3*y), byte(3+3*y), 0xee)
			if masking == maskHasMask {
				raw = append(raw, byte(0xa0>>y), 0)
			}
		}
		compressed := append([]byte{byte(len(raw) - 1)}, raw...)
		plain := makeIFFBitmapForTestWithMasking(t, "PBM ", 3, 2, 8, masking, 2, 0, 0, nil, raw)
		encoded := makeIFFBitmapForTestWithMasking(t, "PBM ", 3, 2, 8, masking, 2, 0, 1, nil, compressed)
		want, err := (PBMDecoder{}).Decode(plain)
		if err != nil {
			t.Fatal(err)
		}
		got, err := (PBMDecoder{}).Decode(encoded)
		if err != nil || !reflect.DeepEqual(got.Image, want.Image) {
			t.Fatalf("masking %d: compressed pixels differ, error %v", masking, err)
		}
	}
}

func TestANIM5KeepsBitplanesAcrossBranchingReferences(t *testing.T) {
	for _, compression := range []byte{0, 1} {
		body := []byte{0x80, 0}
		if compression == 1 {
			body = append([]byte{1}, body...)
		}
		base := makeIFFBitmapForTest(t, "ILBM", 8, 1, 1, 0, compression, nil, body)
		frame := func(interleave, value byte) []byte {
			delta := animTestDelta()
			if value != 0 {
				delta = animTestDelta([]byte{1, 0x81, value, 0})
			}
			return animTestForm("ILBM", testChunk{"ANHD", animTestHeader(interleave, 1)}, testChunk{"DLTA", delta})
		}
		data := animTestFile(base, frame(1, 0x40), frame(1, 0x20), frame(3, 0), frame(3, 0), frame(3, 0x10), frame(4, 0))
		original := bytes.Clone(data)
		got, err := (ANIMDecoder{}).Decode(data)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(data, original) || len(got.Frames) != 7 {
			t.Fatalf("input changed or wrong frame count %d", len(got.Frames))
		}
		for i, active := range []int{0, 1, 2, 0, 1, 3, 2} {
			frame := got.Frames[i].Image.(*image.Paletted)
			for x := range 8 {
				if (frame.ColorIndexAt(x, 0) == 1) != (x == active) {
					t.Fatalf("compression %d: frame %d, pixel %d differs", compression, i, x)
				}
			}
		}
	}
}

func TestANIMReportsBadDeltaBeforeLaterBadFrame(t *testing.T) {
	base := makeILBMForTest(t, 8, 1, 1, 0, nil, []byte{0, 0})
	badDelta := animTestForm("ILBM", testChunk{"ANHD", animTestHeader(1, 1)}, testChunk{"DLTA", []byte{0}})
	missingHeader := animTestForm("ILBM", testChunk{"DLTA", animTestDelta()})
	_, err := (ANIMDecoder{}).Decode(animTestFile(base, badDelta, missingHeader))
	if err == nil || !strings.Contains(err.Error(), "decode ANIM frame 1") {
		t.Fatalf("decode returned %v, want earlier delta error", err)
	}
}

func longANIMForTest(t *testing.T, width, height, count int) []byte {
	t.Helper()
	base := makeILBMForTest(t, width, height, 8, 0, nil, make([]byte, width*height))
	delta := animTestForm("ILBM", testChunk{"ANHD", animTestHeader(0, 1)}, testChunk{"DLTA", animTestDelta()})
	frames := make([][]byte, count)
	frames[0] = base
	for i := 1; i < count; i++ {
		frames[i] = delta
	}
	return animTestFile(frames...)
}

func TestILBMTruecolorGroupsPreserveEveryBitAndClip(t *testing.T) {
	for width := 1; width <= 17; width++ {
		const height = 2
		rowBytes := (width + 15) / 16 * 2
		const planes = 24
		rowStride := (planes + 1) * rowBytes
		body := make([]byte, rowStride*height)
		want := image.NewNRGBA(image.Rect(0, 0, width, height))
		for y := range height {
			row := body[y*rowStride:][:rowStride]
			for x := range width {
				c := color.NRGBA{R: byte(2 + x*67 + y), G: byte(3 + x*41 + y), B: byte(1 + x*37 + y)}
				setPixelValue(row, rowBytes, planes, x, int(c.R)|int(c.G)<<8|int(c.B)<<16)
				if (x+y)%3 != 0 {
					row[planes*rowBytes+x/8] |= 0x80 >> uint(x%8)
					c.A = 255
				}
				want.SetNRGBA(x, y, c)
			}
		}
		bitmap := makeIFFBitmapForTestWithMasking(t, "ILBM", width, height, planes, 1, 0, 0, 0, nil, body)
		got, err := (Decoder{}).Decode(bitmap)
		if err != nil || !bytes.Equal(got.Image.(*image.NRGBA).Pix, want.Pix) {
			t.Fatalf("width %d: pixels differ, error %v", width, err)
		}
	}
}

func TestIndexedILBMGroupsClipToRowWidth(t *testing.T) {
	const height = 2
	for planes := 1; planes <= 8; planes++ {
		for width := 1; width <= 17; width++ {
			rowBytes := (width + 15) / 16 * 2
			rowStride := rowBytes * planes
			body := make([]byte, rowStride*height)
			want := make([]byte, width*height)
			for i := range body {
				body[i] = byte(i*113 + 37)
			}
			for y := range height {
				for x := range width {
					want[y*width+x] = byte(pixelBits(body, y*rowStride, rowBytes, planes, x))
				}
			}
			got, err := (Decoder{}).Decode(makeILBMForTest(t, width, height, planes, 0, nil, body))
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got.Image.(*image.Paletted).Pix, want) {
				t.Fatalf("width %d, planes %d: palette indices differ", width, planes)
			}
		}
	}
}
