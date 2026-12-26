//go:build js && wasm

package main

import (
	"syscall/js"
	"testing"

	"github.com/rabenauge/picsetgo/internal/testfixture"
)

func TestNintendoImport(t *testing.T) {
	registerFunctions()
	g := js.Global()
	defer g.Call("picsetgoClose")
	for key, b := range map[string][]byte{"gtx": testfixture.GTX(), "xtx": testfixture.XTX(), "txtr": testfixture.TXTR(), "bflim": testfixture.BFLIM()} {
		m := g.Call("picsetgoOpen", jsBytes(b)).Get("metadata")
		if m.Get("format").String() != key || m.Get("normalized").Get("texture").Get("textureFormat").String() == "" {
			t.Fatal(key, m)
		}
		if key == "bflim" {
			continue
		}
		entries := g.Call("picsetgoCollection", jsBytes(b)).Get("entries")
		i := entries.Length() - 1
		if i < 1 || entries.Index(i).Get("level").Int() != 1 {
			t.Fatal(key, entries)
		}
		m = g.Call("picsetgoSelectEntry", i).Get("metadata")
		if m.Get("height").Int() != 4 {
			t.Fatal(key, m)
		}
	}
}
