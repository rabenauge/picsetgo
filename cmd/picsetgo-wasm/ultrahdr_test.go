//go:build js && wasm

package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/jpeg"
	"syscall/js"
	"testing"
)

func TestUltraHDRBridge(t *testing.T) {
	registerFunctions()
	var b bytes.Buffer
	if err := jpeg.Encode(&b, image.NewGray(image.Rect(0, 0, 2, 1)), nil); err != nil {
		t.Fatal(err)
	}
	tagged := func(attrs string) []byte {
		xmp := "http://ns.adobe.com/xap/1.0/\x00" + `<rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#"><rdf:Description xmlns:g="http://ns.adobe.com/hdr-gain-map/1.0/" g:Version="1.0" ` + attrs + `/></rdf:RDF>`
		out := binary.BigEndian.AppendUint16([]byte{255, 216, 255, 225}, uint16(len(xmp)+2))
		return append(append(out, xmp...), b.Bytes()[2:]...)
	}
	data := append(tagged(""), tagged(`g:GainMapMax="2" g:HDRCapacityMax="2"`)...)
	out := js.Global().Call("picsetgoOpen", jsBytes(data))
	if out.Get("error").Truthy() {
		t.Fatal(out.Get("error").String())
	}
	m := out.Get("metadata")
	if m.Get("canWriteICC").Bool() || !m.Get("hdr").Get("isHDR").Bool() || m.Get("hdr").Get("gainMap").Get("width").Int() != 2 {
		t.Fatal(js.Global().Get("JSON").Call("stringify", m).String())
	}
}
