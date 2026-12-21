package iff

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	stdgif "image/gif"
	"testing"

	"github.com/rabenauge/picsetgo"
)

func TestILBMMultipleColorCyclesThroughGIF(t *testing.T) {
	// Six adjacent pixels use palette indices 0..5. Each bitplane row is
	// word-aligned; the palette ranges 1..2 and 3..5 cycle independently.
	body := []byte{0x54, 0, 0x30, 0, 0x0c, 0}
	cmap := []byte{
		0, 0, 0, // 0: black, outside both ranges
		255, 0, 0, // 1: red
		0, 255, 0, // 2: green
		0, 0, 255, // 3: blue
		255, 255, 0, // 4: yellow
		255, 0, 255, // 5: magenta
	}
	data := makeIFFBitmapForTestWithChunks(t, "ILBM", 6, 1, 3, 0, 0, 0, 0, cmap, []testChunk{
		{id: "CRNG", payload: []byte{0, 0, 0x40, 0, 0, 1, 1, 2}}, // forward, length 2
		{id: "CRNG", payload: []byte{0, 0, 0x40, 0, 0, 3, 3, 5}}, // reverse, length 3
		{id: "CRNG", payload: []byte{0, 0, 0x40, 0, 0, 0, 1, 2}}, // inactive
		{id: "CRNG", payload: []byte{0, 0, 0x40, 0, 0, 1, 6, 7}}, // outside palette
	}, body)
	original := bytes.Clone(data)
	if _, err := picsetgo.DecodeWithLimits(data, picsetgo.DecodeLimits{MaxDecodedBytes: 41}); !errors.Is(err, picsetgo.ErrDecodeLimit) {
		t.Fatalf("six index frames plus source: %v", err)
	}
	if _, err := picsetgo.DecodeWithLimits(data, picsetgo.DecodeLimits{MaxDecodedBytes: 42}); err != nil {
		t.Fatal(err)
	}
	if im, err := picsetgo.DecodePreviewBytes(t.Context(), data, picsetgo.PreviewOptions{MaxDecodedBytes: 24}); err != nil || len(im.Frames) != 0 {
		t.Fatal(err)
	}

	decoded, err := (Decoder{}).Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if decoded.Bounds() != image.Rect(0, 0, 6, 1) {
		t.Fatalf("bounds = %v", decoded.Bounds())
	}
	if cycles, ok := decoded.Meta["colorCycles"].([]map[string]any); !ok || len(cycles) != 4 {
		t.Fatalf("colorCycles metadata = %v", decoded.Meta["colorCycles"])
	}
	if len(decoded.Frames) != 6 { // lcm(2, 3)
		t.Fatalf("frame count = %d, want 6", len(decoded.Frames))
	}

	black := color.NRGBA{A: 255}
	red := color.NRGBA{R: 255, A: 255}
	green := color.NRGBA{G: 255, A: 255}
	blue := color.NRGBA{B: 255, A: 255}
	yellow := color.NRGBA{R: 255, G: 255, A: 255}
	magenta := color.NRGBA{R: 255, B: 255, A: 255}
	wantFrames := [][6]color.NRGBA{
		{black, red, green, blue, yellow, magenta},
		{black, green, red, yellow, magenta, blue},
		{black, red, green, magenta, blue, yellow},
		{black, green, red, blue, yellow, magenta},
		{black, red, green, yellow, magenta, blue},
		{black, green, red, magenta, blue, yellow},
	}
	for x, want := range wantFrames[0] {
		if got := color.NRGBAModel.Convert(decoded.Image.At(x, 0)); got != want {
			t.Fatalf("base pixel %d = %v, want %v", x, got, want)
		}
	}

	exported, err := picsetgo.EncodeGIF(decoded)
	if err != nil {
		t.Fatal(err)
	}
	roundtrip, err := stdgif.DecodeAll(bytes.NewReader(exported))
	if err != nil {
		t.Fatal(err)
	}
	if roundtrip.Config.Width != 6 || roundtrip.Config.Height != 1 || len(roundtrip.Image) != 6 {
		t.Fatalf("exported GIF screen = %dx%d, frames = %d", roundtrip.Config.Width, roundtrip.Config.Height, len(roundtrip.Image))
	}
	for frame, want := range wantFrames {
		if decoded.Frames[frame].Delay != 2 || roundtrip.Delay[frame] != 2 {
			t.Fatalf("frame %d delays = %d, %d, want 2", frame, decoded.Frames[frame].Delay, roundtrip.Delay[frame])
		}
		for stage, img := range map[string]image.Image{"decoded": decoded.Frames[frame].Image, "GIF": roundtrip.Image[frame]} {
			if img.Bounds() != image.Rect(0, 0, 6, 1) {
				t.Fatalf("%s frame %d bounds = %v", stage, frame, img.Bounds())
			}
			for x, expected := range want {
				if got := color.NRGBAModel.Convert(img.At(x, 0)); got != expected {
					t.Fatalf("%s frame %d pixel %d = %v, want %v", stage, frame, x, got, expected)
				}
			}
		}
	}
	if !bytes.Equal(data, original) {
		t.Fatal("decode or export changed input")
	}
}

