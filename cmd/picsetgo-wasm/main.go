//go:build js && wasm

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"strings"
	"syscall/js"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/capabilities"
	"github.com/rabenauge/picsetgo/cmd/internal/sidecar"
	_ "github.com/rabenauge/picsetgo/formats/all"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/metadata"
)

// Allow room in the worker for the input copy, decoded pixels and encoded output.
const maxInputBytes = 64 << 20

func decodeSource(data []byte, paletteBytes js.Value) (*picsetgo.Image, error) {
	if !paletteBytes.IsUndefined() {
		palette, err := inputBytes(paletteBytes, maxInputBytes-len(data))
		if err != nil {
			return nil, err
		}
		return picsetgo.DecodeWithPalette(data, palette)
	}
	return decodeImageBytes(data)
}

func inputBytes(input js.Value, remaining int) ([]byte, error) {
	if !input.InstanceOf(js.Global().Get("Uint8Array")) && !input.InstanceOf(js.Global().Get("Uint8ClampedArray")) {
		return nil, errors.New("error: expected a Uint8Array")
	}
	// Check the JS number before narrowing to a 32-bit Go int on wasm.
	size := input.Get("byteLength").Float()
	if size == 0 {
		return nil, errors.New("error: empty input")
	}
	if size > float64(remaining) {
		return nil, fmt.Errorf("error: input exceeds the %d byte limit", remaining)
	}
	data := make([]byte, int(size))
	js.CopyBytesToGo(data, input)
	return data, nil
}

func decodeImageBytes(data []byte) (*picsetgo.Image, error) {
	var img *picsetgo.Image
	var err error
	switch {
	case len(data) >= 21 && string(data[:4]) == "RIFF" && string(data[8:16]) == "WEBPVP8X" && data[20]&2 != 0,
		bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")) && bytes.Contains(data, []byte("acTL")):
		img, err = picsetgo.DecodeAnimation(data, picsetgo.DecodeLimits{MaxDecodedBytes: 128 << 20})
	case bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")), bytes.HasPrefix(data, []byte("\xff\xd8")):
		img, err = picsetgo.DecodeBySignature(data)
		if img == nil && err == nil {
			img, err = decodeStandardImage(data)
		}
	default:
		img, err = picsetgo.Decode(data)
	}
	if err != nil {
		return nil, fmt.Errorf("error decoding: %w", err)
	}
	return img, nil
}

// The browser also accepts PNG and JPEG in builds that omit their format packages.
func decodeStandardImage(data []byte) (*picsetgo.Image, error) {
	reader := bytes.NewReader(data)
	config, format, err := image.DecodeConfig(reader)
	if err != nil {
		return nil, err
	}
	if err := imagelimit.Dimensions(config.Width, config.Height); err != nil {
		return nil, err
	}
	// A 16-bit RGBA PNG needs up to eight bytes per pixel.
	if _, err := imagelimit.Bytes(config.Width, config.Height, 8); err != nil {
		return nil, err
	}
	reader.Reset(data)
	pixels, _, err := image.Decode(reader)
	if err != nil {
		return nil, err
	}
	return &picsetgo.Image{Image: pixels, Format: format}, nil
}

func convert(this js.Value, args []js.Value) any {
	if len(args) < 2 || len(args) > 4 || args[1].Type() != js.TypeString {
		return failure("expected image bytes, an output format, optional palette bytes and transfer options")
	}
	palette, transfer := exportArgs(args[2:])
	if transfer.Type() == js.TypeObject {
		if v := transfer.Get("autoOrient"); !v.IsUndefined() && v.Type() != js.TypeBoolean {
			return failure("expected a boolean autoOrient option")
		}
	}
	data, err := inputBytes(args[0], maxInputBytes)
	if err != nil {
		return failure(err.Error())
	}
	src, err := sourceFromBytes(data, palette, wantsOrientation(transfer))
	if err != nil {
		return failure(err.Error())
	}
	if src.previewError != nil {
		return failure(src.previewError.Error())
	}
	result := src.export(args[1].String(), nil, transfer)
	if result["error"] != nil {
		return result
	}
	// One-shot conversions must not use the worker's open collection.
	c, _ := picsetgo.OpenCollectionBytes(data)
	if c != nil {
		defer c.Close()
	}
	return src.withMetadata(result, c, nil)
}

// A transfer object can follow the existing palette or integer setting,
// or take its place. Typed arrays always remain palette arguments.
func exportArgs(args []js.Value) (js.Value, js.Value) {
	switch len(args) {
	case 0:
		return js.Undefined(), js.Undefined()
	case 1:
		if args[0].Type() == js.TypeObject && !js.Global().Get("ArrayBuffer").Call("isView", args[0]).Bool() {
			return js.Undefined(), args[0]
		}
		return args[0], js.Undefined()
	default:
		return args[0], args[1]
	}
}

func failure(message string) map[string]any { return map[string]any{"error": message} }

