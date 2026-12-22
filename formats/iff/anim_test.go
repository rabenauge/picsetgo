package iff

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"testing"

	"github.com/rabenauge/picsetgo"
)

func TestANIM7And8MixedFramesThroughGIF(t *testing.T) {
	base := makeILBMForTest(t, 16, 2, 1, 0, []byte{0, 0, 0, 255, 0, 0}, []byte{0, 0, 0, 0})
	// ANIM-7 changes the top row. ANIM-8 references the initial bitmap
	// two frames back and changes only the bottom row.
	seven := make([]byte, 64)
	binary.BigEndian.PutUint32(seven, 66)
	binary.BigEndian.PutUint32(seven[32:], 64)
	seven = append(seven, 0x80, 0, 1, 0x81)
	eight := make([]byte, 64)
	binary.BigEndian.PutUint32(eight, 64)
	eight = append(eight, 0, 2, 0, 1, 0x80, 1, 0, 1)
	frame := func(op byte, delta []byte) []byte {
		header := animTestHeader(0, 6)
		header[0] = op
		return animTestForm("ILBM", testChunk{"ANHD", header}, testChunk{"DLTA", delta})
	}
	img, err := picsetgo.Decode(animTestFile(base, frame(7, seven), frame(8, eight)))
	if err != nil {
		t.Fatal(err)
	}
	data, err := picsetgo.EncodeGIF(img)
	if err != nil {
		t.Fatal(err)
	}
	animation, err := gif.DecodeAll(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if len(animation.Image) != 3 {
		t.Fatalf("got %d frames, want 3", len(animation.Image))
	}
	for i, img := range animation.Image {
		for y := range 2 {
			for x := range 16 {
				want := color.RGBA{A: 255}
				if i == 1 && x == 0 && y == 0 || i == 2 && x == 15 && y == 1 {
					want.R = 255
				}
				if got := color.RGBAModel.Convert(img.At(x, y)); got != want {
					t.Fatalf("frame %d at (%d,%d) = %v, want %v", i, x, y, got, want)
				}
			}
		}
		if animation.Delay[i] != 10 {
			t.Fatalf("frame %d delay = %d, want 10 cs", i, animation.Delay[i])
		}
	}
}

func animTestForm(kind string, chunks ...testChunk) []byte {
	data := append([]byte("FORM\x00\x00\x00\x00"), kind...)
	for _, chunk := range chunks {
		data = append(data, chunk.id...)
		data = binary.BigEndian.AppendUint32(data, uint32(len(chunk.payload)))
		data = append(data, chunk.payload...)
		if len(chunk.payload)%2 != 0 {
			data = append(data, 0)
		}
	}
	binary.BigEndian.PutUint32(data[4:8], uint32(len(data)-8))
	return data
}

func animTestFile(forms ...[]byte) []byte {
	chunks := make([]testChunk, len(forms))
	for i, form := range forms {
		chunks[i] = testChunk{"FORM", form[8:]}
	}
	return animTestForm("ANIM", chunks...)
}

func animTestHeader(interleave byte, ticks uint32) []byte {
	header := make([]byte, 40)
	header[0] = 5
	binary.BigEndian.PutUint32(header[14:18], ticks)
	header[18] = interleave
	return header
}

func animTestDelta(streams ...[]byte) []byte {
	delta := make([]byte, 64)
	for plane, stream := range streams {
		if len(stream) == 0 {
			continue
		}
		binary.BigEndian.PutUint32(delta[plane*4:plane*4+4], uint32(len(delta)))
		delta = append(delta, stream...)
	}
	return delta
}

func TestANIM5DeltaOperationsAndPlanes(t *testing.T) {
	palette := []byte{0, 0, 0, 255, 0, 0, 0, 255, 0, 0, 0, 255}
	base := makeILBMForTest(t, 16, 4, 2, 0, palette, make([]byte, 16))
	delta := animTestDelta(
		[]byte{3, 1, 0, 2, 0x80, 0x81, 0x40, 1, 0x84, 0x80, 0x40, 0x20, 0x10},
		[]byte{1, 0, 4, 0x80, 0},
	)
	next := animTestForm("ILBM", testChunk{"ANHD", animTestHeader(1, 1)}, testChunk{"DLTA", delta})
	data := animTestFile(base, next)
	original := bytes.Clone(data)
	got, err := (ANIMDecoder{}).Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(data, original) {
		t.Fatal("Decode mutated input")
	}
	if got.Format != "anim" || len(got.Frames) != 2 || got.Bounds() != image.Rect(0, 0, 16, 4) {
		t.Fatalf("format=%s bounds=%v frames=%d", got.Format, got.Bounds(), len(got.Frames))
	}
	if got.Frames[0].Delay != 10 || got.Frames[1].Delay != 2 {
		t.Fatalf("delays=%d,%d", got.Frames[0].Delay, got.Frames[1].Delay)
	}
	if got.Meta["animationOperation"] != 5 || got.Meta["frameCount"] != 2 {
		t.Fatalf("metadata=%v", got.Meta)
	}
	// Every pixel is checked, including unchanged areas and the first frame.
	for i, frame := range got.Frames {
		for y := 0; y < 4; y++ {
			for x := 0; x < 16; x++ {
				want := color.NRGBA{A: 255}
				if i == 1 {
					if x == 0 {
						want = color.NRGBA{0, 255, 0, 255}
						if y == 1 || y == 2 {
							want = color.NRGBA{0, 0, 255, 255}
						}
					}
					if x == 8+y || (x == 1 && y == 3) {
						want = color.NRGBA{255, 0, 0, 255}
					}
				}
				if pixel := color.NRGBAModel.Convert(frame.Image.At(x, y)); pixel != want {
					t.Errorf("frame %d pixel(%d,%d)=%v, want %v", i, x, y, pixel, want)
				}
			}
		}
	}
}

func TestANIM5XORUsesInterleavedReference(t *testing.T) {
	body := []byte{0x40, 0x88, 0xa5, 0x22, 0x3c, 0xa5, 0x5a, 0xf0}
	base := makeILBMForTest(t, 16, 4, 1, 0, nil, body)
	// The intervening frame clears both byte columns with ordinary set runs.
	cleared := animTestForm("ILBM", testChunk{"ANHD", animTestHeader(1, 1)},
		testChunk{"DLTA", animTestDelta([]byte{1, 0, 4, 0, 1, 0, 4, 0})})
	header := animTestHeader(2, 1)
	binary.BigEndian.PutUint32(header[20:24], 2)
	delta := animTestDelta([]byte{
		3, 1, 0, 2, 0xf0, 0x81, 0x6a, // skip one row, repeat twice, one literal
		1, 0x84, 0xff, 0, 0x55, 0x0f, // four literals
	})
	data := animTestFile(base, cleared, animTestForm("ILBM", testChunk{"ANHD", header}, testChunk{"DLTA", delta}))
	original := bytes.Clone(data)
	got, err := (ANIMDecoder{}).Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(original, data) || len(got.Frames) != 3 {
		t.Fatalf("input changed or unexpected frame count %d", len(got.Frames))
	}
	c, err := picsetgo.OpenCollectionBytes(data)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if c.Len() != 3 {
		t.Fatal(c.Entries())
	}
	for i, want := range [][]byte{body, make([]byte, 8), {0x40, 0x77, 0x55, 0x22, 0xcc, 0xf0, 0x30, 0xff}} {
		frame := got.Frames[i].Image.(*image.Paletted)
		selected, err := c.Decode(i)
		if err != nil || len(selected.Frames) != 0 {
			t.Fatal(i, err)
		}
		for y := range 4 {
			for x := range 16 {
				if selected.At(x, y) != frame.At(x, y) {
					t.Fatalf("selected frame %d differs at %d,%d", i, x, y)
				}
			}
		}
		for y := range 4 {
			for x := range 16 {
				bit := (want[y*2+x/8] >> (7 - x%8)) & 1
				if actual := frame.ColorIndexAt(x, y); actual != bit {
					t.Fatalf("frame %d pixel (%d,%d) = %d, want %d", i, x, y, actual, bit)
				}
			}
		}
	}
}

func TestANIM5DPaintBrushXORLoop(t *testing.T) {
	base := makeILBMForTest(t, 8, 1, 1, 0, nil, []byte{0x80, 0})
	header := animTestHeader(1, 1)
	binary.BigEndian.PutUint32(header[20:24], 4)
	// DPaint brushes XOR adjacent frames and use a final delta back to frame zero.
	delta := animTestForm("ILBM", testChunk{"ANHD", header},
		testChunk{"DLTA", animTestDelta([]byte{1, 0x81, 0xc0, 0})})
	got, err := (ANIMDecoder{}).Decode(animTestFile(base, delta, delta))
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Frames) != 3 {
		t.Fatalf("frames = %d, want 3", len(got.Frames))
	}
	for i, active := range []int{0, 1, 0} {
		frame := got.Frames[i].Image.(*image.Paletted)
		for x := range 8 {
			if (frame.ColorIndexAt(x, 0) == 1) != (x == active) {
				t.Fatalf("frame %d pixel %d, want only pixel %d set", i, x, active)
			}
		}
	}
}

