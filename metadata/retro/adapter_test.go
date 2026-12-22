package retro_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"testing"

	"github.com/rabenauge/picsetgo"
	_ "github.com/rabenauge/picsetgo/formats/all"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/all"
)

func TestScreens(t *testing.T) {
	reg, err := all.NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		key        string
		size, w, h int
	}{
		{"degas", 32034, 320, 200}, {"neochrome", 32128, 320, 200}, {"atari8-scr", 960, 320, 192},
		{"koala", 10003, 160, 200}, {"doodle", 9218, 320, 200}, {"artstudio", 9003, 320, 200}, {"zxspectrum-scr", 6912, 256, 192},
	} {
		t.Run(tc.key, func(t *testing.T) {
			b := make([]byte, tc.size)
			switch tc.key {
			case "degas":
				binary.BigEndian.PutUint16(b[2:], 0xf700)
			case "neochrome":
				binary.BigEndian.PutUint16(b[4:], 0xf700)
			case "koala":
				b[1], b[10002] = 0x60, 0xe5
			case "doodle":
				b[1] = 0x5c
			case "artstudio":
				b[1], b[9002] = 0x20, 0xfa
			}
			key, err := all.Detect(t.Context(), bytes.NewReader(b), int64(len(b)))
			if err != nil || key != tc.key {
				t.Fatal(key, err)
			}
			m, err := reg.Read(t.Context(), key, bytes.NewReader(b))
			if err != nil {
				t.Fatal(err)
			}
			r := m.Retro
			if r == nil || r.NativeWidth != tc.w || r.NativeHeight != tc.h || r.Platform == "" || len(r.NativeComponents) == 0 {
				t.Fatal(r)
			}
			img, err := picsetgo.Decode(b)
			if err != nil || img.Bounds().Size() != image.Pt(m.Width, m.Height) {
				t.Fatal(img, err)
			}
			for _, c := range r.NativeComponents {
				if *c.Offset < 0 || *c.Size <= 0 || *c.Offset+*c.Size > int64(len(b)) {
					t.Fatal(c)
				}
			}
			switch key {
			case "degas", "neochrome":
				if len(r.ColorRegisters) != 16 || r.ColorRegisters[0].Value != 0xf700 || r.Palette[0] != "#ff0000ff" || img.At(0, 0) != (color.RGBA{R: 255, A: 255}) {
					t.Fatal(r)
				}
			case "koala":
				if *r.LoadAddress != 0x6000 || *r.BackgroundColor != 5 || r.CellWidth != 4 {
					t.Fatal(r)
				}
			case "artstudio":
				if *r.BorderColor != 10 {
					t.Fatal(r)
				}
			}
			if _, err := reg.Read(t.Context(), key, bytes.NewReader(b[:16])); err == nil {
				t.Fatal("truncated screen accepted")
			}
			if err := reg.Update(t.Context(), key, bytes.NewReader(b), new(bytes.Buffer), metadata.Patch{{Field: metadata.Title, Op: metadata.Set, Values: []string{"test"}}}); !errors.Is(err, metadata.ErrUnsupported) {
				t.Fatal(err)
			}
		})
	}
}

func TestAtariReferenceScreens(t *testing.T) {
	reg, err := all.NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	files, err := filepath.Glob("../../testimgs/atarist/*.*")
	if err != nil {
		t.Fatal(err)
	}
	var count int
	for _, file := range files {
		key := "degas"
		switch filepath.Ext(file) {
		case ".neo":
			key = "neochrome"
		case ".pc1", ".pc2", ".pc3", ".pi1", ".pi2", ".pi3":
		default:
			continue
		}
		b, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		m, err := reg.Read(t.Context(), key, bytes.NewReader(b))
		if err != nil {
			t.Fatalf("%s: %v", file, err)
		}
		img, err := picsetgo.Decode(b)
		if err != nil || img.Bounds().Size() != image.Pt(m.Width, m.Height) || img.Format != key {
			t.Fatalf("%s: decoder mismatch: %v", file, err)
		}
		r := m.Retro
		if len(r.ColorRegisters) != 16 || len(r.Palette) != 1<<r.Bitplanes {
			t.Fatal(file, r)
		}
		for j, c := range r.Palette {
			rr, gg, bb, aa := img.Image.(*image.Paletted).Palette[j].RGBA()
			if c != fmt.Sprintf("#%02x%02x%02x%02x", rr>>8, gg>>8, bb>>8, aa>>8) {
				t.Fatal(file, j, c)
			}
		}
		count++
	}
	if count == 0 {
		t.Fatal("missing Atari screens")
	}
	t.Logf("Compared %d Atari ST screens", count)
}
