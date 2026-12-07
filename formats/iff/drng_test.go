package iff

import (
	"bytes"
	"image/color"
	"image/gif"
	"slices"
	"testing"

	"github.com/rabenauge/picsetgo"
)

func TestDRNGSparseVirtualRangeThroughGIF(t *testing.T) {
	// Cells 10..15 form a ring. Registers 3 and 1 occupy cells 11 and
	// 14. The RGB anchors in 13 and 15 also define the missing 10 and 12.
	palette := []byte{0, 0, 0, 84, 0, 0, 0, 0, 255, 12, 0, 0}
	for _, tc := range []struct {
		flags      byte
		reg3, reg1 []byte
	}{
		{1, []byte{12, 72, 132, 84, 36, 24}, []byte{84, 36, 24, 12, 72, 132}},
		{3, []byte{12, 24, 36, 84, 132, 72}, []byte{84, 132, 72, 12, 24, 36}},
	} {
		chunk := testChunk{"DRNG", []byte{10, 15, 0x10, 0, 0, tc.flags, 2, 2, 15, 132, 0, 0, 13, 36, 0, 0, 14, 1, 11, 3}}
		data := makeIFFBitmapForTestWithChunks(t, "ILBM", 3, 1, 2, 0, 0, 0, 0, palette, []testChunk{chunk}, []byte{0xc0, 0, 0xa0, 0})
		img, err := picsetgo.Decode(data)
		if err != nil {
			t.Fatal(err)
		}
		entries, _ := img.Meta["colorCycles"].([]map[string]any)
		if len(entries) != 1 || entries[0]["chunk"] != "DRNG" || entries[0]["low"] != 10 || entries[0]["high"] != 15 || entries[0]["rate"] != 4096 || entries[0]["active"] != true || entries[0]["reverse"] != (tc.flags == 3) {
			t.Fatalf("flags %d metadata = %v", tc.flags, entries)
		}
		out, err := picsetgo.EncodeGIF(img)
		if err != nil {
			t.Fatal(err)
		}
		g, err := gif.DecodeAll(bytes.NewReader(out))
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(g.Delay, []int{7, 6, 7, 7, 6, 7}) {
			t.Fatalf("GIF delays = %v", g.Delay)
		}
		for i, frame := range g.Image {
			want := []color.RGBA{{R: tc.reg3[i], A: 255}, {R: tc.reg1[i], A: 255}, {B: 255, A: 255}}
			for x, expected := range want {
				if got := color.RGBAModel.Convert(frame.At(x, 0)); got != expected {
					t.Fatalf("flags %d frame %d pixel %d = %v, want %v", tc.flags, i, x, got, expected)
				}
			}
		}
	}
}

func TestDRNGMixedCycleTiming(t *testing.T) {
	// The DRNG cells and CCRT limits are both 0..1, but DRNG targets
	// different registers. Both change at 1/15 s. CRNG changes at 1/30 s.
	chunks := []testChunk{
		{"DRNG", []byte{0, 1, 0x10, 0, 0, 1, 0, 2, 0, 5, 1, 3}},
		ccrtForTest(-1, 0, 1, 0, 66667),
		{"CRNG", []byte{0, 0, 0x20, 0, 0, 1, 6, 7}},
	}
	palette := []byte{0, 0, 0, 20, 0, 0, 40, 0, 0, 60, 0, 0, 80, 0, 0, 100, 0, 0, 120, 0, 0, 140, 0, 0}
	data := makeIFFBitmapForTestWithChunks(t, "PBM ", 3, 1, 8, 0, 0, 0, 0, palette, chunks, []byte{0, 5, 6, 0})
	img, err := picsetgo.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	want := [][4]int{{3, 0, 100, 120}, {4, 0, 100, 140}, {3, 20, 60, 120}, {3, 20, 60, 140}}
	if len(img.Frames) < len(want) {
		t.Fatalf("got %d frames", len(img.Frames))
	}
	for i, w := range want {
		f := img.Frames[i]
		got := [4]int{f.Delay}
		for x := 0; x < 3; x++ {
			got[x+1] = int(color.RGBAModel.Convert(f.Image.At(x, 0)).(color.RGBA).R)
		}
		if got != w {
			t.Fatalf("frame %d delay and red values = %v, want %v", i, got, w)
		}
	}
}

