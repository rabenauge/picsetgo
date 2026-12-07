package amigaicon

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"testing"

	"github.com/rabenauge/picsetgo"
)

func checkIconAndPNG(t *testing.T, data []byte, bounds image.Rectangle, black map[image.Point]bool) {
	t.Helper()
	original := bytes.Clone(data)
	decoded, err := picsetgo.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if decoded.Format != "amigaicon" || decoded.Meta["width"] != bounds.Dx() || decoded.Meta["height"] != bounds.Dy() {
		t.Fatalf("format=%q metadata=%v", decoded.Format, decoded.Meta)
	}
	encoded, err := picsetgo.EncodePNG(decoded)
	if err != nil {
		t.Fatal(err)
	}
	exported, err := png.Decode(bytes.NewReader(encoded))
	if err != nil {
		t.Fatal(err)
	}
	for _, img := range []image.Image{decoded.Image, exported} {
		if img.Bounds() != bounds {
			t.Fatalf("bounds=%v, want %v", img.Bounds(), bounds)
		}
		for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
			for x := bounds.Min.X; x < bounds.Max.X; x++ {
				want := color.NRGBA{149, 149, 149, 255}
				if black[image.Pt(x, y)] {
					want = color.NRGBA{A: 255}
				}
				if got := color.NRGBAModel.Convert(img.At(x, y)); got != want {
					t.Fatalf("pixel(%d,%d)=%v, want %v", x, y, got, want)
				}
			}
		}
	}
	if !bytes.Equal(data, original) {
		t.Fatal("input changed")
	}
}

func TestIconSignedPositionsAndCanvasTranslation(t *testing.T) {
	for _, tc := range []struct {
		name             string
		x, y             int16
		gadgetW, gadgetH uint16
		bounds           image.Rectangle
		black            map[image.Point]bool
	}{
		{"positive position without gadget", 3, 2, 0, 0, image.Rect(0, 0, 2, 2), map[image.Point]bool{{0, 0}: true, {1, 1}: true}},
		{"negative position with gadget", -2, -1, 2, 3, image.Rect(0, 0, 4, 4), map[image.Point]bool{{0, 0}: true, {1, 1}: true}},
		{"mixed signs with gadget", 1, -1, 3, 2, image.Rect(0, 0, 3, 3), map[image.Point]bool{{1, 0}: true, {2, 1}: true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := append(smallClassicIcon(), 0x40, 0)
			binary.BigEndian.PutUint16(data[12:14], tc.gadgetW)
			binary.BigEndian.PutUint16(data[14:16], tc.gadgetH)
			binary.BigEndian.PutUint16(data[78:80], uint16(tc.x))
			binary.BigEndian.PutUint16(data[80:82], uint16(tc.y))
			binary.BigEndian.PutUint16(data[82:84], 2)
			binary.BigEndian.PutUint16(data[84:86], 2)
			checkIconAndPNG(t, data, tc.bounds, tc.black)
		})
	}
}

func TestIconWordAlignedRowsAndPadding(t *testing.T) {
	data := append(smallClassicIcon(), make([]byte, 6)...)
	binary.BigEndian.PutUint16(data[12:14], 17)
	binary.BigEndian.PutUint16(data[14:16], 2)
	binary.BigEndian.PutUint16(data[82:84], 17)
	binary.BigEndian.PutUint16(data[84:86], 2)
	copy(data[98:], []byte{
		0x80, 0x01, 0xff, 0xff, // x=0,15,16 plus all unused padding bits
		0x40, 0x00, 0x7f, 0xff, // x=1, with x=16 clear despite set padding
	})
	checkIconAndPNG(t, data, image.Rect(0, 0, 17, 2), map[image.Point]bool{
		{0, 0}: true, {15, 0}: true, {16, 0}: true, {1, 1}: true,
	})
}
