//go:build js && wasm

package main

import (
	"os"
	"syscall/js"
	"testing"
)

func TestRetroBridge(t *testing.T) {
	registerFunctions()
	g := js.Global()
	defer g.Call("picsetgoClose")
	data, err := os.ReadFile("../../testimgs/iff/ilbm_ham8_aga_gradient.iff")
	if err != nil {
		t.Fatal(err)
	}
	input := jsBytes(data)
	for _, m := range []js.Value{
		g.Call("picsetgoOpen", input).Get("metadata"),
		g.Call("picsetgoConvert", input, "png").Get("metadata"),
		g.Get("JSON").Call("parse", g.Call("picsetgoGetMeta", input)),
	} {
		r := m.Get("retro")
		if !r.Truthy() || r.Get("chipset").String() != "AGA" || r.Get("colorModel").String() != "HAM8" ||
			r.Get("palette").Length() != 64 || r.Get("colorRegisters").Index(0).Get("value").Int() != 0xff00 ||
			r.Get("componentCounts").Get("BODY").Int() != 1 || !r.Get("nativeComponents").IsUndefined() {
			t.Fatal("missing or incorrect IFF summary", r)
		}
	}
}
