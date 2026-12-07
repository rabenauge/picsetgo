package iff

import (
	"bytes"
	"image"
	"image/color"
	"os"
	"slices"
	"testing"

	"github.com/rabenauge/picsetgo"
)

func TestExportWholeHAMAnimation(t *testing.T) {
	data, err := os.ReadFile("../../testimgs/iff/Tie.iff")
	if err != nil {
		t.Fatal(err)
	}
	img, err := picsetgo.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	original, err := animILBMForms(bytes.Clone(data))
	if err != nil {
		t.Fatal(err)
	}
	clear(data)
	out, err := picsetgo.EncodeBytes(img, "anim", &picsetgo.EncodeOptions{Animation: picsetgo.AnimationAllFrames})
	if err != nil {
		t.Fatal(err)
	}
	saved, err := animILBMForms(out)
	if err != nil || len(saved) != 51 {
		t.Fatalf("got %d frames, error %v", len(saved), err)
	}
	reopened, err := picsetgo.Decode(out)
	if err != nil {
		t.Fatal(err)
	}
	for i, form := range saved {
		old, newChunks := exportChunks(t, original[i]), exportChunks(t, form)
		for _, id := range []string{"CAMG", "CMAP", "BMHD", "BODY", "DLTA", "ANHD"} {
			if !bytes.Equal(old[id], newChunks[id]) {
				t.Fatalf("frame %d changed %s", i, id)
			}
		}
		before, after := img.Frames[i], reopened.Frames[i]
		if before.Delay != after.Delay || !bytes.Equal(before.Image.(*image.RGBA).Pix, after.Image.(*image.RGBA).Pix) {
			t.Fatalf("frame %d timing or pixels differ", i)
		}
	}
}

func TestHAM8AnimationPaletteTimingAndEdits(t *testing.T) {
	palette := []byte{0, 0, 0, 21, 43, 67}
	body := make([]byte, 16)
	setPixelValue(body, 2, 8, 0, 1)
	base := makeIFFBitmapForTest(t, "ILBM", 1, 1, 8, camgHAM, 0, palette, body)
	last := animTestForm("ILBM", testChunk{"ANHD", animTestHeader(1, 6)}, testChunk{"CMAP", []byte{0, 0, 0, 33, 88, 120}}, testChunk{"DLTA", animTestDelta()})
	img, err := picsetgo.Decode(animTestFile(base, last))
	if err != nil {
		t.Fatal(err)
	}
	img.Frames[0].Delay = 20
	img.Meta["annotations"] = []string{"updated"}
	img.Meta["grabX"], img.Meta["grabY"] = -1, 0
	check := func() *picsetgo.Image {
		t.Helper()
		out, err := picsetgo.EncodeBytes(img, "anim", nil)
		if err != nil {
			t.Fatal(err)
		}
		got, err := picsetgo.Decode(out)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	got := check()
	if got.Meta["mode"] != "ham" || got.Meta["planes"] != 8 {
		t.Fatalf("lost HAM8 profile: %v", got.Meta)
	}
	if got.Frames[0].Delay != 20 || got.Frames[1].Delay != 10 {
		t.Fatalf("frame delays = %d, %d", got.Frames[0].Delay, got.Frames[1].Delay)
	}
	if got.Meta["grabX"] != -1 || !slices.Equal(got.Meta["annotations"].([]string), []string{"updated"}) {
		t.Fatalf("lost edited brush metadata: %v", got.Meta)
	}
	if got.Frames[1].Image.At(0, 0) != img.Frames[1].Image.At(0, 0) {
		t.Fatal("lost second frame's palette change")
	}
	want := color.RGBA{R: 31, G: 17, B: 25, A: 255}
	img.Frames[1].Image.(*image.RGBA).SetRGBA(0, 0, want)
	if actual := color.RGBAModel.Convert(check().Frames[1].Image.At(0, 0)); actual != want {
		t.Fatalf("saved stale pixel %v, want %v", actual, want)
	}
}

func TestExportWrappedHAMAnimation(t *testing.T) {
	bitmap := makeIFFBitmapForTestWithChunks(t, "ILBM", 1, 1, 6, 0, 0, camgHAM, 0, nil, []testChunk{{"ANNO", []byte("inner")}}, make([]byte, 12))
	wrapped := animTestForm("ILBM", testChunk{"FORM", bitmap[8:]}, testChunk{"ANNO", []byte("outer")})
	img, err := picsetgo.Decode(animTestFile(wrapped))
	if err != nil {
		t.Fatal(err)
	}
	img.Meta["annotations"] = []string{"edited"}
	img.Meta["grabX"], img.Meta["grabY"] = 2, 3
	img.Meta["xAspect"], img.Meta["yAspect"] = 4, 5
	data, err := picsetgo.EncodeBytes(img, "anim", nil)
	if err != nil {
		t.Fatal(err)
	}
	got, err := picsetgo.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if got.Meta["mode"] != "ham" || got.Meta["grabX"] != 2 || got.Meta["xAspect"] != 4 || got.Meta["annotations"].([]string)[0] != "edited" {
		t.Fatalf("wrapped frame metadata = %v", got.Meta)
	}
}
