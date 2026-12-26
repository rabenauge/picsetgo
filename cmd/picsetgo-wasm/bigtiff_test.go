//go:build js && wasm

package main

import (
	"os"
	"syscall/js"
	"testing"
)

func TestBigTIFFBridge(t *testing.T) {
	registerFunctions()
	g := js.Global()
	defer g.Call("picsetgoClose")
	b, err := os.ReadFile("../../metadata/tiff/testdata/big-be.tif")
	if err != nil {
		t.Fatal(err)
	}
	list := g.Call("picsetgoCollection", jsBytes(b)).Get("entries")
	if list.Length() != 3 || list.Index(1).Get("format").String() != "tiff" {
		t.Fatal(list)
	}
	m := g.Call("picsetgoEntryMetadata", 1).Get("metadata")
	if m.Get("pageIndex").Int() != 1 || m.Get("pageCount").Int() != 3 || m.Get("fields").Get("description").Index(0).String() != "caption 1" {
		t.Fatal(m)
	}
	page := g.Call("picsetgoSelectEntry", 1).Get("metadata")
	if page.Get("width").Int() != 20 || page.Get("height").Int() != 8 || page.Get("meta").Get("variant").String() != "BigTIFF" {
		t.Fatal(page)
	}
}
