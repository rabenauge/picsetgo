//go:build js && wasm

package main

import (
	"syscall/js"
	"testing"

	"github.com/rabenauge/picsetgo/internal/testfixture"
)

func TestGXT(t *testing.T) {
	registerFunctions()
	g := js.Global()
	defer g.Call("picsetgoClose")
	list := g.Call("picsetgoCollection", jsBytes(testfixture.GXT())).Get("entries")
	if list.Length() != 6 || list.Index(2).Get("sourceIndex").Int() != 1 {
		t.Fatal(list)
	}
	tex := g.Call("picsetgoEntryMetadata", 2).Get("metadata").Get("texture")
	if tex.Get("paletteEntries").Int() != 256 || tex.Get("platform").String() != "PlayStation Vita" {
		t.Fatal(tex)
	}
	img := g.Call("picsetgoSelectEntry", 4).Get("metadata")
	if img.Get("width").Int() != 4 || img.Get("height").Int() != 2 {
		t.Fatal(img)
	}
}