func TestILBMColorCycleRatesThroughGIF(t *testing.T) {
	// Pixel 0 uses palette index 0, pixel 1 uses index 2. The first
	// pair rotates at 11.25 steps/second and the second at 7.5.
	data := makeIFFBitmapForTestWithChunks(t, "ILBM", 2, 1, 2, 0, 0, 0, 0,
		[]byte{255, 0, 0, 0, 255, 0, 0, 0, 255, 255, 255, 0}, []testChunk{
			{id: "CRNG", payload: []byte{0, 0, 0x0c, 0, 0, 1, 0, 1}},
			{id: "CRNG", payload: []byte{0, 0, 0x08, 0, 0, 1, 2, 3}},
		}, []byte{0, 0, 0x40, 0})
	img, err := (Decoder{}).Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := picsetgo.EncodeGIF(img)
	if err != nil {
		t.Fatal(err)
	}
	g, err := stdgif.DecodeAll(bytes.NewReader(encoded))
	if err != nil {
		t.Fatal(err)
	}
	red := color.RGBA{R: 255, A: 255}
	green := color.RGBA{G: 255, A: 255}
	blue := color.RGBA{B: 255, A: 255}
	yellow := color.RGBA{R: 255, G: 255, A: 255}
	want := []struct {
		start       int // centiseconds from the beginning of the loop
		left, right color.RGBA
	}{
		{0, red, blue}, {9, green, blue}, {13, green, yellow}, {18, red, yellow},
		{27, green, blue}, {36, red, blue}, {40, red, yellow}, {44, green, yellow},
	}
	if len(g.Image) != len(want) {
		t.Fatalf("GIF has %d frames, want %d", len(g.Image), len(want))
	}
	elapsed := 0
	for i, frame := range g.Image {
		left := color.RGBAModel.Convert(frame.At(0, 0))
		right := color.RGBAModel.Convert(frame.At(1, 0))
		if elapsed != want[i].start || left != want[i].left || right != want[i].right {
			t.Fatalf("frame %d at %d cs: got %v %v, want %+v", i, elapsed, left, right, want[i])
		}
		elapsed += g.Delay[i]
	}
	if elapsed != 53 {
		t.Fatalf("loop duration = %d cs, want 53", elapsed)
	}
}

func TestILBMFastColorCyclePreservesSlowerRangeTiming(t *testing.T) {
	// The upper pair rotates once per second (rate 273); the lower
	// pair rotates at ~200 steps/s, faster than GIF playback supports.
	data := makeIFFBitmapForTestWithChunks(t, "ILBM", 2, 1, 2, 0, 0, 0, 0,
		[]byte{255, 0, 0, 0, 255, 0, 0, 0, 255, 255, 255, 0}, []testChunk{
			{id: "CRNG", payload: []byte{0, 0, 0xd5, 0x55, 0, 1, 0, 1}},
			{id: "CRNG", payload: []byte{0, 0, 0x01, 0x11, 0, 1, 2, 3}},
		}, []byte{0, 0, 0x40, 0})
	img, err := (Decoder{}).Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	// Sample wall-clock playback, independent of how many faster changes
	// the encoder combines into a single displayable GIF interval.
	elapsed := 0
	before, after := 90, 110
	for _, frame := range img.Frames {
		if frame.Delay < 2 {
			t.Fatalf("unsupported GIF delay %d cs", frame.Delay)
		}
		end := elapsed + frame.Delay
		slow := color.RGBAModel.Convert(frame.Image.At(1, 0))
		if elapsed <= before && before < end && slow != (color.RGBA{B: 255, A: 255}) {
			t.Fatalf("slow range at %d cs = %v, want blue", before, slow)
		}
		if elapsed <= after && after < end && slow != (color.RGBA{R: 255, G: 255, A: 255}) {
			t.Fatalf("slow range at %d cs = %v, want yellow", after, slow)
		}
		elapsed = end
	}
	if elapsed <= after || len(img.Frames) > 120 {
		t.Fatalf("long cycle produced %d frames over %d cs", len(img.Frames), elapsed)
	}
}

