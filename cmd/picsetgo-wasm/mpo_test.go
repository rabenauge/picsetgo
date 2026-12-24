//go:build js && wasm

package main

import (
	"encoding/binary"
	"syscall/js"
	"testing"

	"github.com/rabenauge/picsetgo/internal/testfixture"
)

func TestMPOBridge(t *testing.T) {
	registerFunctions()
	g := js.Global()
	data := jsBytes(testfixture.MPO(t, binary.LittleEndian))
	list := g.Call("picsetgoCollection", data).Get("entries")
	if list.Length() != 2 || list.Index(1).Get("format").String() != "mpo" {
		t.Fatal(list)
	}
	m := g.Call("picsetgoEntryMetadata", 1).Get("metadata")
	if m.Get("pageIndex").Int() != 1 || m.Get("pageCount").Int() != 2 || m.Get("mpf").Get("type").Int() != 0x020002 || m.Get("fields").Get("comments").Index(0).String() != "second" {
		t.Fatal(g.Get("JSON").Call("stringify", m))
	}
	v := g.Call("picsetgoSelectEntry", 1, map[string]any{"autoOrient": true})
	if v.Get("metadata").Get("height").Int() != 3 {
		t.Fatal(v)
	}
}