func outputFormat(img *picsetgo.Image, format string) (picsetgo.ExportFormatInfo, error) {
	format = strings.ToLower(strings.TrimSpace(format))
	if format == "auto" {
		format = "png"
		if len(img.Frames) > 0 && (img.Format == "png" || img.Format == "webp") {
			format = "apng"
		} else if len(img.Frames) > 1 {
			format = "gif"
		}
	}
	return picsetgo.ExportFormat(format)
}

func encodeResult(img *picsetgo.Image, format string, options *picsetgo.EncodeOptions) (map[string]any, error) {
	info, err := outputFormat(img, format)
	if err != nil {
		return nil, err
	}
	encoded, err := picsetgo.EncodeBytes(img, info.Format, options)
	if err != nil {
		return nil, err
	}
	return binaryOutput(encoded, info.Format, info.Extensions[0], info.MimeTypes[0]), nil
}

func binaryOutput(data []byte, format, extension, mime string) map[string]any {
	output := js.Global().Get("Uint8Array").New(len(data))
	js.CopyBytesToJS(output, data)
	return map[string]any{"bytes": output, "format": format, "extension": extension, "mimeType": mime}
}

// Each worker owns a single immutable source for all downloads.
var opened *source

func wantsOrientation(opts js.Value) bool {
	return opts.Type() == js.TypeObject && opts.Get("autoOrient").Equal(js.ValueOf(true))
}

func openImage(this js.Value, args []js.Value) any {
	closeSource()
	if len(args) < 1 || len(args) > 3 {
		return failure("expected source bytes, optional palette bytes and display options")
	}
	palette, opts := exportArgs(args[1:])
	if !opts.IsUndefined() && (opts.Type() != js.TypeObject || opts.Get("autoOrient").Type() != js.TypeBoolean) {
		return failure("expected a boolean autoOrient option")
	}
	data, err := inputBytes(args[0], maxInputBytes)
	if err != nil {
		return failure(err.Error())
	}
	if palette.IsUndefined() {
		collection, _ = picsetgo.OpenCollectionBytes(data)
	}
	src, err := sourceFromBytes(data, palette, wantsOrientation(opts))
	if err != nil {
		if collection != nil && collection.Len() > 1 {
			info, _ := collection.Info(0)
			src = newSource(nil, err)
			src.info.Format = info.Format
		} else {
			return failure(err.Error())
		}
	}
	var result map[string]any
	if src.previewError == nil {
		result, src.previewError = encodeResult(src.img, "auto", nil)
	}
	if src.previewError != nil {
		result = map[string]any{"previewError": src.previewError.Error()}
		src.img = nil
	}
	if collection != nil {
		result["entries"] = jsJSON(collection.Entries())
	}
	result = src.withMetadata(result, collection, nil)
	if result["error"] == nil {
		opened = src
	}
	return result
}

// Optional packages supply typed encoder options in selected builds.
var fitsOptions, timOptions, tgaOptions, bntxOptions, ktx2Options, webpOptions func(int) any
var ddsOptions, gnfOptions func(int, string) any

func exportOpened(this js.Value, args []js.Value) any {
	if opened == nil || opened.img == nil {
		return map[string]any{"error": "Open an image first."}
	}
	if len(args) < 1 || len(args) > 3 || args[0].Type() != js.TypeString {
		return failure("expected an output format, optional encoder setting and transfer options")
	}
	format := strings.ToLower(strings.TrimSpace(args[0].String()))
	v, transfer := exportArgs(args[1:])
	var opts *picsetgo.EncodeOptions
	// A DDS or GNF settings object can precede a separate metadata transfer object.
	texture := format == "dds" || format == "gnf"
	if texture && len(args) == 2 && transfer.Type() == js.TypeObject && (!transfer.Get("compression").IsUndefined() || !transfer.Get("mipmaps").IsUndefined()) {
		v, transfer = transfer, js.Undefined()
	}
	if texture && !v.IsUndefined() {
		build := gnfOptions
		if format == "dds" {
			build = ddsOptions
		}
		if build == nil {
			return failure(strings.ToUpper(format) + " encoder unavailable")
		}
		settings, err := parseTextureOptions(v, build)
		if err != nil {
			return failure(err.Error())
		}
		return opened.export(format, &picsetgo.EncodeOptions{FormatOptions: settings}, transfer)
	}
	if !v.IsUndefined() {
		if v.Type() != js.TypeNumber || v.Float() != float64(v.Int()) {
			return map[string]any{"error": "expected an integer encoder setting"}
		}
		opts = &picsetgo.EncodeOptions{}
		switch format {
		case "webp":
			if webpOptions == nil {
				return map[string]any{"error": "WebP encoder unavailable"}
			}
			opts.FormatOptions = webpOptions(v.Int())
		case "jpeg":
			opts.FormatOptions = &jpeg.Options{Quality: v.Int()}
		case "png", "apng":
			opts.FormatOptions = &picsetgo.PNGOptions{CompressionLevel: png.CompressionLevel(v.Int())}
		case "fits":
			if fitsOptions == nil {
				return failure("FITS encoder unavailable")
			}
			opts.FormatOptions = fitsOptions(v.Int())
		case "tga":
			if tgaOptions == nil || v.Int() < 0 || v.Int() > 1 {
				return failure("TGA requires an available encoder and setting 0 or 1")
			}
			opts.FormatOptions = tgaOptions(v.Int())
		case "bntx":
			if bntxOptions == nil {
				return failure("BNTX encoder unavailable")
			}
			opts.FormatOptions = bntxOptions(v.Int())
		case "ktx2":
			if ktx2Options == nil {
				return map[string]any{"error": "KTX2 encoder unavailable"}
			}
			opts.FormatOptions = ktx2Options(v.Int())
		case "tim":
			if timOptions == nil {
				return map[string]any{"error": "TIM encoder unavailable"}
			}
			opts.FormatOptions = timOptions(v.Int())
		default:
			return map[string]any{"error": "no encoder setting for this format"}
		}
	}
	return opened.export(format, opts, transfer)
}

