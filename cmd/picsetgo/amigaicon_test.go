package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func amigaColorCLIInput(variant string) []byte {
	data := make([]byte, 78)
	binary.BigEndian.PutUint16(data, 0xe310)
	binary.BigEndian.PutUint16(data[2:], 1)
	data[48] = 3
	if variant == "newicon" {
		binary.BigEndian.PutUint32(data[54:], 1)
		count := []byte{0, 0, 0, 12} // two strings + terminating pointer
		data = append(data, count...)
		for _, line := range [][]byte{[]byte("IM1=B$\"!$   /\xc9   \xd0` "), []byte("IM1=,")} {
			n := make([]byte, 4)
			binary.BigEndian.PutUint32(n, uint32(len(line)+1))
			data = append(data, n...)
			data = append(data, line...)
			data = append(data, 0)
		}
		return data
	}
	chunk := func(tag string, payload []byte) []byte {
		b := make([]byte, 8)
		copy(b, tag)
		binary.BigEndian.PutUint32(b[4:], uint32(len(payload)))
		b = append(b, payload...)
		if len(payload)%2 != 0 {
			b = append(b, 0)
		}
		return b
	}
	body := append([]byte("ICON"), chunk("FACE", []byte{2, 0, 0, 0x11, 0, 8})...)
	// 3x1 pixels, three colors, index zero transparent, raw image and palette.
	body = append(body, chunk("IMAG", []byte{0, 2, 3, 0, 0, 2, 0, 2, 0, 8, 0, 1, 2, 0, 0, 0, 255, 0, 0, 0, 255, 0})...)
	return append(data, chunk("FORM", body)...)
}

func TestCLIExportsPNGAsOS4Icon(t *testing.T) {
	dir := t.TempDir()
	src := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	src.SetNRGBA(0, 0, color.NRGBA{R: 0x74, G: 0x82, B: 0x5e, A: 0x6f})
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, src); err != nil {
		t.Fatal(err)
	}
	input := filepath.Join(dir, "source.png")
	output := filepath.Join(dir, "workbench.info")
	if err := os.WriteFile(input, encoded.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	if stdout, stderr, code := runCLI(t, "-o", output, input); code != 0 {
		t.Fatalf("exit=%d stdout=%s stderr=%s", code, stdout, stderr)
	}
	outPNG := filepath.Join(dir, "roundtrip.png")
	if stdout, stderr, code := runCLI(t, "-o", outPNG, output); code != 0 {
		t.Fatalf("exit=%d stdout=%s stderr=%s", code, stdout, stderr)
	}
	data, err := os.ReadFile(outPNG)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if got, want := img.At(0, 0), src.At(0, 0); got != want {
		t.Fatalf("round-trip pixel=%v, want %v", got, want)
	}
	if stdout, stderr, code := runCLI(t, "-format", "amigaicon", output); code != 2 || !strings.Contains(stderr, "specify -o") {
		t.Fatalf("in-place conversion exit=%d stdout=%s stderr=%s", code, stdout, stderr)
	}
}

func TestCLIAmigaColorIconsToPNGAndJSON(t *testing.T) {
	for _, variant := range []string{"newicon", "glowicon"} {
		t.Run(variant, func(t *testing.T) {
			data := amigaColorCLIInput(variant)
			dir := t.TempDir()
			input, output := filepath.Join(dir, "icon.wrong-extension"), filepath.Join(dir, "icon.png")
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
			for x, want := range []color.NRGBA{{}, {255, 0, 0, 255}, {0, 255, 0, 255}} {
				if got := color.NRGBAModel.Convert(img.At(x, 0)); got != want {
					t.Fatalf("pixel%d=%v want %v", x, got, want)
				}
			}
			stdout, stderr, code = runCLI(t, "-info-json", input)
			if code != 0 || stderr != "" {
				t.Fatalf("exit=%d stdout=%s stderr=%s", code, stdout, stderr)
			}
			var info struct {
				Format     string         `json:"format"`
				Width      int            `json:"width"`
				FrameCount int            `json:"frameCount"`
				Meta       map[string]any `json:"meta"`
			}
			if err := json.Unmarshal([]byte(stdout), &info); err != nil {
				t.Fatal(err)
			}
			if info.Format != "amigaicon" || info.Width != 3 || info.FrameCount != 1 || info.Meta["variant"] != variant || info.Meta["selectedImage"] != false {
				t.Fatalf("info=%+v", info)
			}
		})
	}
}
