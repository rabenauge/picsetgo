package amigaicon

import (
	"encoding/binary"
	"errors"
	"image/color"
	"os"
	"testing"

	"github.com/rabenauge/picsetgo"
)

func TestDecodeTestIcon(t *testing.T) {
	data, err := os.ReadFile("../../testimgs/amigaicon/amigaicon.info")
	if err != nil {
		t.Fatal(err)
	}
	img, err := Decoder{}.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if img.Format != "amigaicon" {
		t.Fatalf("format=%s", img.Format)
	}
	if img.Bounds().Dx() != 16 || img.Bounds().Dy() != 16 {
		t.Fatalf("bounds=%v", img.Bounds())
	}
	if img.Meta["depth"].(int) != 2 {
		t.Fatalf("meta=%v", img.Meta)
	}
}

func TestDecodePlaneMajorImageDataOnGadgetCanvas(t *testing.T) {
	data := make([]byte, 78+20+8)
	binary.BigEndian.PutUint16(data[0:2], diskObjectMagic)
	binary.BigEndian.PutUint16(data[2:4], diskObjectVersion)
	binary.BigEndian.PutUint16(data[gadgetWidthOffset:gadgetWidthOffset+2], 4)
	binary.BigEndian.PutUint16(data[gadgetHeightOffset:gadgetHeightOffset+2], 3)
	binary.BigEndian.PutUint32(data[gadgetRenderOffset:gadgetRenderOffset+4], 78)

	imageOff := 78
	binary.BigEndian.PutUint16(data[imageOff:imageOff+2], 1)    // LeftEdge
	binary.BigEndian.PutUint16(data[imageOff+2:imageOff+4], 1)  // TopEdge
	binary.BigEndian.PutUint16(data[imageOff+4:imageOff+6], 2)  // Width
	binary.BigEndian.PutUint16(data[imageOff+6:imageOff+8], 2)  // Height
	binary.BigEndian.PutUint16(data[imageOff+8:imageOff+10], 2) // Depth
	binary.BigEndian.PutUint32(data[imageOff+10:imageOff+14], 98)
	data[imageOff+14] = 0x03 // PlanePick
	// The raw 2x2 bitmap fits, but the union with the gadget needs 4x3.
	if _, err := picsetgo.DecodeWithLimits(data, picsetgo.DecodeLimits{MaxDecodedBytes: 47}); !errors.Is(err, picsetgo.ErrDecodeLimit) {
		t.Errorf("gadget canvas: %v", err)
	}
	if _, err := picsetgo.DecodeWithLimits(data, picsetgo.DecodeLimits{MaxDecodedBytes: 48}); err != nil {
		t.Fatal(err)
	}

	copy(data[98:], []byte{
		0x40, 0x00, // plane 0, row 0: only x=1 set
		0x40, 0x00, // plane 0, row 1: only x=1 set
		0x00, 0x00, // plane 1, row 0: neither pixel set
		0xc0, 0x00, // plane 1, row 1: both pixels set
	})

	img, err := Decoder{}.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds().Dx() != 4 || img.Bounds().Dy() != 3 {
		t.Fatalf("bounds=%v", img.Bounds())
	}

	want := map[[2]int]color.RGBA{
		{0, 0}: {0x95, 0x95, 0x95, 0xff},
		{1, 1}: {0x95, 0x95, 0x95, 0xff},
		{2, 1}: {0x00, 0x00, 0x00, 0xff},
		{1, 2}: {0xff, 0xff, 0xff, 0xff},
		{2, 2}: {0x3b, 0x67, 0xa2, 0xff},
	}
	for xy, wantColor := range want {
		got := color.RGBAModel.Convert(img.Image.At(xy[0], xy[1])).(color.RGBA)
		if got != wantColor {
			t.Fatalf("pixel %v=%#v, want %#v", xy, got, wantColor)
		}
	}
}

func TestDecodeImageCanBeLargerThanGadget(t *testing.T) {
	data := make([]byte, 78+20+4)
	binary.BigEndian.PutUint16(data[0:2], diskObjectMagic)
	binary.BigEndian.PutUint16(data[2:4], diskObjectVersion)
	binary.BigEndian.PutUint16(data[gadgetWidthOffset:gadgetWidthOffset+2], 2)
	binary.BigEndian.PutUint16(data[gadgetHeightOffset:gadgetHeightOffset+2], 2)
	binary.BigEndian.PutUint32(data[gadgetRenderOffset:gadgetRenderOffset+4], 78)

	imageOff := 78
	binary.BigEndian.PutUint16(data[imageOff:imageOff+2], 1)    // LeftEdge
	binary.BigEndian.PutUint16(data[imageOff+2:imageOff+4], 1)  // TopEdge
	binary.BigEndian.PutUint16(data[imageOff+4:imageOff+6], 4)  // Width
	binary.BigEndian.PutUint16(data[imageOff+6:imageOff+8], 2)  // Height
	binary.BigEndian.PutUint16(data[imageOff+8:imageOff+10], 1) // Depth
	binary.BigEndian.PutUint32(data[imageOff+10:imageOff+14], 98)
	data[imageOff+14] = 0x01 // PlanePick

	copy(data[98:], []byte{
		0xf0, 0x00, // row 0: all four icon pixels set
		0x80, 0x00, // row 1: first icon pixel set
	})

	img, err := Decoder{}.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds().Dx() != 5 || img.Bounds().Dy() != 3 {
		t.Fatalf("bounds=%v", img.Bounds())
	}

	want := map[[2]int]color.RGBA{
		{0, 0}: {0x95, 0x95, 0x95, 0xff},
		{1, 1}: {0x00, 0x00, 0x00, 0xff},
		{4, 1}: {0x00, 0x00, 0x00, 0xff},
		{2, 2}: {0x95, 0x95, 0x95, 0xff},
	}
	for xy, wantColor := range want {
		got := color.RGBAModel.Convert(img.Image.At(xy[0], xy[1])).(color.RGBA)
		if got != wantColor {
			t.Fatalf("pixel %v=%#v, want %#v", xy, got, wantColor)
		}
	}
}

func TestIconStorageLimits(t *testing.T) {
	b, err := os.ReadFile("../../testimgs/amigaicon/amigaicon.info")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := picsetgo.DecodeWithLimits(b, picsetgo.DecodeLimits{MaxDecodedBytes: 1}); !errors.Is(err, picsetgo.ErrDecodeLimit) {
		t.Fatal(err)
	}
	normal := makePNGIconTestImage(t, 2, 1, color.NRGBA{A: 110})
	selected := makePNGIconTestImage(t, 1, 2, color.NRGBA{A: 150})
	b = append(normal, selected...)
	if _, err := picsetgo.DecodeWithLimits(b, picsetgo.DecodeLimits{MaxDecodedBytes: 15}); !errors.Is(err, picsetgo.ErrDecodeLimit) {
		t.Fatal(err)
	}
	if _, err := picsetgo.DecodeWithLimits(b, picsetgo.DecodeLimits{MaxDecodedBytes: 16}); err != nil {
		t.Fatal(err)
	}
	if _, err := picsetgo.DecodeWithLimits(b, picsetgo.DecodeLimits{MaxHeight: 1}); !errors.Is(err, picsetgo.ErrDecodeLimit) {
		t.Fatal(err)
	}
}
