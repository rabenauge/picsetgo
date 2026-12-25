//go:build js && wasm

package main

import (
	"syscall/js"
	"testing"

	"github.com/rabenauge/picsetgo/internal/testfixture"
)

func TestDDSExportBridge(t *testing.T) {
	registerFunctions()
	g := js.Global()
	g.Call("picsetgoCollection", jsBytes(testfixture.BNTX()))
	g.Call("picsetgoSelectEntry", 1)
	if out := g.Call("picsetgoExport", "dds"); out.Get("extension").String() != ".dds" || out.Get("bytes").Index(128).Int() != 29 {
		t.Fatal(out)
	}
	out := g.Call("picsetgoExport", "dds", map[string]any{"compression": "bc3", "mipmaps": 1})
	if !out.Get("error").IsUndefined() {
		t.Fatal(out.Get("error"))
	}
	list := g.Call("picsetgoCollection", out.Get("bytes")).Get("entries")
	if list.Length() != 2 {
		t.Fatal(list)
	}
	if v := g.Call("picsetgoEntryMetadata", 1).Get("metadata").Get("texture").Get("gpuCompression"); v.String() != "BC3" {
		t.Fatal(v)
	}
}
