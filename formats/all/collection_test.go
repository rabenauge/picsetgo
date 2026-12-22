package all_test

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"testing"

	"github.com/rabenauge/picsetgo"
	_ "github.com/rabenauge/picsetgo/formats/all"
	"github.com/rabenauge/picsetgo/metadata"
)

func animationFixture(t *testing.T, format string) []byte {
	t.Helper()
	poster := format == "poster"
	if poster {
		format = "png"
	}
	palette := color.Palette{color.RGBA{R: 255, A: 255}, color.RGBA{G: 255, A: 255}}
	first := image.NewPaletted(image.Rect(0, 0, 3, 1), palette)
	last := image.NewPaletted(image.Rect(2, 0, 3, 1), palette)
	last.Pix[0] = 1
	if format == "gif" {
		var b bytes.Buffer
		if err := gif.EncodeAll(&b, &gif.GIF{Image: []*image.Paletted{first, last}, Delay: []int{1, 2}}); err != nil {
			t.Fatal(err)
		}
		return b.Bytes()
	}
	encode := func(i image.Image) []byte {
		b, err := picsetgo.EncodeBytes(&picsetgo.Image{Image: i}, format, nil)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	a, b := encode(first), encode(last)
	if format == "webp" {
		le := binary.LittleEndian
		out := []byte("RIFF....WEBP")
		chunk := func(kind string, p []byte) {
			out = append(out, kind...)
			out = le.AppendUint32(out, uint32(len(p)))
			out = append(out, p...)
			if len(p)%2 == 1 {
				out = append(out, 0)
			}
		}
		chunk("VP8X", []byte{2, 0, 0, 0, 2, 0, 0, 0, 0, 0})
		chunk("ANIM", make([]byte, 6))
		chunk("ANMF", append([]byte{0, 0, 0, 0, 0, 0, 2, 0, 0, 0, 0, 0, 10, 0, 0, 2}, a[12:]...))
		chunk("ANMF", append([]byte{1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 20, 0, 0, 0}, b[12:]...))
		le.PutUint32(out[4:], uint32(len(out)-8))
		return out
	}
	be := binary.BigEndian
	out := bytes.Clone(a[:33])
	chunk := func(kind string, p []byte) {
		out = be.AppendUint32(out, uint32(len(p)))
		start := len(out)
		out = append(out, kind...)
		out = append(out, p...)
		out = be.AppendUint32(out, crc32.ChecksumIEEE(out[start:]))
	}
	count := byte(2)
	if poster {
		count = 1
	}
	chunk("acTL", []byte{0, 0, 0, count, 0, 0, 0, 0})
	for i, p := range [][]byte{a, b} {
		control := make([]byte, 26)
		be.PutUint32(control, uint32(i))
		copy(control[4:12], p[16:24])
		control[15] = byte(i * 2)
		control[21] = byte(i + 1)
		control[23] = 100
		if poster {
			control[3] = 0
		}
		if i == 0 && !poster {
			chunk("fcTL", control)
		}
		for p = p[33:]; len(p) > 0; {
			n := int(be.Uint32(p))
			switch string(p[4:8]) {
			case "PLTE":
				if i == 0 {
					chunk("PLTE", p[8:8+n])
				}
			case "IDAT":
				if i == 0 {
					chunk("IDAT", p[8:8+n])
				} else {
					chunk("fcTL", control)
					chunk("fdAT", append([]byte{0, 0, 0, count}, p[8:8+n]...))
				}
			}
			p = p[12+n:]
		}
	}
	chunk("IEND", nil)
	return out
}

func TestCollectionPlayback(t *testing.T) {
	for _, format := range []string{"gif", "png", "webp"} {
		t.Run(format, func(t *testing.T) {
			data := animationFixture(t, format)
			c, err := picsetgo.OpenCollectionBytes(data)
			if err != nil {
				t.Fatal(err)
			}
			defer c.Close()
			info, err := c.Info(1)
			if err != nil || info.Kind != picsetgo.EntryFrame || info.Delay != 2 || info.X != 2 {
				t.Fatal(info, err)
			}
			img, err := c.Decode(1)
			if err != nil {
				t.Fatal(err)
			}
			if len(img.Frames) != 0 || img.Bounds().Dx() != 3 || color.NRGBAModel.Convert(img.At(0, 0)) != (color.NRGBA{R: 255, A: 255}) || color.NRGBAModel.Convert(img.At(2, 0)) != (color.NRGBA{G: 255, A: 255}) {
				t.Fatal(img.Bounds(), img.At(0, 0), img.At(2, 0))
			}
		})
	}
}

func TestCollectionMetadataAndExport(t *testing.T) {
	data := animationFixture(t, "gif")
	c, err := picsetgo.OpenCollectionBytes(data)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	m, err := c.Metadata(1)
	if err != nil || m.Frame == nil || m.Frame.Ticks != 2 {
		t.Fatal(m, err)
	}
	var out bytes.Buffer
	if err := c.UpdateMetadata(1, &out, metadata.Patch{{Field: metadata.FrameDuration, Op: metadata.Set, Values: []string{"70"}}}); err != nil {
		t.Fatal(err)
	}
	updated, err := picsetgo.OpenCollectionBytes(out.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	defer updated.Close()
	if entries := updated.Entries(); entries[0].Delay != 1 || entries[1].Delay != 7 || c.Entries()[1].Delay != 2 {
		t.Fatal(entries)
	}
	out.Reset()
	if err := c.ExportAll(&out, "png", nil); err != nil {
		t.Fatal(err)
	}
	r, err := zip.NewReader(bytes.NewReader(out.Bytes()), int64(out.Len()))
	if err != nil || len(r.File) != 2 {
		t.Fatal(r, err)
	}
	f, err := r.File[1].Open()
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil || img.Bounds().Dx() != 3 {
		t.Fatal(img, err)
	}
}

func TestSeparateAPNGPoster(t *testing.T) {
	c, err := picsetgo.OpenCollectionBytes(animationFixture(t, "poster"))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	es := c.Entries()
	if len(es) != 2 || es[0].Kind != picsetgo.EntryImage || es[1].Kind != picsetgo.EntryFrame || es[1].SourceIndex != 0 {
		t.Fatal(es)
	}
	img, err := c.Decode(1)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, _, a := img.At(0, 0).RGBA(); a != 0 {
		t.Fatal("poster leaked into animation")
	}
	m, err := c.Metadata(1)
	if err != nil || m.Frame == nil || m.Frame.Ticks != 2 {
		t.Fatal(m, err)
	}
	var dst bytes.Buffer
	if err := c.UpdateMetadata(1, &dst, metadata.Patch{{Field: metadata.FrameDuration, Op: metadata.Set, Values: []string{"50"}}}); err != nil {
		t.Fatal(err)
	}
	updated, err := picsetgo.OpenCollectionBytes(dst.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	defer updated.Close()
	if e := updated.Entries(); e[0].Delay != 0 || e[1].Delay != 5 {
		t.Fatal(e)
	}
}
func TestFrameDisposal(t *testing.T) {
	p := color.Palette{color.Black, color.White}
	a, b, c := image.NewPaletted(image.Rect(0, 0, 3, 1), p), image.NewPaletted(image.Rect(1, 0, 2, 1), p), image.NewPaletted(image.Rect(2, 0, 3, 1), p)
	b.Pix[0], c.Pix[0] = 1, 1
	var buf bytes.Buffer
	if err := gif.EncodeAll(&buf, &gif.GIF{Image: []*image.Paletted{a, b, c}, Delay: []int{1, 1, 1}, Disposal: []byte{1, 3, 1}}); err != nil {
		t.Fatal(err)
	}
	col, err := picsetgo.OpenCollectionBytes(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	defer col.Close()
	img, err := col.Decode(2)
	if err != nil {
		t.Fatal(err)
	}
	if color.GrayModel.Convert(img.At(1, 0)) != (color.Gray{Y: 0}) || color.GrayModel.Convert(img.At(2, 0)) != (color.Gray{Y: 255}) {
		t.Fatal(img)
	}
}

func TestImportReportAPNG(t *testing.T) {
	for _, name := range []string{"png", "poster"} {
		data := animationFixture(t, name)
		img, err := picsetgo.Decode(data)
		if err != nil {
			t.Fatal(err)
		}
		r := img.ImportReport(data)
		if r.Status != picsetgo.ImportLimited || len(r.Findings) != 1 || r.Findings[0].Code != "frames" {
			t.Fatalf("%s: %v", name, r)
		}
		c, err := picsetgo.OpenCollectionBytes(data)
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		frame, err := c.Decode(1)
		if err != nil {
			t.Fatal(err)
		}
		m, err := c.Metadata(1)
		if err != nil {
			t.Fatal(err)
		}
		r = picsetgo.AnalyzeImport(frame, picsetgo.ImportSource{Metadata: m.Metadata, Collection: c, Entry: &m.Entry})
		if r.Status != picsetgo.ImportNoIssue || r.Source.Frames != 1 || r.Source.EntryIndex == nil || *r.Source.EntryIndex != 1 {
			t.Fatal(r)
		}
	}
}
