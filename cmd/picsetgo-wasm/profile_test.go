//go:build js && wasm

package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/png"
	"os"
	"syscall/js"
	"testing"
)

func jsBytes(b []byte) js.Value {
	v := js.Global().Get("Uint8Array").New(len(b))
	js.CopyBytesToJS(v, b)
	return v
}

func TestProfileBridge(t *testing.T) {
	registerFunctions()
	g := js.Global()
	open, icc := g.Get("picsetgoOpen"), g.Get("picsetgoICC")
	if icc.Type() != js.TypeFunction {
		t.Fatal("missing ICC bridge")
	}
	var src bytes.Buffer
	if err := png.Encode(&src, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	input := jsBytes(src.Bytes())
	m := open.Invoke(input).Get("metadata")
	if !m.Get("canWriteICC").Truthy() || m.Get("hdr").Get("sampleType").String() != "Integer" {
		t.Fatal("missing PNG details")
	}
	profile := make([]byte, 132)
	binary.BigEndian.PutUint32(profile, 132)
	profile[8] = 4
	copy(profile[12:], "mntrRGB XYZ ")
	copy(profile[36:], "acsp")
	for _, args := range [][]any{{"extract"}, {"remove"}, {"set"}, {"set", jsBytes([]byte("bad"))}, {"set", js.Null()}, {"remove", jsBytes(profile)}, {"invalid"}} {
		if !icc.Invoke(args...).Get("error").Truthy() {
			t.Fatalf("accepted %v", args)
		}
	}
	result := icc.Invoke("set", jsBytes(profile))
	tagged := binaryResult(t, result)
	if result.Get("extension").String() != ".png" || result.Get("mimeType").String() != "image/png" {
		t.Fatal("lost original format")
	}
	if !icc.Invoke("extract").Get("error").Truthy() {
		t.Fatal("download changed the current input")
	}
	for _, metadata := range []js.Value{
		open.Invoke(jsBytes(tagged)).Get("metadata"),
		g.Call("picsetgoConvert", jsBytes(tagged), "png").Get("metadata"),
		g.Get("JSON").Call("parse", g.Call("picsetgoGetMeta", jsBytes(tagged))),
	} {
		color := metadata.Get("color")
		if metadata.Get("iccProfileSize").Int() != len(profile) || color.Get("iccColorSpace").String() != "RGB" || color.Get("renderingIntent").Int() != 0 || !color.Get("iccProfile").IsUndefined() {
			t.Fatal("incorrect profile summary")
		}
	}
	if !bytes.Equal(binaryResult(t, icc.Invoke("extract")), profile) {
		t.Fatal("wrong extracted profile")
	}
	if !bytes.Equal(binaryResult(t, icc.Invoke("remove")), src.Bytes()) {
		t.Fatal("pixel stream changed")
	}
	g.Call("picsetgoClose")
	if !icc.Invoke("extract").Get("error").Truthy() {
		t.Fatal("stale profile")
	}
}

func TestMetadataWithoutPreview(t *testing.T) {
	registerFunctions()
	g := js.Global()
	src, err := os.ReadFile("../../internal/heif/testdata/opaque.heic")
	if err != nil {
		t.Fatal(err)
	}
	r := g.Call("picsetgoOpen", jsBytes(src))
	if r.Get("error").Truthy() || !r.Get("previewError").Truthy() || !r.Get("bytes").IsUndefined() {
		t.Fatal("expected metadata-only HEIC", r.Get("error"))
	}
	m := r.Get("metadata")
	if m.Get("format").String() != "heic" || !m.Get("canWriteICC").Truthy() || m.Get("width").Int() == 0 {
		t.Fatal("missing HEIC properties")
	}
	if !g.Call("picsetgoExport", "png").Get("error").Truthy() {
		t.Fatal("exported stale preview")
	}
}
