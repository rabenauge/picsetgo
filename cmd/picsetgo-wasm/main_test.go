//go:build js && wasm

package main

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"os"
	"slices"
	"strings"
	"syscall/js"
	"testing"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/testfixture"
)

func TestBrowserBridge(t *testing.T) {
	registerFunctions()
	global := js.Global()
	convert := global.Get("picsetgoConvert")
	formats := global.Get("picsetgoExportFormats")
	if convert.Type() != js.TypeFunction || formats.Type() != js.TypeFunction {
		t.Fatal("binary conversion and export discovery must be available to JavaScript")
	}

	pixels := []byte("P3\n2 1\n255\n255 0 0 0 0 255\n")
	input := js.Global().Get("Uint8Array").New(len(pixels)+5).Call("subarray", 5)
	js.CopyBytesToJS(input, pixels)

	t.Run("binary PNG and source metadata", func(t *testing.T) {
		result := convert.Invoke(input, "auto")
		if result.Get("format").String() != "png" || result.Get("mimeType").String() != "image/png" || result.Get("extension").String() != ".png" {
			t.Fatalf("unexpected PNG response: %v", global.Get("JSON").Call("stringify", result))
		}
		metadata := result.Get("metadata")
		if metadata.Get("format").String() != "ppm" || metadata.Get("width").Int() != 2 || metadata.Get("height").Int() != 1 || metadata.Get("meta").Get("variant").String() != "P3" {
			t.Fatalf("unexpected source metadata: %v", global.Get("JSON").Call("stringify", metadata))
		}
		out, err := png.Decode(bytes.NewReader(binaryResult(t, result)))
		if err != nil {
			t.Fatal(err)
		}
		if out.Bounds() != image.Rect(0, 0, 2, 1) || color.NRGBAModel.Convert(out.At(1, 0)) != (color.NRGBA{B: 255, A: 255}) {
			t.Fatal("incorrect PNG dimensions or blue pixel")
		}
	})

	t.Run("Nikon camera preview", func(t *testing.T) {
		data := testfixture.ReadGzip(t, "../../testimgs/cameraraw/nikon-d2h.nef.gz", 3236017)
		src := global.Get("Uint8Array").New(len(data))
		js.CopyBytesToJS(src, data)
		result := convert.Invoke(src, "auto")
		pixels, err := png.DecodeConfig(bytes.NewReader(binaryResult(t, result)))
		if err != nil {
			t.Fatal(err)
		}
		m := result.Get("metadata")
		if m.Get("format").String() != "cameraraw" || m.Get("meta").Get("rawFormat").String() != "nef" || pixels.Width != 570 || pixels.Height != 375 {
			t.Fatalf("camera RAW metadata %v, PNG %+v", m, pixels)
		}
	})
	t.Run("16-bit Photoshop composite", func(t *testing.T) {
		data, err := os.ReadFile("../../testimgs/psd/swatches.psb")
		if err != nil {
			t.Fatal(err)
		}
		src := global.Get("Uint8Array").New(len(data))
		js.CopyBytesToJS(src, data)
		result := convert.Invoke(src, "png")
		out, err := png.Decode(bytes.NewReader(binaryResult(t, result)))
		if err != nil {
			t.Fatal(err)
		}
		r, g, b, _ := out.At(2, 1).RGBA()
		if r != 20505 || g != 21337 || b != 27003 || result.Get("metadata").Get("meta").Get("version").Int() != 2 {
			t.Fatalf("PSB export pixel %v; metadata %v", out.At(2, 1), result.Get("metadata"))
		}
	})

	t.Run("registry exports", func(t *testing.T) {
		descriptors := formats.Invoke()
		if !global.Get("Array").Call("isArray", descriptors).Bool() {
			t.Fatal("expected export descriptor array")
		}
		var names []string
		for i := range descriptors.Length() {
			info := descriptors.Index(i)
			if info.Get("extensions").Length() == 0 || info.Get("mimeTypes").Length() == 0 || info.Get("description").String() == "" {
				t.Fatalf("incomplete export descriptor: %v", global.Get("JSON").Call("stringify", info))
			}
			names = append(names, info.Get("format").String())
		}
		if !slices.Equal(names, picsetgo.RegisteredExportFormats()) {
			t.Fatalf("bridge exports %v differ from Go registry", names)
		}
		result := convert.Invoke(input, "gif")
		if result.Get("mimeType").String() != "image/gif" {
			t.Fatalf("explicit GIF export failed: %v", result.Get("error"))
		}
		stillGIF := binaryResult(t, result)
		if _, err := gif.Decode(bytes.NewReader(stillGIF)); err != nil {
			t.Fatal(err)
		}
		still := global.Get("Uint8Array").New(len(stillGIF))
		js.CopyBytesToJS(still, stillGIF)
		if got := convert.Invoke(still, "auto").Get("format").String(); got != "png" {
			t.Fatalf("auto chose %s for a single-frame GIF", got)
		}
	})

	t.Run("standard image inputs", func(t *testing.T) {
		src := image.NewNRGBA(image.Rect(0, 0, 3, 2))
		for _, format := range []string{"jpeg", "png"} {
			var encoded bytes.Buffer
			var err error
			if format == "jpeg" {
				err = jpeg.Encode(&encoded, src, nil)
			} else {
				err = png.Encode(&encoded, src)
			}
			if err != nil {
				t.Fatal(err)
			}
			data := global.Get("Uint8Array").New(encoded.Len())
			js.CopyBytesToJS(data, encoded.Bytes())
			result := convert.Invoke(data, "png")
			if !result.Get("error").IsUndefined() {
				t.Fatal(result.Get("error"))
			}
			metadata := result.Get("metadata")
			if metadata.Get("format").String() != format || metadata.Get("width").Int() != 3 || metadata.Get("height").Int() != 2 {
				t.Fatalf("incorrect %s metadata", format)
			}
		}
	})

	t.Run("PNG icon to ARGB", func(t *testing.T) {
		src := image.NewNRGBA(image.Rect(0, 0, 2, 2))
		var encoded bytes.Buffer
		if err := png.Encode(&encoded, src); err != nil {
			t.Fatal(err)
		}
		dual := append(bytes.Clone(encoded.Bytes()), encoded.Bytes()...)
		data := global.Get("Uint8Array").New(len(dual))
		js.CopyBytesToJS(data, dual)
		result := convert.Invoke(data, "amigaicon")
		metadata := result.Get("metadata")
		if metadata.Get("format").String() != "amigaicon" || metadata.Get("meta").Get("imageCount").Int() != 2 {
			t.Fatalf("unexpected PNG icon metadata: %v", global.Get("JSON").Call("stringify", metadata))
		}
		icon, err := picsetgo.Decode(binaryResult(t, result))
		if err != nil || icon.Meta["variant"] != "argb" || icon.Meta["imageCount"] != 2 {
			t.Fatalf("unexpected exported icon %v, %v", icon, err)
		}
	})

	t.Run("OpenRaster export and import", func(t *testing.T) {
		result := convert.Invoke(input, "openraster")
		if !result.Get("error").IsUndefined() || result.Get("extension").String() != ".ora" ||
			result.Get("mimeType").String() != "image/openraster" {
			t.Fatalf("unexpected OpenRaster export: %v", result.Get("error"))
		}
		preview := convert.Invoke(result.Get("bytes"), "png")
		if !preview.Get("error").IsUndefined() {
			t.Fatal(preview.Get("error"))
		}
		metadata := preview.Get("metadata")
		if metadata.Get("format").String() != "openraster" || metadata.Get("meta").Get("layerCount").Int() != 1 {
			t.Fatalf("unexpected OpenRaster metadata: %v", global.Get("JSON").Call("stringify", metadata))
		}
	})

	t.Run("TPL texture export and import", func(t *testing.T) {
		result := convert.Invoke(input, "tpl")
		if !result.Get("error").IsUndefined() || result.Get("extension").String() != ".tpl" {
			t.Fatalf("unexpected TPL export: %v", result.Get("error"))
		}
		preview := convert.Invoke(result.Get("bytes"), "png")
		out, err := png.Decode(bytes.NewReader(binaryResult(t, preview)))
		if err != nil {
			t.Fatal(err)
		}
		if out.Bounds() != image.Rect(0, 0, 2, 1) ||
			color.NRGBAModel.Convert(out.At(1, 0)) != (color.NRGBA{B: 255, A: 255}) {
			t.Fatalf("unexpected output bounds or pixel: %v, %v", out.Bounds(), out.At(1, 0))
		}
	})

	t.Run("XBM and ICNS exports and imports", func(t *testing.T) {
		for _, format := range []string{"xbm", "icns"} {
			result := convert.Invoke(input, format)
			if !result.Get("error").IsUndefined() || result.Get("extension").String() != "."+format {
				t.Fatalf("unexpected %s export: %v", format, result.Get("error"))
			}
			preview := convert.Invoke(result.Get("bytes"), "png")
			binaryResult(t, preview)
			if got := preview.Get("metadata").Get("format").String(); got != format {
				t.Fatalf("detected %q, want %q", got, format)
			}
		}
	})

	t.Run("KTX2 texture export and import", func(t *testing.T) {
		result := convert.Invoke(input, "ktx2")
		if !result.Get("error").IsUndefined() || result.Get("extension").String() != ".ktx2" {
			t.Fatalf("unexpected KTX2 export: %v", result.Get("error"))
		}
		preview := convert.Invoke(result.Get("bytes"), "png")
		out, err := png.Decode(bytes.NewReader(binaryResult(t, preview)))
		if err != nil {
			t.Fatal(err)
		}
		if out.Bounds() != image.Rect(0, 0, 2, 1) ||
			color.NRGBAModel.Convert(out.At(1, 0)) != (color.NRGBA{B: 255, A: 255}) {
			t.Fatalf("unexpected output bounds or pixel: %v, %v", out.Bounds(), out.At(1, 0))
		}
	})

	t.Run("JPEG TIFF BMP QOI and OpenEXR exports", func(t *testing.T) {
		for _, tc := range []struct{ format, extension, signature string }{
			{"jpeg", ".jpg", "\xff\xd8"},
			{"tiff", ".tif", "II\x2a\x00"},
			{"bmp", ".bmp", "BM"},
			{"qoi", ".qoi", "qoif"},
			{"openexr", ".exr", "\x76\x2f\x31\x01"},
		} {
			t.Run(tc.format, func(t *testing.T) {
				result := convert.Invoke(input, tc.format)
				if !result.Get("error").IsUndefined() || result.Get("extension").String() != tc.extension {
					t.Fatalf("unexpected export: %v", result.Get("error"))
				}
				if data := binaryResult(t, result); !bytes.HasPrefix(data, []byte(tc.signature)) {
					t.Fatalf("incorrect %s signature", tc.format)
				}
			})
		}
	})

	t.Run("animated GIF", func(t *testing.T) {
		fixture, err := os.ReadFile("../../testimgs/gif/disposal-opaque.gif")
		if err != nil {
			t.Fatal(err)
		}
		animation := global.Get("Uint8Array").New(len(fixture))
		js.CopyBytesToJS(animation, fixture)
		result := convert.Invoke(animation, "auto")
		out, err := gif.DecodeAll(bytes.NewReader(binaryResult(t, result)))
		if err != nil {
			t.Fatal(err)
		}
		if result.Get("format").String() != "gif" || len(out.Image) != 4 || !slices.Equal(out.Delay, []int{3, 7, 11, 13}) {
			t.Fatal("auto export lost animation frames or timing")
		}
	})

	t.Run("recoverable invalid calls", func(t *testing.T) {
		cases := [][]any{
			nil,
			{input},
			{input, 42},
			{nil, "auto"},
			{global.Get("Uint16Array").New(1), "auto"},
			{global.Get("Uint8Array").New(0), "auto"},
			{global.Get("Uint8Array").New(10), "auto"},
			{input, "unknown"},
		}
		for _, args := range cases {
			if result := convert.Invoke(args...); result.Get("error").Type() != js.TypeString || result.Get("error").String() == "" {
				t.Fatal("invalid call needs an error response")
			}
		}
		maxInput := global.Get("picsetgoMaxInputBytes").Int()
		oversized := global.Get("Uint8Array").New(maxInput + 1)
		if result := convert.Invoke(oversized, "auto"); !strings.Contains(result.Get("error").String(), "limit") {
			t.Fatalf("oversized input must fail before decoding: %v", result)
		}
		if got := convert.Invoke(input, "png").Get("format").String(); got != "png" {
			t.Fatalf("subsequent valid conversion failed: %s", got)
		}
	})

	t.Run("legacy calls", func(t *testing.T) {
		if result := global.Call("picsetgoToImage", input).String(); !strings.HasPrefix(result, "data:image/png;base64,") {
			t.Fatalf("unexpected legacy data URL: %s", result)
		}
		meta := global.Get("JSON").Call("parse", global.Call("picsetgoGetMeta", input))
		if meta.Get("format").String() != "ppm" || meta.Get("warnings").IsUndefined() || meta.Get("meta").Get("width").Int() != 2 {
			t.Fatal("legacy JSON metadata missing")
		}
	})
}

