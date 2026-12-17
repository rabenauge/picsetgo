package iff

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/metadata"
	iffmeta "github.com/rabenauge/picsetgo/metadata/iff"
)

// Compare the two public views of the same original container. The decoder
// can synthesize palette entries, while the metadata reader reports CMAP.
func compareMetadata(t *testing.T, data []byte) (*picsetgo.Image, *metadata.Metadata) {
	t.Helper()
	img, err := picsetgo.Decode(data)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	m, err := (iffmeta.Adapter{}).Read(t.Context(), bytes.NewReader(data))
	if err != nil || m.Retro == nil {
		t.Fatalf("inspect: %v", err)
	}
	r, fields := m.Retro, img.Meta
	if !strings.EqualFold(m.Variant, img.Format) || img.Bounds().Dx() != r.NativeWidth || img.Bounds().Dy() != r.NativeHeight ||
		r.Masking == nil || int(*r.Masking) != fields["masking"] || m.Technical.BitsPerPixel != fields["planes"] ||
		(img.Format != "pbm" && r.Bitplanes != fields["planes"]) {
		t.Errorf("geometry or masking differs: %s %v / %s %dx%d", img.Format, fields, m.Variant, r.NativeWidth, r.NativeHeight)
	}
	if r.ModeID != nil && (*r.ModeID != fields["camg"] || m.Technical.Interlaced == nil || *m.Technical.Interlaced != (*r.ModeID&4 != 0)) {
		t.Errorf("display mode differs: %v / %#x", fields["camg"], *r.ModeID)
	}
	model := map[string]string{"ham": fmt.Sprintf("HAM%d", r.Bitplanes), "paletted": "Indexed", "chunky-paletted": "Indexed", "ehb": "EHB", "truecolor-24": "RGB"}
	if got := model[fields["mode"].(string)]; got != m.Technical.ColorModel {
		t.Errorf("color model: %s / %s", got, m.Technical.ColorModel)
	}
	if x, y := fields["xAspect"].(int), fields["yAspect"].(int); x > 0 && y > 0 {
		if ratio := m.Technical.PixelAspectRatio; ratio == nil || *ratio != float64(x)/float64(y) {
			t.Errorf("aspect ratio: %d:%d / %v", x, y, ratio)
		}
	}
	if r.Hotspot != nil || fields["grabX"] != nil {
		if r.Hotspot == nil || r.Hotspot.X != fields["grabX"] || r.Hotspot.Y != fields["grabY"] {
			t.Errorf("hotspot: %v / %v", fields, r.Hotspot)
		}
	}
	if pal, ok := img.Image.(*image.Paletted); ok {
		for i, hex := range r.Palette {
			if i >= len(pal.Palette) || (fields["mode"] == "ehb" && i >= 32) {
				break
			}
			c := color.NRGBAModel.Convert(pal.Palette[i]).(color.NRGBA)
			if hex != fmt.Sprintf("#%02x%02x%02xff", c.R, c.G, c.B) {
				t.Errorf("register %d: %v / %s", i, c, hex)
				break
			}
		}
	}
	if img.Format == "anim" {
		if m.Animation == nil || m.Animation.FrameCount != len(img.Frames) {
			t.Fatal("ANIM frame count differs")
		}
		// ANHD uses 60 Hz. The decoder rounds accumulated times to centiseconds.
		var ticks, cs int
		for i, f := range img.Frames {
			ticks += int(m.Animation.FrameMetadata[i].Ticks)
			cs += f.Delay
			if (ticks*100+30)/60 != cs {
				t.Errorf("frame %d duration: %d ticks / %d cs", i, ticks, cs)
				break
			}
		}
	} else {
		cycles, _ := fields["colorCycles"].([]map[string]any)
		if len(cycles) != len(r.ColorCycling) {
			t.Fatalf("cycle count: %d / %d", len(cycles), len(r.ColorCycling))
		}
		for i, c := range r.ColorCycling {
			d := cycles[i]
			if int(c.Low) != d["low"] || int(c.High) != d["high"] || c.Reverse != d["reverse"] || c.Active != d["active"] {
				t.Errorf("cycle %d: %v / %+v", i, d, c)
			}
		}
	}
	return img, m
}

