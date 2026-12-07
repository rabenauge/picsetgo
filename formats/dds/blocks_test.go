package dds

import (
	"image"
	"image/color"
	"testing"
)

func TestDecodeDXT1MultipleBlocksAndClippedEdges(t *testing.T) {
	var blocks []byte
	for _, endpoint := range []uint16{0xf800, 0x07e0, 0x001f} {
		blocks = append(blocks, buildDXT1Block(endpoint, 0, [16]uint8{})...)
	}
	blocks = append(blocks, buildDXT1Block(0, 0, [16]uint8{3})...)
	img, err := (Decoder{}).Decode(buildDXT1DDS(5, 5, blocks))
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds() != image.Rect(0, 0, 5, 5) {
		t.Fatalf("bounds=%v", img.Bounds())
	}
	for y := 0; y < 5; y++ {
		for x := 0; x < 5; x++ {
			want := color.NRGBA{255, 0, 0, 255}
			switch {
			case x == 4 && y == 4:
				want = color.NRGBA{}
			case x == 4:
				want = color.NRGBA{0, 255, 0, 255}
			case y == 4:
				want = color.NRGBA{0, 0, 255, 255}
			}
			if got := color.NRGBAModel.Convert(img.Image.At(x, y)); got != want {
				t.Errorf("pixel(%d,%d)=%v, want %v", x, y, got, want)
			}
		}
	}
	// Even the clipped corner still needs a complete encoded block.
	if img, err := (Decoder{}).Decode(buildDXT1DDS(5, 5, blocks[:len(blocks)-1])); err == nil || img != nil {
		t.Fatalf("Decode accepted incomplete corner block: image=%v error=%v", img, err)
	}
}

func TestDecodeDXT1EqualEndpointsAllowTransparency(t *testing.T) {
	img, err := (Decoder{}).Decode(buildDXT1DDS(4, 1, buildDXT1Block(0x07e0, 0x07e0, [16]uint8{0, 1, 2, 3})))
	if err != nil {
		t.Fatal(err)
	}
	for x, want := range []color.NRGBA{{0, 255, 0, 255}, {0, 255, 0, 255}, {0, 255, 0, 255}, {}} {
		if got := color.NRGBAModel.Convert(img.Image.At(x, 0)); got != want {
			t.Errorf("pixel(%d,0)=%v, want %v", x, got, want)
		}
	}
}