func binaryResult(t *testing.T, response js.Value) []byte {
	t.Helper()
	value := response.Get("bytes")
	if !value.InstanceOf(js.Global().Get("Uint8Array")) {
		t.Fatalf("missing Uint8Array output: %v", response.Get("error"))
	}
	result := make([]byte, value.Length())
	js.CopyBytesToGo(result, value)
	return result
}

func TestFormatCapabilitiesBridge(t *testing.T) {
	registerFunctions()
	query := js.Global().Get("picsetgoFormatCapabilities")
	if query.Type() != js.TypeFunction {
		t.Fatal("missing format capability query")
	}
	entry := query.Invoke(" PNG ")
	if entry.Get("format").String() != "png" || !entry.Get("canDecode").Bool() ||
		entry.Get("decoderCapabilities").Get("supportsAnimation").Bool() ||
		entry.Get("encoder").Get("maxBitDepth").Int() != 16 || !entry.Get("metadata").Get("canWriteICC").Bool() {
		t.Fatal("incomplete PNG capabilities")
	}
	all := query.Invoke()
	var found bool
	for i := 0; i < all.Length(); i++ {
		c := all.Index(i)
		if c.Get("format").String() == "heic" {
			found = true
			if c.Get("canDecode").Bool() || !c.Get("metadata").Get("canRead").Bool() {
				t.Fatal("HEIC availability differs from the WASM build")
			}
		}
	}
	if !found {
		t.Fatal("missing HEIC entry")
	}
	for _, args := range [][]any{{"bad-format"}, {""}, {123}, {"png", "gif"}} {
		if query.Invoke(args...).Get("error").Type() != js.TypeString {
			t.Fatalf("invalid arguments accepted: %v", args)
		}
	}
}

