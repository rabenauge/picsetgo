package decoded_test

import (
	"bytes"
	"encoding/json"
	"image"
	"os"
	"reflect"
	"slices"
	"testing"

	"github.com/rabenauge/picsetgo"
	_ "github.com/rabenauge/picsetgo/formats/ani"
	_ "github.com/rabenauge/picsetgo/formats/gif"
	_ "github.com/rabenauge/picsetgo/formats/iff"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/all"
	"github.com/rabenauge/picsetgo/metadata/decoded"
)

type hardware struct{}

func (*hardware) SystemName() string     { return "Amiga" }
func (*hardware) Fields() map[string]any { return map[string]any{"planes": 5} }

func TestFromImagePreservesSources(t *testing.T) {
	hw := &hardware{}
	img := &picsetgo.Image{Format: "ilbm", Image: image.NewGray(image.Rect(0, 0, 3, 2)), Hardware: hw,
		Meta:     map[string]any{"title": "", "author": "R\xe9ne", "annotations": []string{"first", "last"}, "planes": 4},
		Warnings: []string{"decoder warning"}}
	m, err := decoded.FromImage(img)
	if err != nil {
		t.Fatal(err)
	}
	if m.Format != "ilbm" || m.Width != 3 || m.Height != 2 || !slices.Equal(m.Fields[metadata.Title], []string{""}) ||
		!slices.Equal(m.Fields[metadata.Comments], []string{"first", "last"}) {
		t.Fatal(m)
	}
	if s := m.SourcesFor(metadata.Comments); len(s) != 1 || s[0].Standard != "decoder" || !s[0].Selected {
		t.Fatal(s)
	}
	if _, ok := m.Fields[metadata.Authors]; ok {
		t.Fatal("guessed text encoding")
	}
	var author []byte
	for _, b := range m.Native {
		if b.Name == "AUTH" {
			author = b.Data
		}
	}
	if !bytes.Equal(author, []byte("R\xe9ne")) || !json.Valid(m.DecoderFields) ||
		m.Hardware.System != "Amiga" || string(m.Hardware.Fields) != "{\"planes\":5}" {
		t.Fatal(m)
	}
	if len(m.Warnings) < 1 || m.Warnings[0] != "decoder warning" {
		t.Fatal(m.Warnings)
	}
	img.Meta["annotations"].([]string)[0] = "later"
	img.Warnings[0] = "later"
	if m.Fields[metadata.Comments][0] != "first" || m.Warnings[0] != "decoder warning" || img.Hardware != hw {
		t.Fatal(m)
	}
	if _, err := json.Marshal(m); err != nil {
		t.Fatal(err)
	}
}

func TestFromDecodedILBM(t *testing.T) {
	img, err := picsetgo.DecodeFile("../../testimgs/amiga/assets/ilbm-11a48fd021304d553cb0.iff")
	if err != nil {
		t.Fatal(err)
	}
	m, err := decoded.FromImage(img)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(m.Fields[metadata.Comments], []string{"ABC"}) || m.Format != "ilbm" || m.Hardware.System != "Amiga" {
		t.Fatalf("unexpected decoded metadata: %+v", m)
	}
	out, err := picsetgo.EncodeBytes(img, "ilbm", nil)
	if err != nil {
		t.Fatal(err)
	}
	again, err := picsetgo.Decode(out)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(again.Meta["annotations"].([]string), []string{"ABC"}) {
		t.Fatal(again.Meta)
	}
}

func TestDecodedPhysicalDimensions(t *testing.T) {
	img := &picsetgo.Image{Format: "ilbm", Image: image.NewGray(image.Rect(0, 0, 2, 2)), Meta: map[string]any{"xAspect": 3, "yAspect": 2, "title": "Studio"}}
	m, err := decoded.FromImage(img)
	if err != nil || m.Descriptive == nil || m.Technical.PixelAspectRatio == nil || *m.Technical.PixelAspectRatio != 1.5 || m.Technical.MIMEType != "image/x-ilbm" {
		t.Fatal(m, err)
	}
	img.Format = "psd"
	img.Meta = map[string]any{"dpiX": 300.0, "dpiY": 200.0}
	m, err = decoded.FromImage(img)
	if err != nil || m.Technical.DPI == nil || m.Technical.DPI.X != 300 || m.Technical.DPI.Y != 200 {
		t.Fatal(m, err)
	}
}

