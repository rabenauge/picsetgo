package amigaicon_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/png"
	"os"
	"slices"
	"testing"

	"github.com/rabenauge/picsetgo"
	format "github.com/rabenauge/picsetgo/formats/amigaicon"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/amigaicon"
)

func newIcon(t *testing.T) []byte {
	t.Helper()
	b, err := os.ReadFile("../../testimgs/amigaicon/amigaicon.info")
	if err != nil {
		t.Fatal(err)
	}
	be := binary.BigEndian
	for _, p := range []int{50, 54, 70} {
		be.PutUint32(b[p:], 1)
	}
	add := func(v string) {
		b = be.AppendUint32(b, uint32(len(v)+1))
		b = append(b, v...)
		b = append(b, 0)
	}
	add("SYS:Tools/Example")
	b = be.AppendUint32(b, 4*5)
	add("TITLE=K\xf6ln")
	add("IM1=B$\"!$   /\xc9   \xd0\x60 ")
	add("IM1=,")
	add("VISIBLE")
	add("CON:0/0/100/100")
	return b
}

func TestDiskObjectEditPreservesToolTypesAndImages(t *testing.T) {
	b := newIcon(t)
	var r metadata.Registry
	if err := r.Register(amigaicon.Adapter{}); err != nil {
		t.Fatal(err)
	}
	m, err := r.Read(t.Context(), "amigaicon", bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	if m.Variant != "newicon" || m.Width != 3 || m.Height != 1 || len(m.Previews) != 2 || m.Previews[1].Offset != nil || m.Technical.PaletteSize != 3 || !slices.Equal(m.Fields[amigaicon.ToolTypes], []string{"TITLE=Köln", "VISIBLE"}) || !slices.Equal(m.Fields[amigaicon.DefaultTool], []string{"SYS:Tools/Example"}) || len(m.SourcesFor(amigaicon.ToolWindow)) != 1 {
		t.Fatal(m)
	}
	var out bytes.Buffer
	patch := metadata.Patch{
		{Op: metadata.Set, Field: amigaicon.PositionX, Values: []string{"-17"}},
		{Op: metadata.Remove, Field: amigaicon.PositionY},
		{Op: metadata.Set, Field: amigaicon.StackSize, Values: []string{"8192"}},
	}
	if err := r.Update(t.Context(), "amigaicon", bytes.NewReader(b), &out, patch); err != nil {
		t.Fatal(err)
	}
	want := bytes.Clone(b)
	binary.BigEndian.PutUint32(want[58:], 0xffffffef)
	binary.BigEndian.PutUint32(want[62:], 0x80000000)
	binary.BigEndian.PutUint32(want[74:], 8192)
	if !bytes.Equal(out.Bytes(), want) {
		t.Fatal("unrelated bytes changed")
	}
	m, err = r.Read(t.Context(), "amigaicon", &out)
	if err != nil || len(m.Fields[amigaicon.PositionY]) != 0 || !slices.Equal(m.Fields[amigaicon.PositionX], []string{"-17"}) || !slices.Equal(m.Fields[amigaicon.StackSize], []string{"8192"}) {
		t.Fatal(m, err)
	}
	for _, c := range []metadata.Change{
		{Op: metadata.Set, Field: amigaicon.PositionX, Values: []string{"-2147483648"}},
		{Op: metadata.Set, Field: amigaicon.StackSize, Values: []string{"4294967296"}},
		{Op: metadata.Set, Field: amigaicon.ToolTypes, Values: []string{"IM1="}},
	} {
		out.Reset()
		if err := r.Update(t.Context(), "amigaicon", bytes.NewReader(b), &out, metadata.Patch{c}); err == nil || out.Len() != 0 {
			t.Fatal(c, err)
		}
	}
	ambiguous := bytes.Clone(b)
	binary.BigEndian.PutUint32(ambiguous[88:], 58)
	out.Reset()
	if err := r.Update(t.Context(), "amigaicon", bytes.NewReader(ambiguous), &out, patch); !errors.Is(err, metadata.ErrUnsupported) || out.Len() != 0 {
		t.Fatal(err)
	}
	if _, err := r.Read(t.Context(), "amigaicon", bytes.NewReader(b[:len(b)-2])); err == nil {
		t.Fatal("truncated tool window")
	}
}

func TestARGBAndPNGStates(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 3, 2))
	var out bytes.Buffer
	if err := (format.Encoder{}).Encode(&out, &picsetgo.Image{Image: img}, &format.OS4EncodeOptions{Selected: img}); err != nil {
		t.Fatal(err)
	}
	a := amigaicon.Adapter{}
	m, err := a.Read(t.Context(), bytes.NewReader(out.Bytes()))
	if err != nil || m.Variant != "argb" || len(m.Previews) != 4 || m.Technical.BitsPerPixel != 32 || len(m.Fields[amigaicon.PositionX]) != 0 {
		t.Fatal(m, err)
	}
	for _, p := range m.Previews {
		if p.Type != metadata.PreviewIcon || p.Valid != nil || p.Offset == nil || *p.Offset+p.Size > int64(out.Len()) {
			t.Fatal(p)
		}
	}
	out.Reset()
	if err := png.Encode(&out, img); err != nil {
		t.Fatal(err)
	}
	if amigaicon.Match(out.Bytes()) {
		t.Fatal("ordinary PNG identified as icon")
	}
	pair := append(bytes.Clone(out.Bytes()), out.Bytes()...)
	m, err = a.Read(t.Context(), bytes.NewReader(pair))
	if err != nil || m.Variant != "pngicon" || len(m.Previews) != 2 || *m.Previews[1].Offset != int64(out.Len()) {
		t.Fatal(m, err)
	}
	out.Reset()
	err = a.Rewrite(t.Context(), bytes.NewReader(pair), &out, metadata.Patch{{Op: metadata.Remove, Field: amigaicon.PositionX}})
	if !errors.Is(err, metadata.ErrUnsupported) || out.Len() != 0 {
		t.Fatal(err)
	}
}
