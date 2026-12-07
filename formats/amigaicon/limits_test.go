package amigaicon

import (
	"bytes"
	"encoding/binary"
	"image"
	"strings"
	"testing"
)

func TestDecodeRejectsOversizedCanvas(t *testing.T) {
	for _, tc := range []struct {
		name             string
		gadgetW, gadgetH uint16
		x, y             int16
	}{
		{"maximum gadget dimensions", 65535, 65535, 0, 0},
		{"just above pixel limit", 10000, 10001, 0, 0},
		{"negative position expands canvas", 1, 1, -10000, -10000},
		{"positive position expands canvas", 1, 1, 32767, 32767},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := smallClassicIcon()
			binary.BigEndian.PutUint16(data[12:14], tc.gadgetW)
			binary.BigEndian.PutUint16(data[14:16], tc.gadgetH)
			binary.BigEndian.PutUint16(data[78:80], uint16(tc.x))
			binary.BigEndian.PutUint16(data[80:82], uint16(tc.y))
			original := bytes.Clone(data)
			img, err := (Decoder{}).Decode(data)
			if err == nil || img != nil {
				t.Fatalf("Decode returned an image or no error: err=%v", err)
			}
			// Integer overflow and pixel-limit violations both describe the
			// invalid canvas dimensions, regardless of the target word size.
			if !strings.Contains(err.Error(), "image dimensions") {
				t.Fatalf("error=%q, want image dimensions error", err)
			}
			if !bytes.Equal(data, original) {
				t.Fatal("failed decode changed input")
			}
		})
	}
}

func TestDecodeAcceptsWideCanvasesWithinPixelLimit(t *testing.T) {
	for _, tc := range []struct {
		name          string
		gadgetW       uint16
		x             int16
		width, blackX int
	}{
		{"maximum gadget width", 65535, 0, 65535, 0},
		{"minimum signed position", 1, -32768, 32769, 0},
		{"maximum signed position", 1, 32767, 32768, 32767},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := smallClassicIcon()
			binary.BigEndian.PutUint16(data[12:14], tc.gadgetW)
			binary.BigEndian.PutUint16(data[78:80], uint16(tc.x))
			checkIconAndPNG(t, data, image.Rect(0, 0, tc.width, 1), map[image.Point]bool{
				{tc.blackX, 0}: true,
			})
		})
	}
}