func TestMaskedColorCyclesThroughGIF(t *testing.T) {
	// The four indices are 0, 1, 1, 2. Indices 0 and 1 are both red,
	// but only 1 cycles with index 2 (blue).
	cmap := []byte{255, 0, 0, 255, 0, 0, 0, 0, 255}
	cycles := []testChunk{{id: "CRNG", payload: []byte{0, 0, 0x40, 0, 0, 1, 1, 2}}}
	for _, tc := range []struct {
		form   string
		planes int
		row    []byte
	}{
		{"ILBM", 2, []byte{0x60, 0, 0x10, 0}},
		{"ACBM", 2, []byte{0x60, 0, 0x10, 0}},
		{"PBM ", 8, []byte{0, 1, 1, 2}},
	} {
		for _, mask := range []byte{maskHasMask, maskHasTransparent} {
			name := "transparent-index"
			body := bytes.Clone(tc.row)
			hidden := 3
			if mask == maskHasMask {
				name = "mask-plane"
				body = append(body, 0xd0, 0)
				hidden = 2
			}
			t.Run(tc.form+"/"+name, func(t *testing.T) {
				data := makeIFFBitmapForTestWithChunks(t, tc.form, 4, 1, tc.planes, mask, 2, 0, 0, cmap, cycles, body)
				// Four original indices, one RGBA still and two independent RGBA frames.
				if _, err := picsetgo.DecodeWithLimits(data, picsetgo.DecodeLimits{MaxDecodedBytes: 51}); !errors.Is(err, picsetgo.ErrDecodeLimit) {
					t.Errorf("masked cycle limit: %v", err)
				}
				if _, err := picsetgo.DecodeWithLimits(data, picsetgo.DecodeLimits{MaxDecodedBytes: 52}); err != nil {
					t.Fatal(err)
				}
				if im, err := picsetgo.DecodePreviewBytes(t.Context(), data, picsetgo.PreviewOptions{MaxDecodedBytes: 16}); err != nil || len(im.Frames) != 0 {
					t.Errorf("masked cycle preview: %v", err)
				}
				img, err := picsetgo.Decode(data)
				if err != nil {
					t.Fatal(err)
				}
				if len(img.Frames) != 2 {
					t.Fatalf("decoded %d frames, want 2", len(img.Frames))
				}
				encoded, err := picsetgo.EncodeGIF(img)
				if err != nil {
					t.Fatal(err)
				}
				g, err := stdgif.DecodeAll(bytes.NewReader(encoded))
				if err != nil {
					t.Fatal(err)
				}
				if len(g.Image) != 2 {
					t.Fatalf("GIF contains %d frames, want 2", len(g.Image))
				}
				red := color.RGBA{R: 255, A: 255}
				blue := color.RGBA{B: 255, A: 255}
				for i, want := range [][4]color.RGBA{{red, red, red, blue}, {red, blue, blue, red}} {
					want[hidden] = color.RGBA{}
					for _, frame := range []image.Image{img.Frames[i].Image, g.Image[i]} {
						for x, c := range want {
							if got := color.RGBAModel.Convert(frame.At(x, 0)); got != c {
								t.Fatalf("%T frame %d pixel %d = %v, want %v", frame, i, x, got, c)
							}
						}
					}
				}
			})
		}
	}
}