func TestDRNGNativePreservesOrderedRawChunksAndMask(t *testing.T) {
	chunks := []testChunk{
		{"DRNG", []byte{1, 2, 0x10, 0, 0, 1, 1, 1, 2, 255, 128, 16, 1, 1, 0xab}},
		ccrtForTest(0, 0, 1, 0, 100000), {"DRNG", []byte{0xb2}}, {"CRNG", []byte{0, 0, 0, 0, 0, 0, 0, 1}},
	}
	// Both palette entries start black. The last pixel uses register 1 under a mask.
	data := makeIFFBitmapForTestWithChunks(t, "ILBM", 3, 1, 1, maskHasMask, 0, 0, 0, []byte{0, 0, 0, 0, 0, 0}, chunks, []byte{0x60, 0, 0xc0, 0})
	img, err := picsetgo.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	clear(data)
	out, err := picsetgo.EncodeBytes(img, "ilbm", &picsetgo.EncodeOptions{FormatOptions: &picsetgo.ILBMEncodeOptions{Compression: "byterun1"}})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(out, animTestForm("ILBM", chunks...)[12:]) {
		t.Fatal("saved ILBM lost or reordered cycle chunks")
	}
	saved, err := picsetgo.Decode(out)
	if err != nil {
		t.Fatal(err)
	}
	if len(saved.Frames) != 2 {
		t.Fatalf("saved %d frames", len(saved.Frames))
	}
	for x, want := range []color.NRGBA{{A: 255}, {R: 255, G: 128, B: 16, A: 255}, {R: 255, G: 128, B: 16}} {
		if got := color.NRGBAModel.Convert(saved.Frames[1].Image.At(x, 0)); got != want {
			t.Fatalf("saved frame pixel %d = %v, want %v", x, got, want)
		}
	}
}

func TestDRNGInvalidRangesPreserveNativeBytes(t *testing.T) {
	chunks := []testChunk{
		{"DRNG", []byte{0, 1, 0x10, 0, 0, 1, 1, 1, 1}},                            // truncated arrays
		{"DRNG", []byte{0, 1, 0x10, 0, 0, 1, 1, 1, 0, 0, 0, 0, 0, 1}},             // duplicate cell
		{"DRNG", []byte{0, 1, 0x10, 0, 0, 1, 1, 1, 2, 0, 0, 0, 0, 1}},             // cell outside ring
		{"DRNG", []byte{0, 1, 0x10, 0, 0, 1, 1, 1, 1, 0, 0, 0, 0, 7}},             // register outside palette
		{"DRNG", []byte{0, 1, 0x10, 0, 0, 1, 2, 0, 0, 0, 0, 0, 1, 255, 255, 255}}, // no registers
		{"DRNG", []byte{0, 1, 0x10, 0, 0, 0, 0, 2, 0, 0, 1, 1}},                   // inactive
		{"DRNG", []byte{0, 1, 0, 0, 0, 1, 0, 2, 0, 0, 1, 1}},                      // zero rate
	}
	data := makeIFFBitmapForTestWithChunks(t, "ILBM", 1, 1, 1, 0, 0, 0, 0, []byte{0, 0, 0, 255, 255, 255}, chunks, []byte{0, 0})
	img, err := picsetgo.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(img.Frames) != 0 {
		t.Fatalf("decoded %d frames from invalid ranges", len(img.Frames))
	}
	out, err := picsetgo.EncodeBytes(img, "ilbm", nil)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(out, animTestForm("ILBM", chunks...)[12:]) {
		t.Fatal("lost native DRNG data")
	}
}
