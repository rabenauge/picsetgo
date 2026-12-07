package main

import (
	"image/color"
	"path/filepath"
	"testing"

	"github.com/rabenauge/picsetgo"
)

func TestCLIExportsGIFPlaybackToANIM(t *testing.T) {
	// The displayed frames distinguish background disposal (green or transparent)
	// from restoring the previous image behind an offset overlay.
	for _, tc := range []struct {
		name  string
		shown [4][3]string
	}{
		{"opaque", [4][3]string{{"RRRR", "RRRR", "RRRR"}, {"RRRR", "RYYR", "RRRR"}, {"BRRR", "BRRR", "RRRR"}, {"GRRR", "GRRR", "RRRK"}}},
		{"transparent", [4][3]string{{"R...", "....", "...."}, {"RY..", "....", "...."}, {"....", "..B.", "...."}, {"....", "....", "...G"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input := filepath.Join("..", "..", "testimgs", "gif", "disposal-"+tc.name+".gif")
			out := filepath.Join(t.TempDir(), "playback.anim")
			if _, stderr, code := runCLI(t, "-animation", "all", "-o", out, input); code != 0 {
				t.Fatalf("exit %d: %s", code, stderr)
			}
			img, err := picsetgo.DecodeFile(out)
			if err != nil {
				t.Fatal(err)
			}
			if img.Format != "anim" || len(img.Frames) != 4 {
				t.Fatalf("format=%q frames=%d", img.Format, len(img.Frames))
			}
			colors := map[rune]color.NRGBA{
				'.': {}, 'K': {0, 0, 0, 255}, 'R': {240, 20, 30, 255},
				'G': {20, 210, 40, 255}, 'B': {30, 60, 230, 255}, 'Y': {250, 220, 10, 255},
			}
			for i, rows := range tc.shown {
				for y, line := range rows {
					for x, symbol := range line {
						c := color.NRGBAModel.Convert(img.Frames[i].Image.At(x, y)).(color.NRGBA)
						if c.A == 0 {
							c = color.NRGBA{}
						}
						if c != colors[symbol] {
							t.Fatalf("frame %d at (%d,%d)=%v, want %v", i, x, y, c, colors[symbol])
						}
					}
				}
			}
		})
	}
}
