package psd_test

import (
	"bytes"
	"encoding/binary"
	"testing"
	"unicode/utf16"

	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/psd"
)

func sizeBlock(data []byte, wide bool) []byte {
	if wide {
		return append(binary.BigEndian.AppendUint64(nil, uint64(len(data))), data...)
	}
	return append(binary.BigEndian.AppendUint32(nil, uint32(len(data))), data...)
}

func layerRecord(name, blend string, opacity, flags byte, tags ...[]byte) []byte {
	extra := append(make([]byte, 8), byte(len(name))) // Empty mask and blending ranges.
	extra = append(extra, name...)
	for len(extra)%4 != 0 {
		extra = append(extra, 0)
	}
	for _, tag := range tags {
		extra = append(extra, tag...)
	}
	record := append(make([]byte, 18), "8BIM"+blend...) // Zero channels.
	record = append(record, opacity, 0, flags, 0)
	return append(record, sizeBlock(extra, false)...)
}

func unicodeName(name string) []byte {
	u := utf16.Encode([]rune(name))
	data := binary.BigEndian.AppendUint32(nil, uint32(len(u)))
	for _, v := range u {
		data = binary.BigEndian.AppendUint16(data, v)
	}
	return append([]byte("8BIMluni"), sizeBlock(data, false)...)
}

func TestLayerGroups(t *testing.T) {
	divider := func(tag string, kind uint32, blend string) []byte {
		data := binary.BigEndian.AppendUint32(nil, kind)
		if blend != "" {
			data = append(data, "8BIM"+blend...)
		}
		return append([]byte("8BIM"+tag), sizeBlock(data, false)...)
	}
	// The file stores records bottom first. Negative count signals merged alpha.
	info := bytes.Join([][]byte{
		{0xff, 0xfa},
		layerRecord("Backdrop", "norm", 255, 0),
		layerRecord("end", "norm", 0, 0, divider("lsct", 3, "")),
		layerRecord("end", "norm", 0, 0, divider("lsdk", 3, "")),
		layerRecord("fallback", "mul ", 128, 2, unicodeName("水🌊")),
		layerRecord("Inner", "norm", 0, 0, divider("lsdk", 2, "")),
		layerRecord("Outer", "norm", 255, 2, divider("lsct", 1, "pass")),
	}, nil)
	for _, ext := range []string{"psd", "psb"} {
		t.Run(ext, func(t *testing.T) {
			wide := ext == "psb"
			raw := swatch(t, ext)
			_, at := resourceSpan(raw)
			layers := sizeBlock(info, wide)
			if wide { // PSB with 16-bit layers in a global additional-info block.
				layers = append(make([]byte, 12), "8B64Lr16"...)
				layers = append(layers, sizeBlock(info, true)...)
				for len(layers)%4 != 0 {
					layers = append(layers, 0)
				}
			}
			raw = append(bytes.Clone(raw[:at]), sizeBlock(layers, wide)...)
			// VersionInfo explicitly omits the merged image.
			res := []byte{0, 0, 0, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1}
			dpi := []byte{1, 44, 128, 0, 0, 1, 0, 1, 0, 72, 0, 0, 0, 1, 0, 1}
			raw = withResources(raw, block("8BIM", 1057, res), block("8BIM", 1005, dpi))
			m, err := (psd.Adapter{}).Read(t.Context(), bytes.NewReader(raw))
			if err != nil {
				t.Fatal(err)
			}
			d := m.Document
			if d == nil || d.Width != 3 || d.Height != 2 || d.XResolution != 300.5 || d.YResolution != 72 ||
				d.HasComposite == nil || *d.HasComposite || d.HasThumbnail == nil || *d.HasThumbnail ||
				d.LayerCount == nil || *d.LayerCount != 2 || len(d.Layers) != 4 || len(m.Warnings) != 0 {
				t.Fatalf("document = %+v, warnings = %v", d, m.Warnings)
			}
			for i, want := range []struct {
				name, blend    string
				group, visible bool
				depth          int
				opacity        float64
			}{
				{"Outer", "pass", true, false, 0, 1},
				{"Inner", "norm", true, true, 1, 0},
				{"水🌊", "mul ", false, false, 2, 128.0 / 255},
				{"Backdrop", "norm", false, true, 0, 1},
			} {
				l := d.Layers[i]
				if l.Name != want.name || l.BlendMode != want.blend || l.Group != want.group ||
					l.Depth != want.depth || l.Visible == nil || *l.Visible != want.visible || l.Opacity == nil || *l.Opacity != want.opacity {
					t.Fatalf("layer %d = %+v, want %+v", i, l, want)
				}
			}
		})
	}
}

