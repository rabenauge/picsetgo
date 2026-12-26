//go:build js && wasm

package main

import (
	"syscall/js"
	"testing"

	"github.com/rabenauge/picsetgo/internal/testfixture"
)

func TestCTRImport(t *testing.T) {
	registerFunctions()
	g := js.Global()
	defer g.Call("picsetgoClose")
	m := g.Call("picsetgoOpen", jsBytes(testfixture.BCLIM())).Get("metadata")
	if m.Get("format").String() != "bclim" || m.Get("normalized").Get("texture").Get("textureFormat").String() != "RGBA8" {
		t.Fatal(m)
	}
	list := g.Call("picsetgoCollection", jsBytes(testfixture.CTPK())).Get("entries")
	if list.Length() != 3 || list.Index(2).Get("level").Int() != 1 {
		t.Fatal(list)
	}
	tex := g.Call("picsetgoEntryMetadata", 2).Get("metadata").Get("texture")
	if tex.Get("name").String() != "mask.tga" || tex.Get("gpuCompression").String() != "ETC1A4" {
		t.Fatal(tex)
	}
	m = g.Call("picsetgoSelectEntry", 2).Get("metadata")
	if m.Get("width").Int() != 8 || m.Get("height").Int() != 4 {
		t.Fatal(m)
	}
}
