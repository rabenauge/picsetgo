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
	"maps"
	"strings"
	"syscall/js"

	"github.com/rabenauge/picsetgo"
	_ "github.com/rabenauge/picsetgo/formats/all"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

// Allow room in the worker for the input copy, decoded pixels and encoded output.
const maxInputBytes = 64 << 20

func decodeInput(args []js.Value) (*picsetgo.Image, error) {
	if len(args) == 0 {
		return nil, errors.New("error: no input data provided")
	}
	if len(args) == 3 {
		return decodeSource(args[0], args[2])
	}
	return decodeSource(args[0], js.Undefined())
}

func decodeSource(source, paletteBytes js.Value) (*picsetgo.Image, error) {
	data, err := inputBytes(source, maxInputBytes)
	if err != nil {
		return nil, err
	}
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
		return nil, fmt.Errorf("error: input exceeds the %d MiB file size limit", maxInputBytes>>20)
	}
	data := make([]byte, int(size))
	js.CopyBytesToGo(data, input)
	return data, nil
}

func decodeImageBytes(data []byte) (*picsetgo.Image, error) {
	var img *picsetgo.Image
	var err error
	switch {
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

func metadataJSON(img *picsetgo.Image) ([]byte, error) {
	fields := make(map[string]any, len(img.Meta))
	maps.Copy(fields, img.Meta)
	if img.Hardware != nil {
		maps.Copy(fields, img.Hardware.Fields())
	}
	bounds := img.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	if img.Format == "gif" {
		// The GIF logical screen can extend beyond the first frame.
		if w, ok := img.Meta["width"].(int); ok {
			width = w
		}
		if h, ok := img.Meta["height"].(int); ok {
			height = h
		}
	}
	return json.Marshal(map[string]any{
		"format":   img.Format,
		"width":    width,
		"height":   height,
		"warnings": img.Warnings,
		"meta":     fields,
	})
}

// convert returns a transferable byte array and metadata from the same decode.
func convert(this js.Value, args []js.Value) any {
	if (len(args) != 2 && len(args) != 3) || args[1].Type() != js.TypeString {
		return map[string]any{"error": "expected image bytes, an output format and optionally palette bytes"}
	}
	img, err := decodeInput(args)
	if err != nil {
		return map[string]any{"error": err.Error()}
	}
	return previewOrConvert(img, args[1].String())
}

func previewOrConvert(img *picsetgo.Image, format string) map[string]any {
	result, err := encodeResult(img, format, nil)
	if err != nil {
		return map[string]any{"error": err.Error()}
	}
	metadata, err := metadataJSON(img)
	if err != nil {
		return map[string]any{"error": err.Error()}
	}
	result["metadata"] = js.Global().Get("JSON").Call("parse", string(metadata))
	return result
}

func encodeResult(img *picsetgo.Image, format string, options *picsetgo.EncodeOptions) (map[string]any, error) {
	format = strings.ToLower(strings.TrimSpace(format))
	if format == "auto" {
		format = "png"
		if len(img.Frames) > 1 {
			format = "gif"
		}
	}
	info, err := picsetgo.ExportFormat(format)
	if err != nil {
		return nil, err
	}
	encoded, err := picsetgo.EncodeBytes(img, info.Format, options)
	if err != nil {
		return nil, err
	}
	output := js.Global().Get("Uint8Array").New(len(encoded))
	js.CopyBytesToJS(output, encoded)
	return map[string]any{"bytes": output, "format": info.Format, "extension": info.Extensions[0], "mimeType": info.MimeTypes[0]}, nil
}

// Each converter runs in its own worker and keeps only its current source.
var openedImage *picsetgo.Image

func openImage(this js.Value, args []js.Value) any {
	openedImage = nil
	if len(args) < 1 || len(args) > 2 {
		return map[string]any{"error": "expected source bytes and optionally a palette"}
	}
	palette := js.Undefined()
	if len(args) == 2 {
		palette = args[1]
	}
	img, err := decodeSource(args[0], palette)
	if err != nil {
		return map[string]any{"error": err.Error()}
	}
	result := previewOrConvert(img, "auto")
	if result["error"] == nil {
		openedImage = img
	}
	return result
}

// Optional packages supply typed encoder options in selected builds.
var timOptions, ktx2Options, webpOptions func(int) any

func exportOpened(this js.Value, args []js.Value) any {
	if openedImage == nil {
		return map[string]any{"error": "Open an image first."}
	}
	if len(args) < 1 || len(args) > 2 || args[0].Type() != js.TypeString {
		return map[string]any{"error": "expected an output format and optionally its encoder setting"}
	}
	format := args[0].String()
	var opts *picsetgo.EncodeOptions
	if len(args) == 2 {
		v := args[1]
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
		case "png":
			opts.FormatOptions = &picsetgo.PNGOptions{CompressionLevel: png.CompressionLevel(v.Int())}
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
	result, err := encodeResult(openedImage, format, opts)
	if err != nil {
		return map[string]any{"error": err.Error()}
	}
	return result
}

func exportFormats(this js.Value, args []js.Value) any {
	data, err := json.Marshal(picsetgo.RegisteredExportFormatInfos())
	if err != nil {
		return map[string]any{"error": err.Error()}
	}
	return js.Global().Get("JSON").Call("parse", string(data))
}

// convertToImage retains the original data URL interface, including GIF for a
// single GIF frame. The binary interface uses PNG for all still images.
func convertToImage(this js.Value, args []js.Value) any {
	img, err := decodeInput(args)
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
	img, err := decodeInput(args)
	if err != nil {
		return err.Error()
	}
	data, err := metadataJSON(img)
	if err != nil {
		return "error marshaling JSON: " + err.Error()
	}
	return string(data)
}

func registerFunctions() {
	global := js.Global()
	global.Set("picsetgoMaxInputBytes", maxInputBytes)
	global.Set("picsetgoExportFormats", js.FuncOf(exportFormats))
	global.Set("picsetgoOpen", js.FuncOf(openImage))
	global.Set("picsetgoExport", js.FuncOf(exportOpened))
	global.Set("picsetgoClose", js.FuncOf(func(js.Value, []js.Value) any { openedImage = nil; return nil }))
	global.Set("picsetgoConvert", js.FuncOf(convert))
	global.Set("picsetgoToImage", js.FuncOf(convertToImage))
	global.Set("picsetgoGetMeta", js.FuncOf(extractMetadata))
}

func main() {
	registerFunctions()
	select {}
}