func TestRetroMetadataCorpus(t *testing.T) {
	for _, dir := range []string{"iff", "amiga/assets"} {
		path := "../../testimgs/" + dir
		entries, err := os.ReadDir(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, entry := range entries {
			if !strings.EqualFold(filepath.Ext(entry.Name()), ".iff") {
				continue
			}
			t.Run(dir+"/"+entry.Name(), func(t *testing.T) {
				data, err := os.ReadFile(filepath.Join(path, entry.Name()))
				if err != nil {
					t.Fatal(err)
				}
				compareMetadata(t, data)
			})
		}
	}
}

func TestRetroMetadataCyclePlayback(t *testing.T) {
	for _, tc := range []struct {
		kind  string
		cycle testChunk
		next  string
	}{
		{"ILBM", testChunk{"CRNG", []byte{0, 0, 4, 0, 0, 1, 0, 2}}, "#0000ffff"},
		{"ACBM", ccrtForTest(1, 0, 2, 1, 0), "#00ff00ff"},
		{"PBM ", testChunk{"DRNG", []byte{10, 13, 4, 0, 0, 1, 1, 1, 12, 0, 0, 255, 10, 0}}, "#7f007fff"},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			planes, body := 2, make([]byte, 4)
			if tc.kind == "PBM " {
				planes, body = 8, make([]byte, 2)
			}
			colors := []byte{255, 0, 0, 0, 255, 0, 0, 0, 255, 255, 255, 255}
			data := makeIFFBitmapForTestWithChunks(t, tc.kind, 2, 1, planes, 0, 0, 0, 0, colors, []testChunk{tc.cycle, {"GRAB", []byte{255, 254, 0, 0}}}, body)
			img, m := compareMetadata(t, data)
			if len(img.Frames) < 2 || len(m.Retro.ColorCycling) != 1 {
				t.Fatal("missing cycle")
			}
			c := m.Retro.ColorCycling[0]
			if c.Source != tc.cycle.id || c.TimeBase == 0 || int((100*c.Ticks+uint64(c.TimeBase)/2)/uint64(c.TimeBase)) != img.Frames[0].Delay {
				t.Fatal("step timing differs", c)
			}
			pixel := color.NRGBAModel.Convert(img.Frames[1].Image.At(0, 0)).(color.NRGBA)
			if fmt.Sprintf("#%02x%02x%02xff", pixel.R, pixel.G, pixel.B) != tc.next {
				t.Fatal("unexpected second color", pixel)
			}
		})
	}
}

func TestRetroMetadataScanlineColors(t *testing.T) {
	// Every pixel references register 1. Compare the reported changes against
	// the actual displayed colors, including a pre-image write and SHAM lace.
	for _, id := range []string{"PCHG", "SHAM", "CTBL"} {
		t.Run(id, func(t *testing.T) {
			planes, mode, table := 1, uint32(0), scanlineFixture()
			if id != "PCHG" {
				table = slicedTable(id, [16]uint16{1: 0xf00}, [16]uint16{1: 0x0f0})
				if id == "SHAM" {
					planes, mode = 6, camgHAM|camgInterlace
				}
			}
			row := make([]byte, 2*planes)
			row[0] = 0x80
			data := makeIFFBitmapForTestWithChunks(t, "ILBM", 1, 3, planes, 0, 0, mode, 0, make([]byte, 48), []testChunk{{id, table}}, bytes.Repeat(row, 3))
			img, m := compareMetadata(t, data)
			tables := m.Retro.ScanlinePalettes
			if len(tables) != 1 || tables[0].Source != id || len(tables[0].Lines) != img.Meta["paletteChangeLines"] {
				t.Fatal(tables)
			}
			current := m.Retro.Palette[1]
			lines := tables[0].Lines
			for y := range 3 {
				for len(lines) > 0 && lines[0].Line <= y {
					for _, c := range lines[0].Changes {
						if c.Index == 1 {
							current = c.Color
						}
					}
					lines = lines[1:]
				}
				pixel := color.NRGBAModel.Convert(img.At(0, y)).(color.NRGBA)
				if current != fmt.Sprintf("#%02x%02x%02x%02x", pixel.R, pixel.G, pixel.B, pixel.A) {
					t.Fatalf("row %d: %s / %v", y, current, pixel)
				}
			}
		})
	}
}
