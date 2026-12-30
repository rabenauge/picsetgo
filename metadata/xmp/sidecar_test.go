package xmp_test

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/all"
	"github.com/rabenauge/picsetgo/metadata/xmp"
)

func TestExchange(t *testing.T) {
	m := &metadata.Metadata{Fields: metadata.Fields{metadata.Title: {"Küste & <Hafen>"}, metadata.Authors: {"Ada", "Bob"}, metadata.Keywords: {"A", "B"}}}
	data, err := xmp.Export(m)
	if err != nil {
		t.Fatal(err)
	}
	src, err := xmp.Parse(data)
	if err != nil || !reflect.DeepEqual(src.Fields, m.Fields) {
		t.Fatalf("%v %v", src, err)
	}
	r, err := all.NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	dst := &metadata.Metadata{Format: "png", Fields: metadata.Fields{metadata.Title: {"other"}, metadata.Keywords: {"B", "C"}}}
	plan, err := xmp.PlanImport(r, src, dst, "")
	if !errors.Is(err, metadata.ErrConflict) || len(plan.Patch) != 0 {
		t.Fatal(plan, err)
	}
	for mode, want := range map[metadata.MergeMode]int{metadata.MergeKeep: 1, metadata.MergeUnion: 3, metadata.MergeReplace: 3} {
		p, err := xmp.PlanImport(r, src, dst, mode)
		if err != nil || len(p.Patch) != want {
			t.Fatal(mode, p, err)
		}
	}
	extra := []byte(`<v:custom xmlns:v="urn:vendor">opaque</v:custom>`)
	data = bytes.Replace(data, []byte("</rdf:Description>"), append(bytes.Clone(extra), []byte("</rdf:Description>")...), 1)
	out, err := xmp.Rewrite(data, metadata.Patch{{Field: metadata.Title, Op: metadata.Set, Values: []string{"new"}}})
	if err != nil || !bytes.Contains(out, extra) {
		t.Fatal(err, string(out))
	}
	for _, bad := range [][]byte{nil, []byte("<x>"), make([]byte, metadata.MaxSidecarBytes+1)} {
		if _, err := xmp.Parse(bad); err == nil {
			t.Fatal("accepted invalid packet")
		}
	}
}

func TestFind(t *testing.T) {
	name := filepath.Join(t.TempDir(), "photo")
	if _, err := xmp.Find(name + ".jpg"); !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	for i, suffix := range []string{".XMP", ".jpg.xmp"} {
		if err := os.WriteFile(name+suffix, nil, 0600); err != nil {
			t.Fatal(err)
		}
		got, err := xmp.Find(name + ".jpg")
		if i == 0 && (err != nil || got != name+suffix) || i == 1 && !errors.Is(err, metadata.ErrConflict) {
			t.Fatal(got, err)
		}
	}
}
