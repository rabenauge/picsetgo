package main

import (
	"bytes"
	"image/color"
	"image/gif"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCLIConvertsIFFANIMToAnimatedGIF(t *testing.T) {
	for _, explicit := range []bool{false, true} {
		name := "inferred-from-extension"
		if explicit {
			name = "explicit-format"
		}
		t.Run(name, func(t *testing.T) {
			input := filepath.Join("..", "..", "testimgs", "iff", "anim5_transparent.iff")
			output := filepath.Join(t.TempDir(), "animation.gif")
			args := []string{"-o", output, input}
			if explicit {
				args = append([]string{"-format", "gif"}, args...)
			}
			stdout, stderr, code := runCLI(t, args...)
			if code != 0 || stderr != "" || !strings.Contains(stdout, "format=anim width=8 height=2") {
				t.Fatalf("exit=%d stdout=%s stderr=%s", code, stdout, stderr)
			}
			data, err := os.ReadFile(output)
			if err != nil {
				t.Fatal(err)
			}
			g, err := gif.DecodeAll(bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}
			if len(g.Image) != 3 {
				t.Fatalf("frames=%d, want 3", len(g.Image))
			}
			for i, frame := range g.Image {
				if g.Delay[i] != []int{20, 10, 5}[i] {
					t.Fatalf("frame%d delay=%d", i, g.Delay[i])
				}
				want := color.NRGBA{R: 200, G: 50, B: 100, A: 255}
				if i == 2 {
					want = color.NRGBA{R: 25, G: 75, B: 225, A: 255}
				}
				if got := color.NRGBAModel.Convert(frame.At(i, 0)); got != want {
					t.Fatalf("frame%d pixel=%v, want %v", i, got, want)
				}
				if _, _, _, alpha := frame.At(7, 0).RGBA(); alpha != 0 {
					t.Fatalf("frame%d lost background transparency", i)
				}
			}
		})
	}
}