func TestCollectionBridge(t *testing.T) {
	registerFunctions()
	g := js.Global()
	var data bytes.Buffer
	p := color.Palette{color.Black, color.White}
	a, b := image.NewPaletted(image.Rect(0, 0, 1, 1), p), image.NewPaletted(image.Rect(0, 0, 1, 1), p)
	b.Pix[0] = 1
	if err := gif.EncodeAll(&data, &gif.GIF{Image: []*image.Paletted{a, b}, Delay: []int{1, 2}}); err != nil {
		t.Fatal(err)
	}
	input := g.Get("Uint8Array").New(data.Len())
	js.CopyBytesToJS(input, data.Bytes())
	list := g.Get("picsetgoCollection")
	if list.Type() != js.TypeFunction {
		t.Fatal("missing collection")
	}
	if entries := list.Invoke(input).Get("entries"); entries.Length() != 2 || entries.Index(1).Get("delay").Int() != 2 {
		t.Fatal(entries)
	}
	details := g.Get("picsetgoEntryMetadata").Invoke(1)
	if details.Get("frame").Get("ticks").Int() != 2 {
		t.Fatal(details)
	}
	update := g.Get("picsetgoUpdateEntryMetadata")
	if update.Type() != js.TypeFunction {
		t.Fatal("missing entry metadata edits")
	}
	copy := update.Invoke(1, `[{"op":"set","field":"frameDuration","values":["60"]}]`)
	edited, err := gif.DecodeAll(bytes.NewReader(binaryResult(t, copy)))
	if err != nil || edited.Delay[0] != 1 || edited.Delay[1] != 6 {
		t.Fatal(edited, err)
	}
	if g.Get("picsetgoEntryMetadata").Invoke(1).Get("frame").Get("ticks").Int() != 2 {
		t.Fatal("mutated source")
	}
	selectEntry := g.Get("picsetgoSelectEntry")
	for _, i := range []any{-1, 2, 1.2, "1", float64(1 << 32)} {
		if selectEntry.Invoke(i).Get("error").IsUndefined() {
			t.Fatal(i)
		}
	}
	result := selectEntry.Invoke(1)
	if result.Get("entry").Get("index").Int() != 1 {
		t.Fatal(result)
	}
	out, err := png.Decode(bytes.NewReader(binaryResult(t, g.Get("picsetgoExport").Invoke("png"))))
	if err != nil || color.GrayModel.Convert(out.At(0, 0)) != (color.Gray{Y: 255}) {
		t.Fatal(out, err)
	}
	if got := g.Get("picsetgoExportAll").Invoke("png"); got.Get("mimeType").String() != "application/zip" {
		t.Fatal(got)
	}
	g.Get("picsetgoClose").Invoke()
	if selectEntry.Invoke(0).Get("error").IsUndefined() {
		t.Fatal("closed")
	}
}

