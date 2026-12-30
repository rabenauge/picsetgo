package openexr_test

import (
	"bytes"
	"slices"
	"testing"

	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/openexr"
)

func TestDocumentAndPreviewFromHeaders(t *testing.T) {
	var headers []byte
	rgba := []byte{12, 34, 56, 78, 90, 100, 120, 255}
	for i, name := range []string{"背景", "detail"} {
		h := bytes.Replace(baseHeader(3, 2, 0), attr("displayWindow", "box2i", words(0, 0, 2, 1)), attr("displayWindow", "box2i", words(1, 2, 20, 11)), 1)
		h = append(h, attr("name", "string", []byte(name))...)
		h = append(h, attr("type", "string", []byte("scanlineimage"))...)
		h = append(h, attr("chunkCount", "int", words(2))...)
		if i == 1 {
			h = append(h, attr("xDensity", "float", words(0x42c80000))...)
			h = append(h, attr("small", "preview", append(words(2, 1), rgba...))...)
		}
		headers = append(headers, h...)
		headers = append(headers, 0)
	}
	data, _, _ := exrFile(0x1000, headers, nil, nil)
	for i := range 2 {
		m, err := (openexr.Adapter{Part: i}).Read(t.Context(), bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		d := m.Document
		if d == nil || d.Width != 20 || d.Height != 10 || m.Width != 3 || m.Height != 2 || !slices.Equal(d.PageNames, []string{"背景", "detail"}) || d.HasThumbnail == nil || *d.HasThumbnail != (i == 1) || len(m.Previews) != i {
			t.Fatal(d, m.Previews)
		}
		if i == 1 {
			p := m.Previews[0]
			if d.XResolution != 100 || d.YResolution != 100 || p.Width != 2 || p.Height != 1 || p.Type != metadata.PreviewImage || p.Format != "rgba8" || p.Valid != nil || p.Offset == nil || p.Size != int64(len(rgba)) || !bytes.Equal(data[*p.Offset:*p.Offset+p.Size], rgba) {
				t.Fatal(d, p)
			}
		}
	}
}

func TestMalformedPreviewStaysNative(t *testing.T) {
	for _, raw := range [][]byte{nil, words(0, 0), words(1, 1), words(1000011936, 2305815487), words(1, 1, 1, 1)} {
		h := append(baseHeader(1, 1, 0), attr("preview", "preview", raw)...)
		data, _, _ := exrFile(0, h, nil, nil)
		m, err := (openexr.Adapter{}).Read(t.Context(), bytes.NewReader(data))
		if err != nil || len(m.Previews) != 0 || len(m.Warnings) == 0 || m.Native[len(m.Native)-1].Name != "preview" {
			t.Fatal(m, err)
		}
	}
}

func TestLowerTileLevels(t *testing.T) {
	for _, tc := range []struct {
		mode byte
		want [][2]int
	}{
		{0x01, [][2]int{{1, 1}}},
		{0x11, [][2]int{{2, 1}, {1, 1}}},
		{0x12, [][2]int{{2, 2}, {1, 2}, {3, 1}, {2, 1}, {1, 1}}},
	} {
		h := append(baseHeader(3, 2, 0), attr("tiles", "tiledesc", append(words(2, 2), tc.mode))...)
		data, _, _ := exrFile(0x200, h, nil, nil)
		m, err := (openexr.Adapter{}).Read(t.Context(), bytes.NewReader(data))
		if err != nil || len(m.Previews) != len(tc.want) {
			t.Fatal(m, err)
		}
		for i, p := range m.Previews {
			if p.Type != metadata.PreviewMipmap || p.Valid != nil || p.Width != tc.want[i][0] || p.Height != tc.want[i][1] {
				t.Fatal(i, p)
			}
		}
	}
}
