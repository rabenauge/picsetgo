//go:build js && wasm

package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"syscall/js"
	"testing"

	"golang.org/x/image/tiff"
)

func TestEPSPreview(t *testing.T) {
	registerFunctions()
	ps := []byte("%!PS-Adobe-3.0 EPSF-3.0\n%%BoundingBox: 0 0 600 400\n%%EndComments\nshowpage")
	pixels := image.NewGray(image.Rect(0, 0, 2, 1))
	pixels.SetGray(1, 0, color.Gray{Y: 123})
	var preview bytes.Buffer
	if err := tiff.Encode(&preview, pixels, nil); err != nil {
		t.Fatal(err)
	}
	header := make([]byte, 30)
	copy(header, "\xc5\xd0\xd3\xc6")
	le := binary.LittleEndian
	le.PutUint32(header[4:], 30)
	le.PutUint32(header[8:], uint32(len(ps)))
	le.PutUint32(header[20:], uint32(30+len(ps)))
	le.PutUint32(header[24:], uint32(preview.Len()))
	header[28], header[29] = 0xff, 0xff
	data := append(append(header, ps...), preview.Bytes()...)
	src := js.Global().Get("Uint8Array").New(len(data))
	js.CopyBytesToJS(src, data)
	result := js.Global().Call("picsetgoConvert", src, "auto")
	out, err := png.Decode(bytes.NewReader(binaryResult(t, result)))
	if err != nil {
		t.Fatal(err)
	}
	meta := result.Get("metadata")
	if meta.Get("format").String() != "eps" || meta.Get("meta").Get("previewEncoding").String() != "tiff" || out.Bounds() != pixels.Bounds() || color.GrayModel.Convert(out.At(1, 0)) != pixels.GrayAt(1, 0) {
		t.Fatalf("EPS metadata %v, PNG %+v", meta, out)
	}
}