func TestOrientationBridge(t *testing.T) {
	registerFunctions()
	defer closeSource()
	b := testfixture.OrientedPNG(t, 6)
	input := js.Global().Get("Uint8Array").New(len(b))
	js.CopyBytesToJS(input, b)
	for _, auto := range []bool{false, true} {
		opts := map[string]any{"autoOrient": auto}
		result := js.Global().Call("picsetgoOpen", input, opts)
		want := image.Pt(3, 2)
		if auto {
			want = image.Pt(2, 3)
		}
		converted := js.Global().Call("picsetgoConvert", input, "png", map[string]any{"autoOrient": auto, "policy": "none"})
		for _, r := range []js.Value{result, converted, js.Global().Call("picsetgoSelectEntry", 0, opts), js.Global().Call("picsetgoExport", "png")} {
			got, err := png.Decode(bytes.NewReader(binaryResult(t, r)))
			if err != nil || got.Bounds().Size() != want {
				t.Fatal(auto, err)
			}
		}
	}
}

func TestPixelReportBridge(t *testing.T) {
	registerFunctions()
	defer closeSource()
	var buf bytes.Buffer
	src := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	src.SetNRGBA(1, 0, color.NRGBA{G: 123, A: 89})
	if err := png.Encode(&buf, src); err != nil {
		t.Fatal(err)
	}
	b := js.Global().Get("Uint8Array").New(buf.Len())
	js.CopyBytesToJS(b, buf.Bytes())
	global := js.Global()
	global.Call("picsetgoOpen", b)
	if !global.Call("picsetgoExport", "png").Get("pixelReport").IsUndefined() {
		t.Fatal("unexpected legacy report")
	}
	opts := map[string]any{"policy": "none", "pixelReport": true}
	result := global.Call("picsetgoConvert", b, "jpeg", opts)
	r := result.Get("pixelReport")
	if r.IsUndefined() || r.Get("status").String() != "changed" || r.Get("lostTransparency").Int() != 2 || result.Get("bytes").IsUndefined() {
		t.Fatal("missing JPEG comparison")
	}
	opts["strictPixels"] = true
	result = global.Call("picsetgoExport", "jpeg", opts)
	if result.Get("error").IsUndefined() || !result.Get("bytes").IsUndefined() || result.Get("pixelReport").IsUndefined() {
		t.Fatal("expected blocked export with report")
	}
	result = global.Call("picsetgoExport", "png", opts)
	if result.Get("pixelReport").Get("status").String() != "identical" || result.Get("bytes").IsUndefined() {
		t.Fatal("failed PNG after strict rejection")
	}
	opts["pixelReport"] = "true"
	if global.Call("picsetgoExport", "png", opts).Get("error").IsUndefined() {
		t.Fatal("invalid option accepted")
	}
}

