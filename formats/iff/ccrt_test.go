package iff

import (
	"bytes"
	"encoding/binary"
	"image/color"
	"image/gif"
	"math"
	"reflect"
	"testing"

	"github.com/rabenauge/picsetgo"
)

func ccrtForTest(direction int16, low, high byte, seconds, micros int32) testChunk {
	b := binary.BigEndian.AppendUint16(nil, uint16(direction))
	b = append(b, low, high)
	b = binary.BigEndian.AppendUint32(b, uint32(seconds))
	b = binary.BigEndian.AppendUint32(b, uint32(micros))
	return testChunk{"CCRT", append(b, 0, 0)}
}

func TestCCRTPlaybackThroughGIF(t *testing.T) {
	for _, tc := range []struct {
		direction int16
		reds      [3]byte
	}{{1, [3]byte{0, 85, 170}}, {-1, [3]byte{0, 170, 85}}} {
		chunk := ccrtForTest(tc.direction, 0, 2, 1, 125000)
		data := makeIFFBitmapForTestWithChunks(t, "ILBM", 1, 1, 2, 0, 0, 0, 0, []byte{0, 0, 0, 85, 0, 0, 170, 0, 0}, []testChunk{chunk}, []byte{0, 0, 0, 0})
		img, err := picsetgo.Decode(data)
		if err != nil {
			t.Fatal(err)
		}
		cycles, _ := img.Meta["colorCycles"].([]map[string]any)
		if len(cycles) != 1 || cycles[0]["chunk"] != "CCRT" || cycles[0]["seconds"] != 1 || cycles[0]["microseconds"] != 125000 || cycles[0]["direction"] != int(tc.direction) || cycles[0]["active"] != true {
			t.Fatalf("direction %d metadata = %v", tc.direction, cycles)
		}
		encoded, err := picsetgo.EncodeGIF(img)
		if err != nil {
			t.Fatal(err)
		}
		g, err := gif.DecodeAll(bytes.NewReader(encoded))
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(g.Delay, []int{113, 112, 113}) {
			t.Fatalf("direction %d delays = %v", tc.direction, g.Delay)
		}
		for i, frame := range g.Image {
			if got := color.NRGBAModel.Convert(frame.At(0, 0)).(color.NRGBA).R; got != tc.reds[i] {
				t.Fatalf("direction %d frame %d red = %d, want %d", tc.direction, i, got, tc.reds[i])
			}
		}
	}
}

func TestCCRTMixedTiming(t *testing.T) {
	// The left pixel cycles through three colors every 1/15 s. The right
	// pixel alternates between two colors every 1/10 s. Both repeat at 20 cs.
	chunks := []testChunk{ccrtForTest(1, 3, 4, 0, 100000), {"CRNG", []byte{0, 0, 0x10, 0, 0, 1, 0, 2}}}
	data := makeIFFBitmapForTestWithChunks(t, "PBM ", 2, 1, 8, 0, 0, 0, 0, []byte{0, 0, 0, 51, 0, 0, 102, 0, 0, 153, 0, 0, 204, 0, 0}, chunks, []byte{0, 3})
	img, err := picsetgo.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	want := [][3]int{{7, 0, 153}, {3, 102, 153}, {3, 102, 204}, {7, 51, 204}}
	if len(img.Frames) != len(want) {
		t.Fatalf("frames = %d, want %d", len(img.Frames), len(want))
	}
	for i, frame := range img.Frames {
		values := [3]int{frame.Delay, int(color.NRGBAModel.Convert(frame.Image.At(0, 0)).(color.NRGBA).R), int(color.NRGBAModel.Convert(frame.Image.At(1, 0)).(color.NRGBA).R)}
		if values != want[i] {
			t.Fatalf("frame %d delay and colors %v, want %v", i, values, want[i])
		}
	}
}

