package pvr

import (
	"crypto/sha256"
	"fmt"
	"image"
	"testing"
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
		decodePVRTC(img, data, tc.wordWidth, false)
		if got := fmt.Sprintf("%x", sha256.Sum256(img.Pix)); got != tc.digest {
			t.Errorf("%d-wide words: got %s want %s", tc.wordWidth, got, tc.digest)
		}
	}
}
