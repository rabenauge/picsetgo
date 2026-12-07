package gif

import (
	"bytes"
	"fmt"
	"image"
	"strings"
	"testing"
)

func TestGIFRejectsOversizedLogicalScreen(t *testing.T) {
	data := makeGIFFixture(t, gifFixture{
		screen: image.Pt(10001, 10000), frame: image.Rect(0, 0, 1, 1), pixels: []byte{0},
	})
	img, err := (Decoder{}).Decode(data)
	if err == nil || img != nil || !strings.Contains(err.Error(), "pixel limit") {
		t.Fatalf("Decode = %p, %v, want logical screen pixel limit error", img, err)
	}
}

func TestGIFRejectsExcessFrames(t *testing.T) {
	data := makeGIFFixture(t, gifFixture{
		screen: image.Pt(1, 1), frame: image.Rect(0, 0, 1, 1), pixels: []byte{0},
	})
	frames := bytes.Repeat(data[19:len(data)-1], 4097)
	tooMany := append(bytes.Clone(data[:19]), frames...)
	tooMany = append(tooMany, 0x3b)
	img, err := (Decoder{}).Decode(tooMany)
	if err == nil || img != nil || !strings.Contains(err.Error(), "frame count") {
		t.Fatalf("Decode = %p, %v, want frame count limit error", img, err)
	}
}

func TestGIFFramePixelLimitCountsPartialFrames(t *testing.T) {
	data := makeGIFFixture(t, gifFixture{
		screen: image.Pt(4, 5), frame: image.Rect(1, 2, 3, 4), pixels: []byte{0, 1, 0, 1},
		localPalette: true, blockSize: 1,
		extensions: []byte{0x21, 0xfe, 1, 0x2c, 0},
	})
	frame := data[19 : len(data)-1]
	animation := append(bytes.Clone(data[:19]), bytes.Repeat(frame, 2)...)
	animation = append(animation, 0x3b)
	if err := checkAnimationLimits(animation, 2, 8); err != nil {
		t.Fatalf("two 4-pixel frames within the limit: %v", err)
	}
	if err := checkAnimationLimits(animation, 2, 7); err == nil || !strings.Contains(err.Error(), "total frame pixels") {
		t.Fatalf("two 4-pixel frames beyond a 7-pixel limit: %v", err)
	}
}

func TestGIFRejectsTruncatedFrames(t *testing.T) {
	data := makeGIFFixture(t, gifFixture{
		screen: image.Pt(3, 3), frame: image.Rect(1, 1, 3, 3), pixels: []byte{0, 1, 1, 0},
		localPalette: true, blockSize: 1,
		extensions: []byte{0x21, 0xfe, 2, 'a', 'b', 0, 0x21, 0xf9, 4, 1, 5, 0, 1, 0},
	})
	// Every prefix through the missing image-data terminator is incomplete.
	// The tolerant parser deliberately stops after the first complete frame,
	// so it does not require the final GIF trailer.
	for n := 0; n < len(data)-1; n++ {
		t.Run(fmt.Sprintf("prefix=%d", n), func(t *testing.T) {
			if img, err := (Decoder{}).Decode(data[:n]); err == nil || img != nil {
				t.Fatalf("Decode accepted incomplete prefix: image=%v error=%v", img, err)
			}
			d := tolerantDecoder{r: bytes.NewReader(data[:n])}
			if img, _, err := d.decodeFirstFrame(); err == nil || img != nil {
				t.Fatalf("tolerant parser accepted incomplete prefix: image=%v error=%v", img, err)
			}
		})
	}
}

func TestGIFRejectsMalformedBlocks(t *testing.T) {
	basic := gifFixture{screen: image.Pt(2, 2), frame: image.Rect(0, 0, 2, 2), pixels: []byte{0, 1, 1, 0}}
	valid := makeGIFFixture(t, basic)
	changed := func(offset int, value byte) []byte {
		data := bytes.Clone(valid)
		data[offset] = value
		return data
	}
	noPalette := changed(10, 0)
	noPalette = append(noPalette[:13], noPalette[19:]...)
	invalidPixel := basic
	// Extra decoded data makes the public decoder invoke the tolerant parser;
	// the invalid palette index must still be rejected in that path.
	invalidPixel.pixels = []byte{0, 2, 1, 0, 0}
	badControl := basic
	badControl.extensions = []byte{0x21, 0xf9, 4, 0, 0, 0, 0, 1}
	cases := []struct {
		name    string
		data    []byte
		message string
	}{
		{"invalid signature", changed(0, 'X'), "not a GIF image"},
		{"unknown block", append(bytes.Clone(valid[:19]), 0x7f), "unknown block type"},
		{"trailer without frame", append(bytes.Clone(valid[:19]), 0x3b), "missing image data"},
		{"frame wider than screen", changed(6, 1), "frame bounds larger than image bounds"},
		{"frame taller than screen", changed(8, 1), "frame bounds larger than image bounds"},
		{"no palette", noPalette, "no color table"},
		{"small LZW code size", changed(29, 1), "pixel size in decode out of range"},
		{"large LZW code size", changed(29, 9), "pixel size in decode out of range"},
		{"invalid palette index with excess data", makeGIFFixture(t, invalidPixel), "invalid pixel value"},
		{"invalid graphic control terminator", makeGIFFixture(t, badControl), "invalid graphic control extension block terminator"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if img, err := (Decoder{}).Decode(tc.data); err == nil || img != nil {
				t.Fatalf("Decode = (%v, %v), want nil image and error", img, err)
			}
			// Also validate the compatibility parser directly: the standard parser
			// rejects most of these before the public API can reach the fallback.
			d := tolerantDecoder{r: bytes.NewReader(tc.data)}
			img, _, err := d.decodeFirstFrame()
			if err == nil || img != nil {
				t.Fatalf("tolerant parser = (%v, %v), want nil image and error", img, err)
			}
			if !strings.Contains(err.Error(), tc.message) {
				t.Fatalf("tolerant error=%q, want %q", err, tc.message)
			}
		})
	}
}
