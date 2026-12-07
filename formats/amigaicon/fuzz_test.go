package amigaicon

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func FuzzDecodeColorIcon(f *testing.F) {
	f.Add(smallClassicIcon())
	f.Add(colorIconFixture(true, newIconToolTypes("IM1="), nil))
	f.Add(colorIconFixture(false, newIconToolTypes("IM2="), nil))
	f.Add(colorIconFixture(true, nil, tinyGlow()))
	f.Add(colorIconFixture(false, nil, glowForm(glowChunk("FACE", []byte{2, 1, 0, 0, 0, 11}), glowIMAG(0, 4, 2, 1, 1, 2, []byte{3, 0x1b, 255, 0x80}, []byte{0xfe, 0, 2, 20, 40, 60, 0xfb, 255}))))
	f.Add(colorIconFixture(true, newIconToolTypes("IM1="), tinyGlow()[:24]))
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 1<<20 {
			t.Skip()
		}
		// Keep legacy canvas expansion small as well as the color codecs.
		if len(data) >= 16 && (binary.BigEndian.Uint16(data[12:14]) > 256 || binary.BigEndian.Uint16(data[14:16]) > 256) {
			t.Skip()
		}
		for off := 78; off <= len(data)-20; off += 2 {
			if plausibleImage(data, off) {
				x, y := int(int16(binary.BigEndian.Uint16(data[off:]))), int(int16(binary.BigEndian.Uint16(data[off+2:])))
				if x < -128 || x > 128 || y < -128 || y > 128 {
					t.Skip()
				}
			}
		}
		original := bytes.Clone(data)
		img, err := (Decoder{}).Decode(data)
		if !bytes.Equal(data, original) {
			t.Fatal("decode changed input")
		}
		if err != nil {
			if img != nil {
				t.Fatal("image returned with error")
			}
			return
		}
		if img == nil || img.Bounds().Empty() || img.Format != "amigaicon" {
			t.Fatal("invalid successful decode")
		}
		if variant := img.Meta["variant"]; variant == "newicon" || variant == "glowicon" {
			if len(img.Frames) != 0 {
				t.Fatal("icon states treated as animation")
			}
		}
	})
}
