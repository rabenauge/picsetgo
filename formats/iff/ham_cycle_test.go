package iff

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"strings"
	"testing"

	"github.com/rabenauge/picsetgo"
)

func TestHAMCyclesRenderHeldColorFromEachRegisterPalette(t *testing.T) {
	for _, tc := range []struct {
		name   string
		planes int
		chunk  testChunk
		mask   byte
	}{
		{"HAM6 CRNG mask", 6, testChunk{"CRNG", []byte{0, 0, 0x0a, 0xab, 0, 1, 0, 1}}, maskHasMask},
		{"HAM8 CCRT transparent code", 8, ccrtForTest(1, 0, 1, 0, 100000), maskHasTransparent},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const w, h = 3, 2
			dataBits := tc.planes - 2
			select1 := 1
			blueMax := (2 << dataBits) - 1
			redMax := (3 << dataBits) - 1
			greenZero := 3 << dataBits
			var body []byte
			for y, commands := range [][]int{{select1, blueMax, greenZero}, {redMax, select1, greenZero}} {
				row := make([]byte, 2*tc.planes)
				for x, v := range commands {
					setPixelValue(row, 2, tc.planes, x, v)
				}
				if tc.mask == maskHasMask {
					row = append(row, []byte{0x60, 0xa0}[y], 0)
				}
				body = append(body, row...)
			}
			// One ByteRun1 literal crosses the row boundary. Both rows include a
			// hidden register load whose RGB must propagate into the next pixel.
			body = append([]byte{byte(len(body) - 1)}, body...)
			cmap := []byte{17, 34, 51, 68, 85, 102}
			data := makeIFFBitmapForTestWithChunks(t, "ILBM", w, h, tc.planes, tc.mask, 1, camgHAM, 1, cmap, []testChunk{tc.chunk}, body)
			img, err := (Decoder{}).Decode(data)
			if err != nil {
				t.Fatal(err)
			}
			if len(img.Frames) != 2 {
				t.Fatalf("got %d frames, want 2", len(img.Frames))
			}
			if got, _ := img.Meta["colorCycles"].([]map[string]any); len(got) != 1 {
				t.Fatalf("cycle metadata %v", got)
			}
			cfg, err := DecodeConfig(bytes.NewReader(data))
			if err != nil || cfg.ColorModel != color.NRGBAModel || img.ColorModel() != cfg.ColorModel {
				t.Fatalf("masked HAM model config %v, image %v, err %v", cfg.ColorModel, img.ColorModel(), err)
			}
			want := [2][w * h]color.NRGBA{
				{{68, 85, 102, 0}, {68, 85, 255, 255}, {68, 0, 255, 255}, {255, 34, 51, 255}, {68, 85, 102, 0}, {68, 0, 102, 255}},
				{{17, 34, 51, 0}, {17, 34, 255, 255}, {17, 0, 255, 255}, {255, 85, 102, 255}, {17, 34, 51, 0}, {17, 0, 51, 255}},
			}
			gifBytes, err := picsetgo.EncodeGIF(img)
			if err != nil {
				t.Fatal(err)
			}
			g, err := gif.DecodeAll(bytes.NewReader(gifBytes))
			if err != nil {
				t.Fatal(err)
			}
			animBytes, err := picsetgo.EncodeBytes(img, "anim", nil)
			if err != nil {
				t.Fatal(err)
			}
			anim, err := (ANIMDecoder{}).Decode(animBytes)
			if err != nil {
				t.Fatal(err)
			}
			if len(g.Image) != 2 || len(anim.Frames) != 2 {
				t.Fatalf("GIF frames %d, ANIM frames %d", len(g.Image), len(anim.Frames))
			}
			for i, f := range img.Frames {
				if f.Delay != 10 || g.Delay[i] != 10 || anim.Frames[i].Delay != 10 {
					t.Fatalf("frame %d delays %d, %d, %d cs", i, f.Delay, g.Delay[i], anim.Frames[i].Delay)
				}
				for pos, c := range want[i] {
					x, y := pos%w, pos/w
					if got := color.NRGBAModel.Convert(f.Image.At(x, y)); got != c {
						t.Fatalf("frame %d pixel (%d,%d) = %v, want %v", i, x, y, got, c)
					}
					if i == 0 && color.NRGBAModel.Convert(img.At(x, y)) != c {
						t.Fatalf("base pixel (%d,%d) = %v, want %v", x, y, img.At(x, y), c)
					}
					for stage, frame := range map[string]image.Image{"GIF": g.Image[i], "ANIM": anim.Frames[i].Image} {
						if got := color.RGBAModel.Convert(frame.At(x, y)); got != color.RGBAModel.Convert(c) {
							t.Fatalf("%s frame %d pixel (%d,%d) = %v, want %v", stage, i, x, y, got, c)
						}
					}
				}
			}
			img.Frames[0].Image.(*image.NRGBA).SetNRGBA(0, 0, color.NRGBA{})
			if img.At(0, 0) != want[0][0] || img.Frames[1].Image.At(0, 0) != want[1][0] {
				t.Fatal("editing frame 0 changed another raster")
			}
		})
	}
}

func TestHAMCycleRejectsFramesOverByteLimit(t *testing.T) {
	// A 4096x4096 HAM6 picture fits individually. Sixteen full-color
	// snapshots exceed the decoded byte limit even though the BODY is small.
	const size = 4096
	body := bytes.Repeat([]byte{0x81, 0}, (size/8)*6*size/128)
	data := makeIFFBitmapForTestWithChunks(t, "ILBM", size, size, 6, 0, 0, camgHAM, 1, nil,
		[]testChunk{{"CRNG", []byte{0, 0, 0x40, 0, 0, 1, 0, 15}}}, body)
	_, err := (Decoder{}).Decode(data)
	if err == nil || !strings.Contains(err.Error(), "limit") {
		t.Fatalf("over-budget HAM animation returned %v", err)
	}
}

func TestHAM8DRNGRotatesLiteralIntoHeldColor(t *testing.T) {
	// Virtual cells 80..82 contain register 42, a blended cell, and blue.
	// A forward step moves blue into the register, then the blend.
	cmap := make([]byte, 3*64)
	cmap[3*42] = 255
	body := make([]byte, 2*8)
	setPixelValue(body, 2, 8, 0, 42)
	setPixelValue(body, 2, 8, 1, 255) // modify green to full intensity
	drng := []byte{80, 82, 0x40, 0, 0, 1, 1, 1, 82, 0, 0, 255, 80, 42}
	data := makeIFFBitmapForTestWithChunks(t, "ILBM", 2, 1, 8, 0, 0, camgHAM, 0, cmap,
		[]testChunk{{"DRNG", drng}}, body)
	img, err := (Decoder{}).Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(img.Frames) != 3 {
		t.Fatalf("got %d frames, want 3", len(img.Frames))
	}
	for i, want := range []color.NRGBA{{255, 255, 0, 255}, {0, 255, 255, 255}, {127, 255, 127, 255}} {
		if got := color.NRGBAModel.Convert(img.Frames[i].Image.At(1, 0)); got != want {
			t.Fatalf("frame %d held pixel = %v, want %v", i, got, want)
		}
	}
}
