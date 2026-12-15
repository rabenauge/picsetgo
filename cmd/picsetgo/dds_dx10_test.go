package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCLIDX10DDSConversionAndDiagnostics(t *testing.T) {
	// sRGB BC3 with straight alpha and two declared mipmaps. Only level zero
	// is decoded; the missing later level is explicitly reported as unused.
	data := make([]byte, 164)
	copy(data, "DDS ")
	for offset, value := range map[int]uint32{4: 124, 12: 1, 16: 1, 28: 2, 76: 32, 80: 4, 128: 78, 132: 3, 140: 1, 144: 1} {
		binary.LittleEndian.PutUint32(data[offset:], value)
	}
	copy(data[84:], "DX10")
	data[148] = 128
	data[156], data[157] = 0, 0xf8
	dir := t.TempDir()
	input, output := filepath.Join(dir, "texture.wrong-extension"), filepath.Join(dir, "out.png")
	if err := os.WriteFile(input, data, 0600); err != nil {
		t.Fatal(err)
	}
	stdout, stderr, code := runCLI(t, "-o", output, input)
	if code != 0 || !strings.Contains(stdout, "format=dds width=1 height=1") || !strings.Contains(stderr, "warning:") || !strings.Contains(stderr, "mipmap") {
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
	if got := color.NRGBAModel.Convert(img.At(0, 0)); got != (color.NRGBA{R: 255, A: 128}) {
		t.Fatalf("pixel=%v", got)
	}
	stdout, stderr, code = runCLI(t, "-info-json", input)
	if code != 0 || !strings.Contains(stderr, "mipmap") {
		t.Fatalf("exit=%d stdout=%s stderr=%s", code, stdout, stderr)
	}
	var info struct {
		Format     string         `json:"format"`
		FrameCount int            `json:"frameCount"`
		Meta       map[string]any `json:"meta"`
		Warnings   []string       `json:"warnings"`
	}
	if err := json.Unmarshal([]byte(stdout), &info); err != nil {
		t.Fatal(err)
	}
	if info.Format != "dds" || info.FrameCount != 1 || len(info.Warnings) != 1 {
		t.Fatalf("info=%+v", info)
	}
	// CLI metadata overlays the decoder's numeric fields with the structured
	// hardware descriptions; non-overlapping raw header fields remain available.
	for key, want := range map[string]any{
		"header": "DX10", "system": "DirectX", "compression": "DXT5",
		"dxgiFormat": "Format 78", "resourceDimension": "2D Texture",
		"alphaMode": "Straight", "sRGB": true, "mipmapCount": float64(2),
		"arraySize": float64(1), "miscFlag": float64(0), "miscFlags2": float64(1),
	} {
		if got := info.Meta[key]; got != want {
			t.Errorf("meta[%q]=%v (%T), want %v (%T)", key, got, got, want, want)
		}
	}
	// A valid DX10 header with an unsupported layout must not export pixels.
	binary.LittleEndian.PutUint32(data[140:], 2)
	if err := os.WriteFile(input, data, 0600); err != nil {
		t.Fatal(err)
	}
	badOutput := filepath.Join(dir, "array.png")
	stdout, stderr, code = runCLI(t, "-o", badOutput, input)
	if code != 1 || stdout != "" || !strings.Contains(stderr, "array") {
		t.Fatalf("exit=%d stdout=%s stderr=%s", code, stdout, stderr)
	}
	if _, err := os.Stat(badOutput); !os.IsNotExist(err) {
		t.Fatalf("invalid layout created output: %v", err)
	}
}

func TestCLIDDSMipmapSelection(t *testing.T) {
	data := make([]byte, 180)
	copy(data, "DDS ")
	for offset, value := range map[int]uint32{4: 124, 12: 3, 16: 5, 28: 3, 76: 32, 80: 4, 128: 71, 132: 3, 140: 1, 144: 1} {
		binary.LittleEndian.PutUint32(data[offset:], value)
	}
	copy(data[84:], "DX10")
	for i, color := range []uint16{0xf800, 0xf800, 0x07e0, 0x001f} {
		binary.LittleEndian.PutUint16(data[148+i*8:], color)
	}
	path := filepath.Join(t.TempDir(), "in.dds")
	out := filepath.Join(t.TempDir(), "mip.png")
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	stdout, stderr, code := runCLI(t, "-mip-level", "1", "-o", out, path)
	if code != 0 || stderr != "" || !strings.Contains(stdout, "width=2 height=1") {
		t.Fatalf("exit=%d stdout=%s stderr=%s", code, stdout, stderr)
	}
	imgBytes, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(imgBytes))
	if err != nil {
		t.Fatal(err)
	}
	if got := color.NRGBAModel.Convert(img.At(1, 0)); got != (color.NRGBA{G: 255, A: 255}) {
		t.Fatalf("mip pixel %v", got)
	}
	_, stderr, code = runCLI(t, "-mip-level", "3", "-info", path)
	if code != 1 || !strings.Contains(stderr, "out of range") {
		t.Fatalf("invalid mipmap reported exit=%d stderr=%q", code, stderr)
	}
}

func TestCLIDDSMetadataEdits(t *testing.T) {
	src, err := os.ReadFile("../../testimgs/regression/dds/bc1-srgb.dds")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "texture.dds")
	if err := os.WriteFile(path, src, 0600); err != nil {
		t.Fatal(err)
	}
	if _, msg, code := runCLI(t, "-set-metadata", "sRGB=false", "-set-metadata", "alphaMode=Straight", path); code != 0 {
		t.Fatalf("edit exit %d: %s", code, msg)
	}
	want := bytes.Clone(src)
	want[128], want[144] = 71, 1
	m := cliMetadata(t, path)
	if m.Texture == nil || m.Texture.SRGB || m.Texture.AlphaMode != "Straight" || m.Texture.MipmapCount != 9 {
		t.Fatalf("texture: %+v", m.Texture)
	}
	if _, _, code := runCLI(t, "-set-title", "no text storage", path); code != 1 {
		t.Fatalf("title exit %d", code)
	}
	if b, err := os.ReadFile(path); err != nil || !bytes.Equal(b, want) {
		t.Fatal("unexpected file changes")
	}
}