func TestCCRTSaveRetainsOrderedChunksAndMask(t *testing.T) {
	active := ccrtForTest(1, 1, 3, 0, 50000)
	active.payload = append(active.payload, 0xa5)
	chunks := []testChunk{active, {"CRNG", []byte{0, 0, 0x40, 0, 0, 0, 1, 2}}, ccrtForTest(0, 0, 3, 1, 0), {"CCRT", []byte{0x42}}}
	palette := []byte{255, 0, 0, 255, 0, 0, 0, 255, 0, 0, 0, 255}
	data := makeIFFBitmapForTestWithChunks(t, "ILBM", 3, 1, 2, maskHasMask, 0, 0, 0, palette, chunks, []byte{0x60, 0, 0, 0, 0xc0, 0})
	src, err := picsetgo.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	clear(data)
	out, err := picsetgo.EncodeBytes(src, "ilbm", &picsetgo.EncodeOptions{FormatOptions: &picsetgo.ILBMEncodeOptions{Compression: "byterun1"}})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(out, animTestForm("ILBM", chunks...)[12:]) {
		t.Fatal("native output lost or reordered cycle payloads")
	}
	img, err := picsetgo.Decode(out)
	if err != nil {
		t.Fatal(err)
	}
	if len(img.Frames) != 3 {
		t.Fatalf("frames = %d, want 3", len(img.Frames))
	}
	f := img.Frames[1].Image
	for x, want := range []color.NRGBA{{R: 255, A: 255}, {G: 255, A: 255}, {G: 255}} {
		if got := color.NRGBAModel.Convert(f.At(x, 0)); got != want {
			t.Fatalf("pixel %d = %v, want %v", x, got, want)
		}
	}
}

func TestCCRTInvalidFieldsAreInactive(t *testing.T) {
	chunks := []testChunk{ccrtForTest(0, 0, 1, 1, 0), ccrtForTest(2, 0, 1, 0, 1), ccrtForTest(1, 0, 1, -1, 1), ccrtForTest(-1, 0, 1, 1, -1), ccrtForTest(1, 0, 1, 0, 0)}
	data := makeIFFBitmapForTestWithChunks(t, "ILBM", 1, 1, 1, 0, 0, 0, 0, nil, chunks, []byte{0, 0})
	img, err := picsetgo.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	cycles, _ := img.Meta["colorCycles"].([]map[string]any)
	if len(cycles) != len(chunks) || len(img.Frames) != 0 {
		t.Fatalf("metadata %v, frames %d", cycles, len(img.Frames))
	}
	for _, c := range cycles {
		if c["active"] != false {
			t.Fatalf("unexpected active cycle: %v", c)
		}
	}
}

func TestCCRTLongHoldsAndTimingExtremes(t *testing.T) {
	for _, tc := range []struct {
		chunks     []testChunk
		wantFrames int
		wantDelays []int
	}{
		{[]testChunk{ccrtForTest(1, 0, 1, 0, 1), ccrtForTest(-1, 2, 3, 0, 2)}, 1, []int{2}},
		{[]testChunk{ccrtForTest(1, 0, 1, 655, 360000)}, 4, []int{65534, 2, 65534, 2}},
		{[]testChunk{ccrtForTest(1, 0, 1, 700, 0)}, 4, []int{65535, 4465, 65535, 4465}},
		{[]testChunk{ccrtForTest(1, 0, 1, math.MaxInt32, math.MaxInt32)}, 120, nil},
		{[]testChunk{ccrtForTest(1, 0, 1, math.MaxInt32, math.MaxInt32), ccrtForTest(-1, 2, 3, 0, 1)}, 120, nil},
	} {
		data := makeIFFBitmapForTestWithChunks(t, "ILBM", 1, 1, 2, 0, 0, 0, 0, nil, tc.chunks, []byte{0, 0, 0, 0})
		img, err := picsetgo.Decode(data)
		if err != nil {
			t.Fatal(err)
		}
		if len(img.Frames) != tc.wantFrames {
			t.Fatalf("frames %d, want %d", len(img.Frames), tc.wantFrames)
		}
		for i, f := range img.Frames {
			if f.Delay < 2 || f.Delay > 65535 || tc.wantDelays != nil && f.Delay != tc.wantDelays[i] {
				t.Fatalf("frame %d delay %d", i, f.Delay)
			}
		}
	}
}

func TestCCRTAndEquivalentCRNGRotateOnce(t *testing.T) {
	// A Graphicraft range and its closest Deluxe Paint rate describe the
	// same rotation. The CCRT interval retains the original 1.125 seconds.
	ccrt := ccrtForTest(1, 0, 2, 1, 125000)
	crng := testChunk{"CRNG", []byte{0, 0, 0, 243, 0, 3, 0, 2}}
	for _, chunks := range [][]testChunk{{crng, ccrt}, {ccrt, crng}} {
		data := makeIFFBitmapForTestWithChunks(t, "PBM ", 1, 1, 8, 0, 0, 0, 0, []byte{255, 0, 0, 0, 255, 0, 0, 0, 255}, chunks, []byte{0, 0})
		img, err := picsetgo.Decode(data)
		if err != nil {
			t.Fatal(err)
		}
		if len(img.Frames) != 3 || img.Frames[0].Delay != 113 || img.Frames[1].Image.At(0, 0) != (color.RGBA{G: 255, A: 255}) {
			t.Fatalf("duplicate range produced %v", img.Frames)
		}
	}
}