func TestThumbnailRangesAndLayerRecords(t *testing.T) {
	for _, ext := range []string{"psd", "psb"} {
		for _, id := range []uint16{1033, 1036} {
			pixels := []byte{1, 2, 3, 0}
			header := []byte{0, 0, 0, 0, 0, 0, 0, 1, 0, 0, 0, 1, 0, 0, 0, 4, 0, 0, 0, 4, 0, 0, 0, 4, 0, 24, 0, 1}
			raw := withResources(swatch(t, ext), block("8BIM", id, append(header, pixels...)))
			m, err := (psd.Adapter{}).Read(t.Context(), bytes.NewReader(raw))
			if err != nil {
				t.Fatal(err)
			}
			d := m.Document
			if d == nil || d.HasComposite == nil || !*d.HasComposite || d.HasThumbnail == nil || !*d.HasThumbnail ||
				len(m.Previews) != 1 || d.LayerCount == nil || *d.LayerCount != 1 || len(d.Layers) != 1 || d.Layers[0].Name != "L1" {
				t.Fatalf("document = %+v, previews = %+v, warnings = %v", d, m.Previews, m.Warnings)
			}
			p := m.Previews[0]
			if p.Type != metadata.PreviewThumbnail || p.Valid != nil || p.Width != 1 || p.Height != 1 ||
				p.Offset == nil || p.Size != 4 || p.Source == "" || !bytes.Equal(raw[*p.Offset:*p.Offset+p.Size], pixels) {
				t.Fatalf("preview = %+v", p)
			}
		}
	}
}

func TestDamagedLayerInfoKeepsResourcesAndPayload(t *testing.T) {
	raw := withResources(swatch(t, "psb"), block("8BIM", 1036, []byte{1, 2}))
	_, at := resourceSpan(raw)
	binary.BigEndian.PutUint64(raw[at+8:], ^uint64(0))
	a := psd.Adapter{}
	m, err := a.Read(t.Context(), bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Warnings) == 0 || m.Document == nil || m.Document.LayerCount != nil || len(m.Document.Layers) != 0 ||
		m.Document.HasThumbnail == nil || !*m.Document.HasThumbnail || len(m.Previews) != 0 {
		t.Fatalf("document = %+v, warnings = %v", m.Document, m.Warnings)
	}
	var out bytes.Buffer
	patch := metadata.Patch{{Field: metadata.Title, Op: metadata.Set, Values: []string{"title"}}}
	if err := a.Rewrite(t.Context(), bytes.NewReader(raw), &out, patch); err != nil {
		t.Fatal(err)
	}
	_, updated := resourceSpan(out.Bytes())
	if !bytes.Equal(out.Bytes()[updated:], raw[at:]) {
		t.Fatal("damaged layer information or composite changed")
	}
}

func TestFlattenedDocumentAndJPEGThumbnailEnvelope(t *testing.T) {
	// Deliberately opaque JPEG payload. The inspector reads only the descriptor.
	header := []byte{0, 0, 0, 1, 0, 0, 0, 1, 0, 0, 0, 1, 0, 0, 0, 4, 0, 0, 0, 4, 0, 0, 0, 3, 0, 24, 0, 1}
	raw := withResources(swatch(t, "psd"), block("8BIM", 1036, append(header, 1, 2, 3)))
	_, at := resourceSpan(raw)
	end := at + 4 + int(binary.BigEndian.Uint32(raw[at:]))
	raw = append(binary.BigEndian.AppendUint32(bytes.Clone(raw[:at]), 0), raw[end:]...)
	m, err := (psd.Adapter{}).Read(t.Context(), bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	if m.Document == nil || m.Document.LayerCount == nil || *m.Document.LayerCount != 0 || len(m.Document.Layers) != 0 ||
		len(m.Previews) != 1 || m.Previews[0].Format != "jpeg" || m.Previews[0].Valid != nil || m.Previews[0].Size != 3 {
		t.Fatalf("document = %+v, previews = %+v", m.Document, m.Previews)
	}
}
