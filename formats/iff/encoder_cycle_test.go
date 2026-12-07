package iff

import (
	"bytes"
	"image"
	"image/color"
	"reflect"
	"testing"

	"github.com/rabenauge/picsetgo"
)

func TestILBMSaveColorCycles(t *testing.T) {
	// Indices 0 and 1 are both red. Only 1 cycles through the unused blue
	// and green registers. The second CRNG is inactive and carries extra flag bits.
	palette := []byte{255, 0, 0, 255, 0, 0, 0, 0, 255, 0, 255, 0}
	chunks := []testChunk{
		{id: "CRNG", payload: []byte{0, 0, 0x10, 0, 0, 3, 1, 3}},
		{id: "CRNG", payload: []byte{0, 0, 0x40, 0, 0, 8, 0, 1}},
	}
	for _, mask := range []byte{maskNone, maskHasMask, maskHasTransparent} {
		body := []byte{0x60, 0, 0, 0} // indices 0, 1, 1
		if mask == maskHasMask {
			body = append(body, 0xc0, 0)
		}
		data := makeIFFBitmapForTestWithChunks(t, "ILBM", 3, 1, 2, mask, 0, 0, 0, palette, chunks, body)
		src, err := picsetgo.Decode(data)
		if err != nil {
			t.Fatal(err)
		}
		for _, opts := range []*picsetgo.ILBMEncodeOptions{nil, {Compression: "byterun1"}, {ModeID: "ocs-indexed", Planes: 2}} {
			out, err := picsetgo.EncodeBytes(src, "ilbm", &picsetgo.EncodeOptions{FormatOptions: opts})
			if err != nil {
				t.Fatal(err)
			}
			got, err := picsetgo.Decode(out)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(src.Meta["colorCycles"], got.Meta["colorCycles"]) || len(got.Frames) != 3 {
				t.Fatalf("mask %d opts %+v: got cycles %v, frames %d", mask, opts, got.Meta["colorCycles"], len(got.Frames))
			}
			if !bytes.Equal(exportChunks(t, out)["CMAP"], palette) {
				t.Fatal("lost palette registers")
			}
			for i, frame := range got.Frames {
				if frame.Delay != src.Frames[i].Delay {
					t.Fatalf("frame %d delay %d", i, frame.Delay)
				}
				for x := 0; x < 3; x++ {
					if color.NRGBAModel.Convert(frame.Image.At(x, 0)) != color.NRGBAModel.Convert(src.Frames[i].Image.At(x, 0)) {
						t.Fatalf("mask %d frame %d pixel %d changed", mask, i, x)
					}
				}
			}
		}
		still, err := picsetgo.EncodeBytes(src, "ilbm", &picsetgo.EncodeOptions{Animation: picsetgo.AnimationFirstFrame})
		if err != nil {
			t.Fatal(err)
		}
		if exportChunks(t, still)["CRNG"] != nil {
			t.Fatal("explicit still contains a color cycle")
		}
	}
}

func TestILBMColorCycleSaveUsesEditedPixels(t *testing.T) {
	data := makeIFFBitmapForTestWithChunks(t, "ILBM", 2, 1, 1, maskHasTransparent, 0, 0, 0,
		[]byte{255, 0, 0, 0, 255, 0}, []testChunk{{id: "CRNG", payload: []byte{0, 0, 0x40, 0, 0, 1, 0, 1}}}, []byte{0x40, 0})
	src, err := picsetgo.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	clear(data) // decoded state must own its CRNG bytes
	img := src.Image.(*image.NRGBA)
	img.SetNRGBA(0, 0, color.NRGBA{G: 255, A: 255})
	img.SetNRGBA(1, 0, color.NRGBA{G: 255})
	out, err := picsetgo.EncodeBytes(src, "ilbm", nil)
	if err != nil {
		t.Fatal(err)
	}
	got, err := picsetgo.Decode(out)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Frames) != 2 || got.Meta["masking"] != int(maskHasMask) {
		t.Fatalf("frames %d meta %v", len(got.Frames), got.Meta)
	}
	for x := range 2 {
		if got.At(x, 0) != img.At(x, 0) {
			t.Fatalf("edited pixel %d lost", x)
		}
	}
	img.SetNRGBA(1, 0, color.NRGBA{B: 255, A: 255})
	var dst bytes.Buffer
	if err := picsetgo.Encode(&dst, src, "ilbm", nil); err == nil || dst.Len() != 0 {
		t.Fatalf("unrepresentable edit: wrote %d bytes, error %v", dst.Len(), err)
	}
}
