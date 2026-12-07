package iff

import (
	"bytes"
	"encoding/binary"
	"slices"
	"testing"

	"github.com/rabenauge/picsetgo"
)

func annotatedBitmap(t *testing.T, form string, planes int, chunks []testChunk) []byte {
	t.Helper()
	body := make([]byte, 2*planes)
	if form == "PBM " {
		body = []byte{0, 0}
	}
	data := makeIFFBitmapForTestWithChunks(t, form, 1, 1, planes, 0, 0, 0, 0, []byte{0, 0, 0, 255, 255, 255}, chunks, body)
	data[20+14], data[20+15] = 11, 13
	return data
}

func TestIFFBitmapPublicMetadata(t *testing.T) {
	for _, kind := range []string{"ILBM", "PBM ", "ACBM", "ANIM"} {
		t.Run(kind, func(t *testing.T) {
			chunks := []testChunk{{"ANNO", []byte("first")}, {"ANNO", nil}, {"ANNO", []byte("final")}}
			form, planes := kind, 1
			if kind == "PBM " {
				planes = 8
			} else if kind == "ANIM" {
				form = "ILBM"
			}
			data := annotatedBitmap(t, form, planes, chunks)
			if kind == "ANIM" {
				data = animTestFile(data)
			}
			img, err := picsetgo.Decode(data)
			if err != nil {
				t.Fatal(err)
			}
			if img.Meta["xAspect"] != 11 || img.Meta["yAspect"] != 13 {
				t.Errorf("pixel aspect in metadata = %v", img.Meta)
			}
			if got, _ := img.Meta["annotations"].([]string); !slices.Equal(got, []string{"first", "", "final"}) {
				t.Errorf("annotations = %#v", got)
			}
		})
	}
}

func TestILBMSaveAspectAnnotations(t *testing.T) {
	for _, tc := range []struct {
		name       string
		cycle      bool
		opts       picsetgo.ILBMEncodeOptions
		firstFrame bool
		x, y       byte
	}{
		{name: "indexed", x: 11, y: 13},
		{name: "24-plane", opts: picsetgo.ILBMEncodeOptions{Planes: 24}, x: 11, y: 13},
		{name: "cycle", cycle: true, x: 11, y: 13},
		{name: "cycle-as-still", cycle: true, firstFrame: true, x: 11, y: 13},
		{name: "target NTSC", opts: picsetgo.ILBMEncodeOptions{VideoStandard: "ntsc"}, x: 44, y: 52},
		{name: "target mode", opts: picsetgo.ILBMEncodeOptions{ModeID: "ocs-indexed"}, x: 44, y: 44},
		{name: "cycle target mode", cycle: true, opts: picsetgo.ILBMEncodeOptions{ModeID: "ocs-indexed"}, x: 44, y: 44},
	} {
		t.Run(tc.name, func(t *testing.T) {
			want := []string{"odd", "\xe9\x00", "", "odd"}
			chunks := []testChunk{}
			for _, text := range want {
				chunks = append(chunks, testChunk{"ANNO", []byte(text)})
			}
			if tc.cycle {
				chunks = append(chunks, testChunk{"CRNG", []byte{0, 0, 0x40, 0, 0, 1, 0, 1}})
			}
			data := annotatedBitmap(t, "ILBM", 1, chunks)
			img, err := picsetgo.Decode(data)
			if err != nil {
				t.Fatal(err)
			}
			clear(data)
			opts := &picsetgo.EncodeOptions{FormatOptions: &tc.opts}
			if tc.firstFrame {
				opts.Animation = picsetgo.AnimationFirstFrame
			}
			out, err := picsetgo.EncodeBytes(img, "ilbm", opts)
			if err != nil {
				t.Fatal(err)
			}
			parts := exportChunks(t, out)
			if header := parts["BMHD"]; !bytes.Equal(header[14:16], []byte{tc.x, tc.y}) {
				t.Errorf("aspect = %v, want %d:%d", header[14:16], tc.x, tc.y)
			}
			var got []string
			for rest := out[12:]; len(rest) >= 8; {
				n := int(binary.BigEndian.Uint32(rest[4:8]))
				if string(rest[:4]) == "ANNO" {
					got = append(got, string(rest[8:8+n]))
				}
				rest = rest[8+n+n%2:]
			}
			if !slices.Equal(got, want) {
				t.Errorf("ANNO payloads = %q, want %q", got, want)
			}
		})
	}
}

func TestILBMWrappedAnnotationsKeepFileOrder(t *testing.T) {
	bitmap := annotatedBitmap(t, "ILBM", 1, []testChunk{{"ANNO", []byte("inner")}})
	wrapped := animTestForm("ILBM", testChunk{"ANNO", []byte("before")}, testChunk{"FORM", bitmap[8:]}, testChunk{"ANNO", []byte("after")})
	img, err := picsetgo.Decode(wrapped)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := img.Meta["annotations"].([]string); !slices.Equal(got, []string{"before", "inner", "after"}) {
		t.Fatalf("wrapped annotations = %q", got)
	}
}

func TestILBMSaveEditedMetadata(t *testing.T) {
	src, err := picsetgo.Decode(annotatedBitmap(t, "ILBM", 1, []testChunk{{"ANNO", []byte("first")}}))
	if err != nil {
		t.Fatal(err)
	}
	src.Meta["annotations"] = []string{"edited"}
	src.Meta["xAspect"], src.Meta["yAspect"] = 0, 255
	out, err := picsetgo.EncodeBytes(src, "ilbm", nil)
	if err != nil {
		t.Fatal(err)
	}
	chunks := exportChunks(t, out)
	if string(chunks["ANNO"]) != "edited" || !bytes.Equal(chunks["BMHD"][14:16], []byte{0, 255}) {
		t.Fatalf("BMHD=%x ANNO=%q", chunks["BMHD"], chunks["ANNO"])
	}
}

func TestIFFBitmapTextProperties(t *testing.T) {
	for _, kind := range []string{"ILBM", "ACBM", "PBM "} {
		t.Run(kind, func(t *testing.T) {
			planes := 1
			if kind == "PBM " {
				planes = 8
			}
			data := annotatedBitmap(t, kind, planes, []testChunk{
				{"NAME", []byte("earlier")},
				{"AUTH", []byte("R\xe9ne")},
				{"NAME", []byte("Title")},
				{"(c) ", nil},
			})
			img, err := picsetgo.Decode(data)
			if err != nil {
				t.Fatal(err)
			}
			clear(data)
			if img.Meta["title"] != "Title" || img.Meta["author"] != "R\xe9ne" || img.Meta["copyright"] != "" {
				t.Fatalf("incorrect text properties: %v", img.Meta)
			}
			img.Meta["title"] = "New title"
			delete(img.Meta, "copyright")
			out, err := picsetgo.EncodeBytes(img, "ilbm", nil)
			if err != nil {
				t.Fatal(err)
			}
			parts := exportChunks(t, out)
			if string(parts["NAME"]) != "New title" || string(parts["AUTH"]) != "R\xe9ne" || parts["(c) "] != nil {
				t.Fatalf("incorrect saved text properties: %v", parts)
			}
		})
	}
}