func TestImportReportBridge(t *testing.T) {
	registerFunctions()
	defer closeSource()
	g := js.Global()
	input := func(name string) js.Value {
		data, err := os.ReadFile("../../testimgs/" + name)
		if err != nil {
			t.Fatal(err)
		}
		b := g.Get("Uint8Array").New(len(data))
		js.CopyBytesToJS(b, data)
		return b
	}
	pfm := input("netpbm/gray-le.pfm")
	for _, result := range []js.Value{g.Call("picsetgoOpen", pfm), g.Call("picsetgoConvert", pfm, "png")} {
		r := result.Get("importReport")
		if r.IsUndefined() || r.Get("status").String() != "limited" || r.Get("findings").Index(0).Get("code").String() != "float_to_integer" || !strings.Contains(r.Get("summary").String(), "8-bit") {
			t.Fatal("missing float conversion report", r)
		}
	}
	g.Call("picsetgoOpen", input("gif/disposal-transparent.gif"))
	r := g.Call("picsetgoSelectEntry", 1).Get("importReport")
	if r.IsUndefined() || r.Get("status").String() != "no_issue_detected" || r.Get("source").Get("entryIndex").Int() != 1 {
		t.Fatal("stale frame report", r)
	}
}

func TestTextureImportReportBridge(t *testing.T) {
	registerFunctions()
	defer closeSource()
	// Two RGBA8888 frames in a VTF 7.1 file.
	data := make([]byte, 64+8)
	copy(data, "VTF\x00")
	data[4], data[8], data[12] = 7, 1, 64
	data[16], data[18], data[24], data[56] = 1, 1, 2, 1
	copy(data[57:], []byte{255, 255, 255, 255})
	b := js.Global().Get("Uint8Array").New(len(data))
	js.CopyBytesToJS(b, data)
	result := js.Global().Call("picsetgoOpen", b)
	r := result.Get("importReport")
	if r.IsUndefined() || r.Get("status").String() != "limited" || r.Get("findings").Index(0).Get("code").String() != "texture_subset" {
		t.Fatal(js.Global().Get("JSON").Call("stringify", result).String())
	}
}

