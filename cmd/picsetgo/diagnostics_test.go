package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCLIInfoJSON(t *testing.T) {
	for _, flags := range [][]string{{"-info-json"}, {"-info", "-info-json"}} {
		t.Run(strings.Join(flags, " "), func(t *testing.T) {
			input := ppmInput(t)
			output := filepath.Join(t.TempDir(), "must-not-exist.png")
			stdout, stderr, code := runCLI(t, append(flags, "-o", output, input)...)
			if code != 0 || stderr != "" {
				t.Fatalf("exit=%d stdout=%s stderr=%s", code, stdout, stderr)
			}
			// Unmarshal also rejects any progress lines or extra JSON documents.
			var info struct {
				Format     string         `json:"format"`
				Width      int            `json:"width"`
				Height     int            `json:"height"`
				FrameCount int            `json:"frameCount"`
				Meta       map[string]any `json:"meta"`
				Warnings   []string       `json:"warnings"`
			}
			if err := json.Unmarshal([]byte(stdout), &info); err != nil {
				t.Fatal(err)
			}
			if info.Format != "ppm" || info.Width != 2 || info.Height != 1 || info.FrameCount != 1 || info.Meta == nil || info.Warnings == nil || len(info.Warnings) != 0 {
				t.Fatalf("info=%+v", info)
			}
			if _, err := os.Stat(output); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("info command created output: %v", err)
			}
			defaultOutput := strings.TrimSuffix(input, filepath.Ext(input)) + ".png"
			if _, err := os.Stat(defaultOutput); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("info command created default output: %v", err)
			}
		})
	}
}

func TestCLIInfoJSONAnimationFrameCount(t *testing.T) {
	input := filepath.Join("..", "..", "testimgs", "iff", "anim5_transparent.iff")
	stdout, stderr, code := runCLI(t, "-info-json", input)
	if code != 0 || stderr != "" {
		t.Fatalf("exit=%d stdout=%s stderr=%s", code, stdout, stderr)
	}
	var info struct {
		Format     string `json:"format"`
		FrameCount int    `json:"frameCount"`
	}
	if err := json.Unmarshal([]byte(stdout), &info); err != nil {
		t.Fatal(err)
	}
	if info.Format != "anim" || info.FrameCount != 3 {
		t.Fatalf("info=%+v", info)
	}
}

func TestCLIDecodeWarnings(t *testing.T) {
	// 16-bit TIM, one red pixel, a reserved flag and two ignored tail bytes.
	data := []byte{0x10, 0, 0, 0, 2, 1, 0, 0, 14, 0, 0, 0, 0, 0, 0, 0, 1, 0, 1, 0, 0x1f, 0, 0xab, 0xcd}
	dir := t.TempDir()
	input := filepath.Join(dir, "warning.tim")
	if err := os.WriteFile(input, data, 0600); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"convert", "-info", "-info-json"} {
		t.Run(mode, func(t *testing.T) {
			output := filepath.Join(t.TempDir(), "out.png")
			args := []string{"-o", output, input}
			if mode != "convert" {
				args = append([]string{mode}, args...)
			}
			stdout, stderr, code := runCLI(t, args...)
			if code != 0 || stderr != "warning: TIM reserved flag bits are set; ignored\nwarning: TIM trailing data ignored (2 bytes)\n" {
				t.Fatalf("exit=%d stdout=%s stderr=%s", code, stdout, stderr)
			}
			if mode == "-info-json" {
				var info struct {
					Format   string         `json:"format"`
					Meta     map[string]any `json:"meta"`
					Warnings []string       `json:"warnings"`
				}
				if err := json.Unmarshal([]byte(stdout), &info); err != nil {
					t.Fatal(err)
				}
				if info.Format != "tim" || info.Meta["bitDepth"] != float64(16) || len(info.Warnings) != 2 || info.Warnings[0] != "TIM reserved flag bits are set; ignored" || info.Warnings[1] != "TIM trailing data ignored (2 bytes)" {
					t.Fatalf("info=%+v", info)
				}
			}
			if mode == "convert" {
				if _, err := os.Stat(output); err != nil {
					t.Fatalf("warning prevented export: %v", err)
				}
			} else if _, err := os.Stat(output); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("inspection wrote output: %v", err)
			}
		})
	}
}

func TestCLIInfoJSONErrors(t *testing.T) {
	bad := filepath.Join(t.TempDir(), "damaged.dds")
	if err := os.WriteFile(bad, []byte("DDS "), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		args []string
		code int
	}{
		{[]string{"-info-json"}, 2},
		{[]string{"-info-json", bad + ".missing"}, 1},
		{[]string{"-info-json", bad}, 1},
	} {
		stdout, stderr, code := runCLI(t, tc.args...)
		if code != tc.code || stdout != "" || stderr == "" {
			t.Fatalf("args=%v exit=%d stdout=%s stderr=%s", tc.args, code, stdout, stderr)
		}
	}
}

func TestCLIAlphaDDSToPNG(t *testing.T) {
	for _, fourCC := range []string{"DXT3", "DXT5"} {
		t.Run(fourCC, func(t *testing.T) {
			data := make([]byte, 144)
			copy(data, "DDS ")
			binary.LittleEndian.PutUint32(data[4:], 124)
			binary.LittleEndian.PutUint32(data[12:], 1)
			binary.LittleEndian.PutUint32(data[16:], 1)
			binary.LittleEndian.PutUint32(data[76:], 32)
			binary.LittleEndian.PutUint32(data[80:], 4)
			copy(data[84:], fourCC)
			data[136], data[137] = 0, 0xf8
			alpha := uint8(136)
			if fourCC == "DXT3" {
				data[128] = 8
			} else {
				data[128] = 128
				alpha = 128
			}
			dir := t.TempDir()
			input, output := filepath.Join(dir, "texture.wrong-ext"), filepath.Join(dir, "out.png")
			if err := os.WriteFile(input, data, 0600); err != nil {
				t.Fatal(err)
			}
			stdout, stderr, code := runCLI(t, "-o", output, input)
			if code != 0 || stderr != "" {
				t.Fatalf("exit=%d stdout=%s stderr=%s", code, stdout, stderr)
			}
			encoded, err := os.ReadFile(output)
			if err != nil {
				t.Fatal(err)
			}
			img, err := png.Decode(bytes.NewReader(encoded))
			if err != nil {
				t.Fatal(err)
			}
			if got := color.NRGBAModel.Convert(img.At(0, 0)); got != (color.NRGBA{R: 255, A: alpha}) {
				t.Fatalf("pixel=%v", got)
			}
			stdout, stderr, code = runCLI(t, "-info-json", input)
			if code != 0 || stderr != "" {
				t.Fatalf("exit=%d stdout=%s stderr=%s", code, stdout, stderr)
			}
			var info struct {
				Meta map[string]any `json:"meta"`
			}
			if err := json.Unmarshal([]byte(stdout), &info); err != nil {
				t.Fatal(err)
			}
			if info.Meta["compression"] != fourCC {
				t.Fatalf("metadata=%v", info.Meta)
			}
		})
	}
}
