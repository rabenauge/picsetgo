//go:build js && wasm

package main

import (
	"syscall/js"
	"testing"

	"github.com/rabenauge/picsetgo/internal/testfixture"
)

func TestFITSBridge(t *testing.T) {
	registerFunctions()
	g := js.Global()
	entries := g.Call("picsetgoCollection", jsBytes(testfixture.FITS())).Get("entries")
	if entries.Length() != 2 || entries.Index(1).Get("name").String() != "RGB" {
		t.Fatal(entries)
	}
	m := g.Call("picsetgoEntryMetadata", 0).Get("metadata").Get("fits")
	if m.IsUndefined() || m.Get("hdu").Int() != 2 || m.Get("primaryKeywords").Get("OBSERVER").Index(0).String() != "Ada" {
		t.Fatal(m)
	}
	img := g.Call("picsetgoSelectEntry", 1).Get("metadata")
	if img.Get("width").Int() != 1 || img.Get("normalized").Get("fits").Get("channels").Int() != 3 {
		t.Fatal(img)
	}
}

func TestAstronomyBridge(t *testing.T) {
	registerFunctions()
	g := js.Global()
	for _, tc := range []struct {
		key string
		src []byte
	}{{"xisf", testfixture.XISF()}, {"ser", testfixture.SER()}} {
		entries := g.Call("picsetgoCollection", jsBytes(tc.src)).Get("entries")
		if entries.Length() != 2 {
			t.Fatal(entries)
		}
		selected := g.Call("picsetgoSelectEntry", 1).Get("metadata")
		if selected.Get("normalized").Get(tc.key).IsUndefined() {
			t.Fatal(tc.key)
		}
		out := g.Call("picsetgoExport", "fits", -64)
		if out.Get("bytes").IsUndefined() {
			t.Fatal(out.Get("error"))
		}
		g.Call("picsetgoCollection", out.Get("bytes"))
		if g.Call("picsetgoEntryMetadata", 0).Get("metadata").Get("fits").Get("bitpix").Int() != -64 {
			t.Fatal("wrong BITPIX")
		}
	}
}