func TestDCXCollectionBridge(t *testing.T) {
	registerFunctions()
	defer closeSource()
	data := make([]byte, 16)
	copy(data, "\xb1\x68\xde\x3a\x10\x00\x00\x00\x92")
	page := make([]byte, 130)
	copy(page, []byte{10, 5, 1, 1, 0, 0, 0, 0, 7})
	page[65], page[66] = 1, 2
	data = append(data, page...)
	page[12], page[14], page[128] = 100, 200, 0x80
	data = append(data, page...)
	g := js.Global()
	input := g.Get("Uint8Array").New(len(data))
	js.CopyBytesToJS(input, data)
	if list := g.Call("picsetgoCollection", input).Get("entries"); list.Length() != 2 || list.Index(1).Get("kind").String() != "page" {
		t.Fatal(list)
	}
	details := g.Call("picsetgoEntryMetadata", 1).Get("metadata")
	if !details.Get("pageIndex").Equal(js.ValueOf(1)) || !details.Get("pageCount").Equal(js.ValueOf(2)) || details.Get("dpi").Get("y").Int() != 200 {
		t.Fatal(g.Get("JSON").Call("stringify", details))
	}
	got := g.Call("picsetgoUpdateEntryMetadata", 1, `[{"op":"set","field":"dpi","values":["300"]}]`)
	copy(data[146+12:], []byte{44, 1, 44, 1})
	if got.Get("format").String() != "dcx" || !bytes.Equal(binaryResult(t, got), data) {
		t.Fatal("unexpected edited DCX")
	}
}

