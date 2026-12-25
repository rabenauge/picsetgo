//go:build js && wasm

package main

import (
	"syscall/js"
	"testing"

	"github.com/rabenauge/picsetgo/internal/testfixture"
)

func TestTGAAndGNFBridge(t *testing.T) {
	registerFunctions()
	g := js.Global()
	g.Call("picsetgoCollection", jsBytes(testfixture.BNTX()))
	g.Call("picsetgoSelectEntry", 1)
	tga := g.Call("picsetgoExport", "tga", 1)
	if !tga.Get("error").IsUndefined() || tga.Get("bytes").Index(2).Int() != 10 {
		t.Fatal(tga.Get("error"))
	}
	if g.Call("picsetgoExport", "tga", 2).Get("error").IsUndefined() {
		t.Fatal("invalid setting accepted")
	}
	gnf := g.Call("picsetgoExport", "gnf", 1)
	if !gnf.Get("error").IsUndefined() || gnf.Get("extension").String() != ".gnf" {
		t.Fatal(gnf.Get("error"))
	}
	entries := g.Call("picsetgoCollection", gnf.Get("bytes")).Get("entries")
	if entries.Length() != 2 {
		t.Fatal(entries)
	}
	m := g.Call("picsetgoEntryMetadata", 1).Get("metadata").Get("texture")
	if m.Get("platform").String() != "PlayStation 4" || m.Get("mipmapCount").Int() != 2 {
		t.Fatal(m)
	}
}

func TestGNFCompressionBridge(t *testing.T) {
	registerFunctions()
	g := js.Global()
	g.Call("picsetgoCollection", jsBytes(testfixture.BNTX()))
	g.Call("picsetgoSelectEntry", 1)
	for _, bad := range []any{map[string]any{"compression": "bc0"}, map[string]any{"mipmaps": 1.5}, map[string]any{"compression": false}} {
		if g.Call("picsetgoExport", "gnf", bad).Get("error").IsUndefined() {
			t.Fatal("accepted", bad)
		}
	}
	out := g.Call("picsetgoExport", "gnf", map[string]any{"compression": "bc7", "mipmaps": 1})
	if !out.Get("error").IsUndefined() {
		t.Fatal(out.Get("error"))
	}
	list := g.Call("picsetgoCollection", out.Get("bytes")).Get("entries")
	if list.Length() != 2 {
		t.Fatal(list)
	}
	m := g.Call("picsetgoEntryMetadata", 1).Get("metadata").Get("texture")
	if m.Get("textureFormat").String() != "BC7_UNORM" {
		t.Fatal(m)
	}
}
