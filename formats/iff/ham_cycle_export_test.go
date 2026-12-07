package iff

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"testing"

	"github.com/rabenauge/picsetgo"
)

func TestSaveHAMWithDRNG(t *testing.T) {
	// A literal blue and registers 0 and 1 form three virtual cells.
	drng := []byte{0, 2, 0x40, 0, 0, 1, 1, 2, 1, 0, 0, 255, 0, 0, 2, 1}
	for _, planes := range []int{6, 8} {
		// A short CMAP is sufficient for the registers selected by these commands.
		cmap := make([]byte, 6)
		cmap[0], cmap[4] = 255, 255
		body := make([]byte, 2*(planes+1))
		// Pixel 1 modifies blue while retaining register 0's red and green.
		setPixelValue(body, 2, planes, 1, (2<<(planes-2))-1)
		body[2*planes] = 0xc0
		input := makeIFFBitmapForTestWithChunks(t, "ILBM", 3, 1, planes, maskHasMask, 0, camgHAM, 0,
			cmap, []testChunk{{"DRNG", drng}}, body)
		img, err := picsetgo.Decode(input)
		if err != nil {
			t.Fatal(err)
		}
		clear(input)
		for _, compression := range []string{"none", "byterun1"} {
			data, err := picsetgo.EncodeBytes(img, "ilbm", &picsetgo.EncodeOptions{FormatOptions: &picsetgo.ILBMEncodeOptions{Compression: compression}})
			if err != nil {
				t.Fatal(err)
			}
			chunks := exportChunks(t, data)
			if !bytes.Equal(chunks["DRNG"], drng) || !bytes.Equal(chunks["CMAP"], cmap) || chunks["BMHD"][8] != byte(planes) || binary.BigEndian.Uint32(chunks["CAMG"]) != camgHAM {
				t.Fatalf("HAM%d lost display mode, cycle or registers", planes)
			}
			if compression == "none" && !bytes.Equal(chunks["BODY"], body) {
				t.Fatal("changed HAM commands or mask")
			}
			got, err := picsetgo.Decode(data)
			if err != nil {
				t.Fatal(err)
			}
			if len(got.Frames) != 3 || len(img.Frames) != 3 {
				t.Fatalf("HAM%d frames = %d, want 3", planes, len(got.Frames))
			}
			for i, f := range got.Frames {
				for x := range 3 {
					if f.Image.At(x, 0) != img.Frames[i].Image.At(x, 0) {
						t.Fatalf("HAM%d frame %d pixel %d changed", planes, i, x)
					}
				}
			}
		}
		changed := image.NewNRGBA(img.Bounds())
		changed.SetNRGBA(0, 0, color.NRGBA{B: 255, A: 255})
		img.Image = changed
		var dst bytes.Buffer
		if err := picsetgo.Encode(&dst, img, "ilbm", nil); err == nil || dst.Len() != 0 {
			t.Fatalf("edited HAM commands: wrote %d, err=%v", dst.Len(), err)
		}
	}
}