func TestAnimationDiffBridge(t *testing.T) {
	registerFunctions()
	defer closeSource()
	g := js.Global()
	data, err := os.ReadFile("../../testimgs/gif/disposal-transparent.gif")
	if err != nil {
		t.Fatal(err)
	}
	input := g.Get("Uint8Array").New(len(data))
	js.CopyBytesToJS(input, data)
	opts := map[string]any{"policy": "preserve", "strictPixels": true}
	a := g.Call("picsetgoConvert", input, "apng", opts)
	binaryResult(t, a)
	g.Call("picsetgoOpen", a.Get("bytes"))
	b := g.Call("picsetgoExport", "webp", 0, opts)
	binaryResult(t, b)
	low := g.Call("picsetgoExport", "webp", -1, opts)
	binaryResult(t, low)
	if low.Get("outputMetadata").Get("frameCount").Int() != 4 {
		t.Fatal("low-memory export lost animation frames")
	}
	fast := g.Call("picsetgoExport", "webp", -2, opts)
	binaryResult(t, fast)
	if fast.Get("outputMetadata").Get("frameCount").Int() != 4 {
		t.Fatal("fast export lost animation frames")
	}
	if g.Call("picsetgoExport", "webp", -3).Get("error").IsUndefined() {
		t.Fatal("accepted invalid WebP setting")
	}
	if b.Get("outputMetadata").Get("frameCount").Int() != 4 || b.Get("metadataDiff").Length() == 0 {
		t.Fatal("missing export comparison")
	}
	diff := g.Call("picsetgoMetadataDiff", a.Get("bytes"), b.Get("bytes"))
	if diff.Length() == 0 {
		t.Fatal("empty file comparison")
	}
	for i := range diff.Length() {
		d := diff.Index(i)
		if d.Get("path").String() == "animation.frameCount" && d.Get("status").String() != "preserved" {
			t.Fatal(d)
		}
	}
	if g.Call("picsetgoMetadataDiff", input).Get("error").IsUndefined() {
		t.Fatal("missing comparison input accepted")
	}
	binaryResult(t, g.Call("picsetgoExport", "apng", -2, opts))
}

func TestMetadataJSONBridge(t *testing.T) {
	registerFunctions()
	g := js.Global()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewGray(image.Rect(0, 0, 3, 2))); err != nil {
		t.Fatal(err)
	}
	input := g.Get("Uint8Array").New(buf.Len())
	js.CopyBytesToJS(input, buf.Bytes())
	out := g.Call("picsetgoImportMetadataJSON", input, `{"version":1,"fields":{"title":["Küste"]}}`)
	binaryResult(t, out)
	packet := g.Call("picsetgoExportMetadataXMP", out.Get("bytes")).Get("xmp")
	if !strings.Contains(packet.String(), "Küste") {
		t.Fatal(packet)
	}
	binaryResult(t, g.Call("picsetgoImportMetadataXMP", input, packet))
	conflict := strings.ReplaceAll(packet.String(), "Küste", "Inland")
	if g.Call("picsetgoImportMetadataXMP", out.Get("bytes"), conflict).Get("error").IsUndefined() {
		t.Fatal("accepted conflicting XMP")
	}
	binaryResult(t, g.Call("picsetgoImportMetadataXMP", out.Get("bytes"), conflict, "replace"))
	backup := g.Call("picsetgoExportMetadataJSON", out.Get("bytes"))
	if backup.Get("format").String() != "png" || !strings.Contains(backup.Get("json").String(), "Küste") {
		t.Fatal(backup)
	}
	binaryResult(t, g.Call("picsetgoImportMetadataJSON", input, backup.Get("json")))
	if g.Call("picsetgoImportMetadataJSON", input, "{}").Get("error").IsUndefined() {
		t.Fatal("accepted invalid JSON")
	}
}
