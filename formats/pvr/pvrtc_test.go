package pvr

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"image"
	"testing"

	"github.com/rabenauge/picsetgo/internal/pvrtc"
)

// Golden RGBA digests from Imagination's Native SDK PVRTDecompressPVRTC.
// Non-uniform words exercise endpoint interpolation, twiddled placement,
// checkerboard modulation across word edges, and punch-through alpha.
func TestPVRTCReference(t *testing.T) {
	for _, tc := range []struct {
		wordWidth, w, h int
		digest          string
	}{
		{8, 32, 16, "c4e2d0fde34647596cd0903f4188a8e8ad06b11981beff62caf3b3475be0db83"},
		{4, 32, 16, "5148a908892db2407abecad8abb0e03739497463bd1ee394e21333c59edea0f8"},
		{8, 4, 2, "88af78c85af6db4fdba255afebbdb5c22896b54b830ad6602a5478dc56f73cf2"},
		{4, 2, 2, "f7f340257793e16b81afdab7308cb2e93ebfe747356124278b2d8977106ccd89"},
	} {
		w, h := tc.w, tc.h
		data := make([]byte, 8*max(2, w/tc.wordWidth)*max(2, h/4))
		state := uint32(42)
		for i := range data {
			state = 1664525*state + 1013904223
			data[i] = byte(state >> 24)
		}
		img := image.NewNRGBA(image.Rect(0, 0, w, h))
		format := pvrtc.V1_4BPP
		if tc.wordWidth == 8 {
			format = pvrtc.V1_2BPP
		}
		decodePVRTC(img, data, format, false)
		if got := fmt.Sprintf("%x", sha256.Sum256(img.Pix)); got != tc.digest {
			t.Errorf("%d-wide words: got %s want %s", tc.wordWidth, got, tc.digest)
		}
	}
}

// Full RGBA8888 output from PVRTexToolCLI 4.17, using -f r8g8b8a8,ubn,lRGB.
// The mixed words exercise both opacity modes, hard edges and neighboring
// modulation codes. The local-only case forces every 4bpp region into palette mode.
func TestPVRTC2Reference(t *testing.T) {
	for _, tc := range []struct {
		id                uint64
		w, h, payloadSize int
		localOnly         bool
		digest            string
	}{
		{4, 32, 16, 128, false, "3e1346ffd60c4521b49d7f78710dbc7049b2c229d3abf040c4508d5a6992b8e7"},
		{5, 32, 16, 256, false, "ab79f4cd118820221777c88591f2aa3e9e596467b6ee0f0ac83fadf83a6413a3"},
		{5, 32, 16, 256, true, "d531f40beef5d52272a339d28796bc770e4f07e69af4d72467730bd5d7e634f9"},
		{4, 15, 9, 48, false, "b2c8d793a66dc8a8249ead3c26134445ec1e25b49dc9e6730dd7c428db1db1f3"},
		{5, 15, 9, 96, false, "e0f871eb2d72701002b27d38d2ed3afd1e2d1bfcbab610c936142005a7b00b04"},
		{4, 3, 2, 8, false, "6f5ea238102e7da6feb65ef17745a18ab6d15777dca54ff7000f8a4dddee0f60"},
		{5, 3, 2, 8, false, "b9c788e9a8f7f140e3689e2f3999ea0284f5bfcc6ccadc9a2cfd20cee4ce6004"},
	} {
		raw := make([]byte, tc.payloadSize)
		state := uint32(42)
		for i := range raw {
			state = 1664525*state + 1013904223
			raw[i] = byte(state >> 24)
		}
		if tc.localOnly {
			for i := 0; i < len(raw); i += 8 {
				raw[i+4] |= 1
				raw[i+5] |= 0x80
			}
		}
		legacyID, depth := uint32(0x1c), uint32(4)
		if tc.id == 4 {
			legacyID, depth = 0x1d, 2
		}
		for _, data := range [][]byte{
			pvr3Sample(binary.LittleEndian, tc.id, tc.w, tc.h, nil, raw),
			legacySample(binary.LittleEndian, tc.w, tc.h, legacyID, depth, 0, [4]uint32{}, raw),
		} {
			img, err := (Decoder{}).Decode(data)
			if err != nil {
				t.Fatal(err)
			}
			got := fmt.Sprintf("%x", sha256.Sum256(img.Image.(*image.NRGBA).Pix))
			if got != tc.digest {
				t.Errorf("format %d, %dx%d, local=%t: got %s, want %s", tc.id, tc.w, tc.h, tc.localOnly, got, tc.digest)
			}
			if _, err := (Decoder{}).Decode(data[:len(data)-1]); err == nil {
				t.Error("accepted a partial final word")
			}
		}
	}
}