func exportFormats(this js.Value, args []js.Value) any {
	return jsJSON(picsetgo.RegisteredExportFormatInfos())
}

// Query on demand so the metadata field catalog stays out of worker startup.
func formatCapabilities(this js.Value, args []js.Value) any {
	if len(args) > 1 || len(args) == 1 && args[0].Type() != js.TypeString {
		return failure("expected an optional format key")
	}
	r, err := registry()
	if err != nil {
		return failure(err.Error())
	}
	if len(args) == 0 {
		return jsJSON(capabilities.Registered(r))
	}
	c, ok := capabilities.Lookup(args[0].String(), r)
	if !ok {
		return failure("unknown format")
	}
	return jsJSON(c)
}

func jsJSON(value any) any {
	data, err := json.Marshal(value)
	if err != nil {
		return map[string]any{"error": err.Error()}
	}
	return js.Global().Get("JSON").Call("parse", string(data))
}

// convertToImage retains the original data URL interface, including GIF for a
// single GIF frame. The binary interface uses PNG for all still images.
func convertToImage(this js.Value, args []js.Value) any {
	if len(args) == 0 {
		return "error: no input data provided"
	}
	data, err := inputBytes(args[0], maxInputBytes)
	if err != nil {
		return err.Error()
	}
	palette := js.Undefined()
	if len(args) == 3 {
		palette = args[2]
	}
	img, err := decodeSource(data, palette)
	if err != nil {
		return err.Error()
	}
	format := "png"
	if len(img.Frames) > 0 {
		format = "gif"
	}
	url, err := picsetgo.EncodeDataURLAs(img, format, nil)
	if err != nil {
		return "error encoding " + strings.ToUpper(format) + ": " + err.Error()
	}
	return url
}

func extractMetadata(this js.Value, args []js.Value) any {
	if len(args) == 0 {
		return "error: no input data provided"
	}
	palette := js.Undefined()
	if len(args) == 3 {
		palette = args[2]
	}
	src, err := readSource(args[0], palette, false)
	if err != nil {
		return err.Error()
	}
	data, err := json.Marshal(src.info)
	if err != nil {
		return "error marshaling JSON: " + err.Error()
	}
	return string(data)
}

func registerFunctions() {
	global := js.Global()
	global.Set("picsetgoMaxInputBytes", maxInputBytes)
	global.Set("picsetgoExportFormats", js.FuncOf(exportFormats))
	global.Set("picsetgoFormatCapabilities", js.FuncOf(formatCapabilities))
	global.Set("picsetgoICC", js.FuncOf(profileAction))
	global.Set("picsetgoMaxICCBytes", metadata.MaxICCSize)
	global.Set("picsetgoOpen", js.FuncOf(openImage))
	global.Set("picsetgoFindPreview", js.FuncOf(findPreview))
	global.Set("picsetgoCollection", js.FuncOf(listCollection))
	global.Set("picsetgoSelectEntry", js.FuncOf(selectEntry))
	global.Set("picsetgoEntryMetadata", js.FuncOf(inspectEntry))
	global.Set("picsetgoUpdateEntryMetadata", js.FuncOf(updateEntry))
	global.Set("picsetgoExportAll", js.FuncOf(exportCollection))
	global.Set("picsetgoExport", js.FuncOf(exportOpened))
	global.Set("picsetgoClose", js.FuncOf(func(js.Value, []js.Value) any { closeSource(); return nil }))
	global.Set("picsetgoConvert", js.FuncOf(convert))
	global.Set("picsetgoToImage", js.FuncOf(convertToImage))
	global.Set("picsetgoMetadataDiff", js.FuncOf(metadataDiff))
	global.Set("picsetgoNativeMetadata", js.FuncOf(nativeMetadata))
	global.Set("picsetgoExportMetadataJSON", js.FuncOf(metadataSidecar(sidecar.JSON, false)))
	global.Set("picsetgoImportMetadataJSON", js.FuncOf(metadataSidecar(sidecar.JSON, true)))
	global.Set("picsetgoExportMetadataXMP", js.FuncOf(metadataSidecar(sidecar.XMP, false)))
	global.Set("picsetgoImportMetadataXMP", js.FuncOf(metadataSidecar(sidecar.XMP, true)))
	global.Set("picsetgoGetMeta", js.FuncOf(extractMetadata))
}

func main() {
	registerFunctions()
	select {}
}
