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

func TestIconPlaneSelectionAndConstantPlanes(t *testing.T) {
	// Source planes are assigned in order to the set bits of PlanePick;
	// PlaneOnOff supplies only unpicked destination bits.
	// https://wiki.amigaos.net/wiki/Intuition_Images#Picking_Bitplanes_for_Image_Display
	gray := color.NRGBA{149, 149, 149, 255}
	black := color.NRGBA{A: 255}
	white := color.NRGBA{255, 255, 255, 255}
	blue := color.NRGBA{59, 103, 162, 255}
	orange := color.NRGBA{255, 136, 0, 255}
	green := color.NRGBA{0, 170, 102, 255}
	purple := color.NRGBA{170, 51, 136, 255}
	yellow := color.NRGBA{255, 221, 85, 255}
	for _, tc := range []struct {
		name        string
		depth       uint16
		pick, onoff byte
		want        [4]color.NRGBA
	}{
		{"ordinary two planes", 2, 3, 0, [4]color.NRGBA{black, white, white, blue}},
		{"one plane mapped to bit one", 1, 2, 0, [4]color.NRGBA{white, gray, gray, white}},
		{"constant bit above source depth", 1, 1, 2, [4]color.NRGBA{blue, white, white, blue}},
		{"picked bits ignore onoff", 1, 1, 3, [4]color.NRGBA{blue, white, white, blue}},
		{"nonadjacent planes", 2, 5, 2, [4]color.NRGBA{blue, purple, purple, yellow}},
		{"shifted planes", 2, 6, 1, [4]color.NRGBA{blue, green, green, yellow}},
		{"unused source plane", 2, 1, 2, [4]color.NRGBA{blue, white, white, blue}},
		{"constant color", 1, 0, 4, [4]color.NRGBA{orange, orange, orange, orange}},
		{"highest destination bit", 2, 0x82, 1, [4]color.NRGBA{blue, black, black, blue}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := smallClassicIcon()[:98]
			binary.BigEndian.PutUint16(data[12:14], 2)
			binary.BigEndian.PutUint16(data[14:16], 2)
			binary.BigEndian.PutUint16(data[82:84], 2)
			binary.BigEndian.PutUint16(data[84:86], 2)
			binary.BigEndian.PutUint16(data[86:88], tc.depth)
			data[92], data[93] = tc.pick, tc.onoff
			// Each plane has two word-aligned rows. The second plane's
			// pattern differs so using the wrong source plane is observable.
			data = append(data, 0x80, 0, 0x40, 0)
			if tc.depth == 2 {
				data = append(data, 0x40, 0, 0xc0, 0)
			}
			original := bytes.Clone(data)
			decoded, err := picsetgo.Decode(data)
			if err != nil {
				t.Fatal(err)
			}
			if decoded.Meta["depth"] != int(tc.depth) {
				t.Fatalf("source depth metadata=%v", decoded.Meta)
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
				if img.Bounds() != image.Rect(0, 0, 2, 2) {
					t.Fatalf("bounds=%v", img.Bounds())
				}
				for i, want := range tc.want {
					if got := color.NRGBAModel.Convert(img.At(i%2, i/2)); got != want {
						t.Errorf("pixel(%d,%d)=%v, want %v", i%2, i/2, got, want)
					}
				}
			}
			if !bytes.Equal(data, original) {
				t.Fatal("input changed")
			}
		})
	}
}

func TestIconRejectsMorePickedPlanesThanSourcePlanes(t *testing.T) {
	data := smallClassicIcon()
	data[92] = 3 // two picked planes, but only one stored
	if img, err := (Decoder{}).Decode(data); err == nil || img != nil {
		t.Fatalf("Decode=(%v,%v), want nil image and error", img, err)
	}
}
