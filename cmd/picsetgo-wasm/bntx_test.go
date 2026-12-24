//go:build js && wasm

package main

import (
	"syscall/js"
	"testing"

	"github.com/rabenauge/picsetgo/internal/testfixture"
)

func TestBNTXBridge(t *testing.T) {
	registerFunctions()
	g := js.Global()
	entries := g.Call("picsetgoCollection", jsBytes(testfixture.BNTX())).Get("entries")
	if entries.Length() != 5 || entries.Index(4).Get("layer").Int() != 1 {
		t.Fatal(entries)
	}
	m := g.Call("picsetgoEntryMetadata", 4).Get("metadata").Get("texture")
	if m.IsUndefined() || m.Get("textureFormat").String() != "ASTC_6x6" {
		t.Fatal(m)
	}
	img := g.Call("picsetgoSelectEntry", 4).Get("metadata")
	if img.Get("width").Int() != 3 || img.Get("height").Int() != 2 {
		t.Fatal(img)
	}
}