func TestTimingEditsPreserveDecodedFrames(t *testing.T) {
	r, err := all.NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	for key, file := range map[string]string{"gif": "gif/disposal-transparent.gif", "iff": "iff/anim5_opaque.iff", "ani": "cursors/pointer.ani"} {
		t.Run(key, func(t *testing.T) {
			data, err := os.ReadFile("../../testimgs/" + file)
			if err != nil {
				t.Fatal(err)
			}
			orig, err := picsetgo.Decode(data)
			if err != nil {
				t.Fatal(err)
			}
			var out bytes.Buffer
			p := metadata.Patch{{Op: metadata.Set, Field: "frameDuration", Values: []string{"250"}}}
			if err := r.Update(t.Context(), key, bytes.NewReader(data), &out, p); err != nil {
				t.Fatal(err)
			}
			updated, err := picsetgo.Decode(out.Bytes())
			if err != nil {
				t.Fatal(err)
			}
			if len(orig.Frames) != len(updated.Frames) {
				t.Fatal("frame count")
			}
			for i, f := range updated.Frames {
				if f.Delay != 25 || !reflect.DeepEqual(f.Image, orig.Frames[i].Image) {
					t.Errorf("step %d pixel data or delay (%d)", i, f.Delay)
				}
			}
			m, err := decoded.FromImage(updated)
			if err != nil {
				t.Fatal(err)
			}
			if m.Animation == nil || m.Animation.FrameCount != len(orig.Frames) || m.Animation.Duration != float64(250*len(orig.Frames)) {
				t.Fatalf("decoded metadata %v", m.Animation)
			}
			if key == "ani" && m.Animation.FrameMetadata[0].TimeBase != 60 {
				t.Error("lost exact tick rate")
			}
			if key == "gif" && (len(m.Animation.DisposalMethods) != len(orig.Frames) || m.Animation.LoopCount == nil) {
				t.Error("lost GIF playback controls")
			}
		})
	}
}

func TestDecodedTextureFields(t *testing.T) {
	img := &picsetgo.Image{Image: image.NewRGBA(image.Rect(0, 0, 4, 4)), Format: "tpl", Meta: map[string]any{
		"textureCount": 2, "baseWidth": 8, "baseHeight": 8, "pixelFormat": "CMPR", "mipmapCount": 3, "mipLevel": 1,
		"wrapS": uint32(1), "wrapT": uint32(2), "minFilter": uint32(5), "magFilter": uint32(1),
	}}
	m, err := decoded.FromImage(img)
	if err != nil || m.Texture == nil {
		t.Fatal(m, err)
	}
	x := m.Texture
	if m.Width != 4 || x.TextureCount != 2 || x.TextureFormat != "CMPR" || x.GPUCompression != "BC1" || x.BitsPerBlock != 64 || len(x.MipmapLevels) != 3 || x.MipmapLevels[0].Width != 8 || x.WrapMode["t"] != "Mirror" {
		t.Fatal(x)
	}
	img.Format = "basis"
	img.Meta = map[string]any{"mipmapLevel": 1, "mipmapCount": 2, "pixelFormat": "UASTC", "sRGB": true}
	m, err = decoded.FromImage(img)
	if err != nil || m.Texture == nil || !m.Texture.SRGB || m.Texture.BitsPerPixel != 8 || len(m.Texture.MipmapLevels) != 0 {
		t.Fatal(m, err)
	}
}

func TestDecodedHDR(t *testing.T) {
	img := &picsetgo.Image{Image: image.NewGray(image.Rect(0, 0, 1, 1)), Format: "radiance", Meta: map[string]any{
		"exposure": 2.0, "colorCorrection": [3]float64{2, 1, 1}, "preview": "reinhard-srgb",
	}}
	m, err := decoded.FromImage(img)
	if err != nil || m.HDR == nil || m.HDR.Exposure == nil || *m.HDR.Exposure != 2 || m.HDR.ToneMapping != "Reinhard" || m.HDR.ColorCorrection == nil || m.HDR.ColorCorrection[0] != 2 {
		t.Fatal(m, err)
	}
	img.Format = "openexr"
	img.Meta = map[string]any{"channels": map[string]string{"R": "half", "Z": "float"}}
	m, err = decoded.FromImage(img)
	if err != nil || m.HDR == nil || m.HDR.SampleType != metadata.SampleMixed || m.HDR.ToneMapping != "" {
		t.Fatal(m, err)
	}
	img.Format = "psd"
	b := []byte("profile")
	img.Meta = map[string]any{"bitDepth": 32, "iccProfile": b}
	m, err = decoded.FromImage(img)
	b[0] = 'X'
	if err != nil || m.HDR == nil || m.HDR.SampleType != metadata.SampleFloat || m.Color == nil || string(m.Color.ICCProfile) != "profile" {
		t.Fatal(m, err)
	}
}
