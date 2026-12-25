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

func TestBNTXExportBridge(t *testing.T) {
	registerFunctions()
	g := js.Global()
	g.Call("picsetgoCollection", jsBytes(testfixture.BNTX()))
	g.Call("picsetgoSelectEntry", 1)
	out := g.Call("picsetgoExport", "bntx", 2)
	if !out.Get("error").IsUndefined() || out.Get("extension").String() != ".bntx" {
		t.Fatal(out.Get("error"))
	}
	list := g.Call("picsetgoCollection", out.Get("bytes")).Get("entries")
	if list.Length() != 3 || list.Index(2).Get("width").Int() != 1 || list.Index(0).Get("name").String() != "clouds" {
		t.Fatal(list)
	}
}