func TestANIM5InterleaveAndPalettePersistence(t *testing.T) {
	for _, tc := range []struct {
		interleave     byte
		ticks          uint32
		sourceX, delay int
	}{
		{0, 0, 0, 10}, // Zero selects the default two-frame interleave.
		{1, 2, 1, 3},
		{2, 3, 0, 5},
		{3, 60, 0, 100}, // A reference before frame zero falls back to frame zero.
	} {
		t.Run(fmt.Sprintf("interleave=%d", tc.interleave), func(t *testing.T) {
			base := makeILBMForTest(t, 8, 1, 1, 0, []byte{0, 0, 0, 255, 0, 0}, []byte{0x80, 0})
			changed := animTestForm("ILBM",
				testChunk{"ANHD", animTestHeader(1, 1)},
				testChunk{"CMAP", []byte{0, 0, 0, 0, 0, 255}},
				testChunk{"DLTA", animTestDelta([]byte{1, 0x81, 0x40, 0})},
			)
			unchanged := animTestForm("ILBM", testChunk{"ANHD", animTestHeader(tc.interleave, tc.ticks)}, testChunk{"DLTA", animTestDelta()})
			got, err := (ANIMDecoder{}).Decode(animTestFile(base, changed, unchanged))
			if err != nil {
				t.Fatal(err)
			}
			if len(got.Frames) != 3 {
				t.Fatalf("frames=%d", len(got.Frames))
			}
			if got.Frames[2].Delay != tc.delay {
				t.Fatalf("delay=%d, want %d", got.Frames[2].Delay, tc.delay)
			}
			for i, frame := range got.Frames {
				for x := 0; x < 8; x++ {
					want := color.NRGBA{A: 255}
					activeX := []int{0, 1, tc.sourceX}[i]
					if x == activeX {
						want = color.NRGBA{0, 0, 255, 255}
						if i == 0 {
							want = color.NRGBA{255, 0, 0, 255}
						}
					}
					if pixel := color.NRGBAModel.Convert(frame.Image.At(x, 0)); pixel != want {
						t.Errorf("frame %d pixel %d=%v, want %v", i, x, pixel, want)
					}
				}
			}
		})
	}
}
