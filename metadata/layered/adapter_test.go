package layered

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"io"
	"strings"
	"testing"

	"github.com/rabenauge/picsetgo/metadata"
)

func archive(t *testing.T, entries ...string) []byte {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for i := 0; i < len(entries); i += 2 {
		w, err := z.Create(entries[i])
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(w, entries[i+1]); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// The PNG only has an IHDR. Reading any pixels would fail.
func header(t *testing.T, width, height int) string {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, width, height))); err != nil {
		t.Fatal(err)
	}
	return b.String()[:33]
}

func TestOpenRaster(t *testing.T) {
	const stack = `<image w="30" h="20" xres="90" yres="120" version="0.0.6">
	<stack><stack name="Über &amp; unter" visibility="hidden">
	<layer name="ink" src="data/ink.png" opacity="0.25" composite-op="svg:multiply"/>
	</stack><layer name="ground"/></stack></image>`
	b := archive(t, "stack.xml", stack, "data/ink.png", "bad pixels", "mimetype", "image/openraster",
		"Thumbnails/thumbnail.png", header(t, 3, 2), "mergedimage.png", header(t, 30, 20))
	if got := Detect(bytes.NewReader(b), int64(len(b))); got != "openraster" {
		t.Fatalf("Detect = %q", got)
	}
	src := bytes.NewReader(append([]byte("skip"), b...))
	src.Seek(4, io.SeekStart)
	m, err := (Adapter{Format: "openraster"}).Read(t.Context(), src)
	if err != nil {
		t.Fatal(err)
	}
	d := m.Document
	if m.Width != 30 || m.Height != 20 || d.Width != 30 || d.Height != 20 || *d.LayerCount != 2 || len(d.Layers) != 3 ||
		!*d.HasComposite || !*d.HasThumbnail || m.Technical.FileSize != int64(len(b)) || m.Technical.FormatVersion != "0.0.6" {
		t.Fatalf("document = %+v, technical = %+v", d, m.Technical)
	}
	if d.XResolution != 90 || d.YResolution != 120 || *m.Technical.DPI != (metadata.Resolution{X: 90, Y: 120}) ||
		len(m.Native) != 1 || string(m.Native[0].Data) != stack || !m.FieldSources[metadata.XResolution][0].Selected {
		t.Fatalf("density = %+v, sources = %+v", m.Technical.DPI, m.FieldSources)
	}
	group, ink, ground := d.Layers[0], d.Layers[1], d.Layers[2]
	if group.Name != "Über & unter" || !group.Group || *group.Visible || ink.Name != "ink" || ink.Group ||
		ink.Depth != 1 || ink.BlendMode != "svg:multiply" || *ink.Opacity != 0.25 || !*ink.Visible ||
		ground.Depth != 0 || *ground.Opacity != 1 {
		t.Fatalf("layers = %+v", d.Layers)
	}
	if len(m.Previews) != 2 || m.Previews[0].Type != metadata.PreviewThumbnail || m.Previews[0].Width != 3 ||
		m.Previews[1].Type != metadata.PreviewImage || m.Previews[1].Height != 20 || m.Previews[1].Valid != nil ||
		m.Previews[1].Offset != nil || m.Previews[1].Size != 33 {
		t.Fatalf("previews = %+v", m.Previews)
	}
}

func TestKrita(t *testing.T) {
	const doc = `<!DOCTYPE DOC><DOC xmlns="http://www.calligra.org/DTD/krita" editor="Krita" syntaxVersion="2.0">
	<IMAGE mime="application/x-kra" width="600" height="800" x-res="300.5" y-res="144">
	<layers><layer nodetype="grouplayer" name="group" visible="1"><layers>
	<layer nodetype="paintlayer" name="red" opacity="128" visible="0" compositeop="normal"/>
	</layers></layer></layers><other><layer name="unrelated"/></other></IMAGE></DOC>`
	const info = `<document-info><about><title>Winter</title><abstract>Study &amp; notes</abstract></about>
	<author><full-name>J. May</full-name></author></document-info>`
	b := archive(t, "maindoc.xml", doc, "preview.png", header(t, 6, 8), "documentinfo.xml", info)
	if got := Detect(bytes.NewReader(b), int64(len(b))); got != "krita" {
		t.Fatalf("Detect = %q", got)
	}
	m, err := (Adapter{Format: "krita"}).Read(t.Context(), bytes.NewBuffer(b))
	if err != nil {
		t.Fatal(err)
	}
	d := m.Document
	if len(m.Native) != 2 || string(m.Native[1].Data) != info || m.Fields[metadata.Title][0] != "Winter" ||
		m.Fields[metadata.Description][0] != "Study & notes" || m.Fields[metadata.Authors][0] != "J. May" ||
		*m.FieldSources[metadata.Authors][0].NativeIndex != 1 {
		t.Fatalf("document information = %+v", m.Fields)
	}
	if *d.HasComposite || !*d.HasThumbnail || m.Width != 600 || m.Height != 800 ||
		d.XResolution != 300.5 || d.YResolution != 144 || *d.LayerCount != 1 || len(d.Layers) != 2 ||
		!d.Layers[0].Group || !*d.Layers[0].Visible || d.Layers[1].Depth != 1 || *d.Layers[1].Visible ||
		*d.Layers[1].Opacity != 128.0/255 || d.Layers[1].BlendMode != "normal" || d.Layers[1].Name != "red" ||
		len(m.Previews) != 1 || m.Previews[0].Source != "preview.png" {
		t.Fatalf("document = %+v, previews = %+v", d, m.Previews)
	}
}

func TestInvalidArchives(t *testing.T) {
	const mime = "image/openraster"
	const start = `<image w="1" h="1"><stack>`
	const end = `</stack></image>`
	for _, b := range [][]byte{
		archive(t, "mimetype", mime, "stack.xml", start+end, "stack.xml", start+end),
		archive(t, "mimetype", mime, "stack.xml", start+end+start+end),
		archive(t, "mimetype", mime, "stack.xml", start+`<layer opacity="NaN"/>`+end),
		archive(t, "mimetype", mime, "stack.xml", start+strings.Repeat("<a>", 300)+strings.Repeat("</a>", 300)+end),
		archive(t, "mimetype", mime, "stack.xml", start+strings.Repeat(" ", 4<<20)+end),
		archive(t, "mimetype", "application/x-krita", "stack.xml", start+end),
		archive(t, "mimetype", mime, "stack.xml", start),
	} {
		if _, err := (Adapter{Format: "openraster"}).Read(t.Context(), bytes.NewReader(b)); err == nil {
			t.Error("invalid archive accepted")
		}
	}
	b := archive(t, "maindoc.xml", `<DOC editor="Other"><IMAGE mime="application/x-kra"/></DOC>`)
	if got := Detect(bytes.NewReader(b), int64(len(b))); got != "" {
		t.Fatalf("unrelated ZIP detected as %q", got)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := (Adapter{Format: "krita"}).Read(ctx, bytes.NewReader(b)); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled read = %v", err)
	}
}
