//go:build js && wasm

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"math"
	"syscall/js"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/metadata"
)

// One worker owns one source. A failed selection leaves the last successful
// preview and its export intact. Opening another file invalidates both.
var collection *picsetgo.Collection

func closeSource() {
	opened = nil
	if collection != nil {
		collection.Close()
		collection = nil
	}
}

func listCollection(_ js.Value, args []js.Value) any {
	if len(args) == 1 {
		closeSource()
		data, err := inputBytes(args[0], maxInputBytes)
		if err != nil {
			return failure(err.Error())
		}
		collection, err = picsetgo.OpenCollectionBytes(data)
		if err != nil {
			return failure(err.Error())
		}
	} else if len(args) != 0 {
		return failure("expected zero arguments or source bytes")
	}
	if collection == nil {
		return failure("Open a collection first.")
	}
	return map[string]any{"entries": jsJSON(collection.Entries())}
}

func findPreview(_ js.Value, args []js.Value) any {
	if collection == nil || len(args) != 3 || args[0].Type() != js.TypeString {
		return failure("expected an open collection, type, width and height")
	}
	for _, v := range args[1:] {
		if v.Type() != js.TypeNumber || v.Float() < 0 || v.Float() > math.MaxInt32 || math.Trunc(v.Float()) != v.Float() {
			return failure("invalid preview dimensions")
		}
	}
	entry, err := collection.SelectPreview(metadata.PreviewType(args[0].String()), args[1].Int(), args[2].Int())
	if err != nil {
		return failure(err.Error())
	}
	return map[string]any{"entry": jsJSON(entry)}
}

func entryIndex(args []js.Value) (int, error) {
	if collection == nil {
		return 0, errors.New("Open a collection first.")
	}
	if len(args) != 1 || args[0].Type() != js.TypeNumber {
		return 0, errors.New("expected an entry index")
	}
	n := args[0].Float()
	if math.Trunc(n) != n || n < 0 || n >= float64(collection.Len()) {
		return 0, picsetgo.ErrEntryIndex
	}
	return int(n), nil
}

func inspectEntry(_ js.Value, args []js.Value) any {
	i, err := entryIndex(args)
	if err != nil {
		return failure(err.Error())
	}
	m, err := collection.Metadata(i)
	if err != nil {
		return failure(err.Error())
	}
	return map[string]any{"entry": jsJSON(m.Entry), "frame": jsJSON(m.Frame), "metadata": jsJSON(normalized(m.Metadata))}
}

func selectEntry(_ js.Value, args []js.Value) any {
	var oriented bool
	if len(args) == 2 {
		if args[1].Type() != js.TypeObject || args[1].Get("autoOrient").Type() != js.TypeBoolean {
			return failure("expected a boolean autoOrient option")
		}
		oriented = wantsOrientation(args[1])
		args = args[:1]
	}
	i, err := entryIndex(args)
	if err != nil {
		return failure(err.Error())
	}
	var img *picsetgo.Image
	if oriented {
		img, err = collection.DecodeOriented(i)
	} else {
		img, err = collection.Decode(i)
	}
	if err != nil {
		return failure(err.Error())
	}
	result, err := encodeResult(img, "png", nil)
	if err != nil {
		return failure(err.Error())
	}
	info, _ := collection.Info(i)
	src := newSource(img, nil)
	m, err := collection.Metadata(i)
	if err == nil {
		src.applyMetadata(m.Metadata)
		result["frame"] = jsJSON(m.Frame)
	} else {
		src.info.Warnings = append(src.info.Warnings, "Metadata: "+err.Error())
	}
	result["entry"] = jsJSON(info)
	result = src.withMetadata(result, collection, &info)
	if result["error"] == nil {
		opened = src
	}
	return result
}

type boundedOutput struct{ bytes.Buffer }

func (b *boundedOutput) Write(p []byte) (int, error) {
	if len(p) > maxInputBytes-b.Len() {
		return 0, errors.New("Result exceeds the browser output limit")
	}
	return b.Buffer.Write(p)
}

func exportCollection(_ js.Value, args []js.Value) any {
	if collection == nil {
		return failure("Open a collection first.")
	}
	if len(args) != 1 || args[0].Type() != js.TypeString {
		return failure("expected an export format")
	}
	var buf boundedOutput
	if err := collection.ExportAll(&buf, args[0].String(), nil); err != nil {
		return failure(err.Error())
	}
	return binaryOutput(buf.Bytes(), "zip", ".zip", "application/zip")
}

// updateEntry returns an edited container. Keep the current selection
// and original bytes available for further previews and downloads.
func updateEntry(_ js.Value, args []js.Value) any {
	if len(args) != 2 || args[1].Type() != js.TypeString {
		return failure("expected an index and JSON metadata patch")
	}
	i, err := entryIndex(args[:1])
	if err != nil {
		return failure(err.Error())
	}
	var patch metadata.Patch
	raw := args[1].String()
	if len(raw) > 1<<20 || json.Unmarshal([]byte(raw), &patch) != nil || len(patch) == 0 {
		return failure("expected a nonempty metadata patch of at most 1 MiB")
	}
	var dst boundedOutput
	if err := collection.UpdateMetadata(i, &dst, patch); err != nil {
		return failure(err.Error())
	}
	info, _ := collection.Info(i)
	return metadataOutput(dst.Bytes(), info.Format)
}

func metadataOutput(data []byte, format string) map[string]any {
	ext, mime := "."+format, "application/octet-stream"
	for _, f := range picsetgo.RegisteredFormatInfos() {
		if f.Format == format {
			if len(f.Extensions) > 0 {
				ext = f.Extensions[0]
			}
			if len(f.MimeTypes) > 0 {
				mime = f.MimeTypes[0]
			}
			break
		}
	}
	return binaryOutput(data, format, ext, mime)
}
