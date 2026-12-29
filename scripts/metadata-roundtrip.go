//go:build ignore

// Run from the repository root with go run ./scripts/metadata-roundtrip.go.
// Conversions stay in memory. The report omits descriptive and camera values.
package main

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/csv"
	"fmt"
	"image"
	"image/color"
	"io"
	"maps"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/capabilities"
	_ "github.com/rabenauge/picsetgo/formats/all"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/all"
	"github.com/rabenauge/picsetgo/metadata/decoded"
	"github.com/rabenauge/picsetgo/metadata/jpeg"
)

var (
	ctx    = context.Background()
	reg    = must(all.NewRegistry())
	report = csv.NewWriter(os.Stdout)
	photos = []string{"avif", "jp2", "jpeg", "png", "tiff", "webp"}
)

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

func row(cols ...string) {
	if err := report.Write(cols); err != nil {
		panic(err)
	}
}

func read(key string, b []byte) *metadata.Metadata {
	return must(reg.Read(ctx, key, bytes.NewReader(b)))
}

func tagged(key string, b []byte, fields metadata.Fields, extra ...metadata.Change) []byte {
	return writeTags(reg, key, b, fields, extra...)
}

func writeTags(writer *metadata.Registry, key string, b []byte, fields metadata.Fields, extra ...metadata.Change) []byte {
	var patch metadata.Patch
	for _, f := range slices.Sorted(maps.Keys(fields)) {
		patch = append(patch, metadata.Change{Op: metadata.Set, Field: f, Values: fields[f]})
	}
	var out bytes.Buffer
	if err := writer.Update(ctx, key, bytes.NewReader(b), &out, append(patch, extra...)); err != nil {
		panic(fmt.Errorf("preparing %s: %w", key, err))
	}
	m := read(key, out.Bytes())
	got := fieldsByScope(m)
	for _, change := range append(patch, extra...) {
		k := label(change.Field, change.Frame)
		values := got[k]
		switch change.Field {
		case metadata.DPI:
			values = []string{dpi(m)}
		case metadata.LoopCount:
			values = []string{fmt.Sprint(*m.Animation.LoopCount)}
		}
		if !slices.Equal(values, change.Values) {
			panic(fmt.Sprintf("%s fixture did not retain %s", key, k))
		}
	}
	return out.Bytes()
}

// Paired black and white pixels also fit the native C64 encoders.
func raster(format string, w, h int) []byte {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			v := uint8((x/2 + y) % 2 * 255)
			img.SetNRGBA(x, y, color.NRGBA{v, v, v, 255})
		}
	}
	return must(picsetgo.EncodeBytes(&picsetgo.Image{Image: img}, format, nil))
}

func photoFields() metadata.Fields {
	return metadata.Fields{
		"title": {"Möwe & sea"}, "authors": {"Ada", "Lee"}, "description": {"North <west>"}, "comments": {"Café"},
		"keywords": {"blue", "sky"}, "copyright": {"© Studio"}, "software": {"Editor"},
		"rating": {"4.5"}, "label": {"green"}, "category": {"Nature", "Water"}, "categoryCode": {"NAT"},
		"language": {"de-DE", "en"}, "contact": {"editor@example.org"}, "website": {"https://example.org"},
		"source": {"Archive"}, "credit": {"Agency"}, "contributor": {"One", "Two"}, "publisher": {"Press"},
		"subtitle": {"Küste"}, "copyrightYear": {"2026"}, "organization": {"Studio"}, "projectName": {"Sea"},
		"documentID": {"uuid:123"}, "imageID": {"0123456789abcdef0123456789abcdef"},
		"createdAt": {"2025-01-02T03:04:05Z"}, "digitizedAt": {"2025-01-02T03:04:05+01:00"},
		"softwareVersion": {"1.0"}, "creator": {"Creator"}, "subject": {"Ocean"}, "custom": {"key=first", "key=second"},
		"rightsHolder": {"Ada", "Lee"}, "license": {"https://example.org/license"},
		"rightsUsageTerms": {"Nur privat"}, "licenseURL": {"https://example.org/?x=1&y=2"},
		"cameraMake": {"Maker"}, "cameraModel": {"Model"}, "cameraSerial": {"ABC123"},
		"lensMake": {"Glass"}, "lensModel": {"Prime"}, "lensSerial": {"XYZ456"},
		"dateTimeOriginal": {"2026:09:03 12:34:56"}, "offsetTimeOriginal": {"+02:00"}, "modifiedAt": {"2026:09:04 15:30:25"},
		"iso": {"400"}, "fNumber": {"2.8"}, "exposureTime": {"1/125"}, "flash": {"25"},
		"whiteBalance": {"0"}, "exposureProgram": {"3"}, "meteringMode": {"255"},
		"focalLength35mm": {"75"}, "focalLength": {"50"}, "focusDistance": {"1.5"}, "exposureCompensation": {"-1/3"},
		"focalPlaneXResolution": {"4000"}, "focalPlaneYResolution": {"4001"}, "focalPlaneResolutionUnit": {"2"},
		"country": {"Germany"}, "region": {"Bayern"}, "city": {"München"}, "locationDescription": {"Park"},
		"gpsLatitude": {"-33.875"}, "gpsLongitude": {"151.25"}, "gpsAltitude": {"-7.5"}, "gpsDirection": {"270.5"},
		"gpsDirectionRef": {"M"}, "dpi": {"300:150"},
	}
}

func main() {
	report.Comma = '\t'
	row("sample", "source", "target", "policy", "status", "fields", "equal", "missing", "changed", "added", "skipped", "warnings", "patch_diff", "icc", "previews", "playback", "dpi", "return_diff")
	text := metadata.Fields{
		"title": {"Sea"}, "authors": {"Ada"}, "comments": {"Note"}, "copyright": {"Studio"},
		"description": {"View"}, "keywords": {"blue", "sky"}, "software": {"Editor"}, "pixelsPerMeter": {"6000:3000"},
	}
	small := tagged("png", raster("png", 16, 16), text)
	large := tagged("png", raster("png", 320, 200), text)
	for _, c := range capabilities.Registered(reg) {
		if !c.CanEncode {
			continue
		}
		input := small
		switch c.Format {
		case "artstudio", "doodle", "koala":
			input = large
		}
		audit("exports", "png", input, c.Format, "preserve")
	}
	for _, format := range photos {
		b := tagged(format, raster(format, 16, 16), photoFields())
		for _, target := range photos {
			audit("photo", format, b, target, "preserve", "strict")
		}
		if format == "png" {
			for _, target := range photos {
				audit("photo", format, b, target, "default")
			}
			audit("photo", format, b, "jpeg", "none", "privacy", "descriptive", "technical", "copyright-only", "custom")
		}
	}
	for _, standard := range []string{"EXIF", "IPTC"} {
		var writer metadata.Registry
		if err := writer.Register(jpeg.Adapter{NewFieldStandard: standard}); err != nil {
			panic(err)
		}
		f := metadata.Fields{"authors": {"Lee"}, "description": {"View"}, "copyright": {"Studio"}}
		if standard == "IPTC" {
			f["keywords"] = []string{"sky", "sea"}
			f["title"] = []string{"Coast"}
		} else {
			f["iso"] = []string{"400"}
			f["cameraModel"] = []string{"Model"}
		}
		b := writeTags(&writer, "jpeg", raster("jpeg", 16, 16), f)
		m := read("jpeg", b)
		for field := range f {
			if sources := m.FieldSources[field]; len(sources) != 1 || sources[0].Standard != standard {
				panic(fmt.Sprintf("unexpected source for %s %s", standard, field))
			}
		}
		for _, target := range photos {
			audit(standard, "jpeg", b, target, "strict")
		}
	}
	base := raster("png", 16, 16)
	layout := tagged("png", base, metadata.Fields{"title": {"North"}, "orientation": {"6"}, "colorSpace": {"1"}, "gamma": {"0.45455"}})
	multi := tagged("png", base, metadata.Fields{"title": {"First", "Second"}, "comments": {"One", "Two"}, "authors": {"Ada", "Lee"}})
	jxl := must(os.ReadFile("metadata/jpegxl/testdata/icc.jxl"))
	profile := read("jpegxl", jxl).Color.ICCProfile
	withTitle := tagged("png", base, metadata.Fields{"title": {"Coast"}})
	var icc bytes.Buffer
	if err := reg.SetICCProfile(ctx, "png", bytes.NewReader(withTitle), &icc, profile); err != nil {
		panic(err)
	}
	if !bytes.Equal(read("png", icc.Bytes()).Color.ICCProfile, profile) {
		panic("ICC fixture mismatch")
	}
	for _, target := range photos {
		audit("layout", "png", layout, target, "preserve", "strict")
		audit("repeated", "png", multi, target, "preserve", "strict")
		audit("profile", "png", icc.Bytes(), target, "preserve", "strict")
	}
	anim := tagged("iff", must(os.ReadFile("testimgs/iff/anim5_opaque.iff")),
		metadata.Fields{"title": {"Outer"}},
		metadata.Change{Op: metadata.Set, Frame: new(1), Field: metadata.Title, Values: []string{"Second"}})
	gif := tagged("gif", must(os.ReadFile("testimgs/gif/disposal-transparent.gif")),
		metadata.Fields{"comments": {"Note"}, "loopCount": {"3"}})
	for _, target := range []string{"anim", "gif", "png", "apng", "webp"} {
		audit("animation", "iff", anim, target, "preserve", "strict")
		audit("animation", "gif", gif, target, "preserve", "strict")
	}
	compressed := must(os.ReadFile("testimgs/cameraraw/nikon-d2h.nef.gz"))
	nef := must(gzip.NewReader(bytes.NewReader(compressed)))
	raw := must(io.ReadAll(nef))
	if err := nef.Close(); err != nil {
		panic(err)
	}
	for _, target := range []string{"jpeg", "png", "tiff"} {
		audit("nikon", "cameraraw", raw, target, "preserve", "strict")
	}
	report.Flush()
	if err := report.Error(); err != nil {
		panic(err)
	}
}

func audit(sample, source string, input []byte, target string, policies ...metadata.Policy) {
	img := must(picsetgo.Decode(input))
	src := read(source, input)
	c, ok := capabilities.Lookup(target, reg)
	if !ok || !c.CanEncode {
		panic(target)
	}
	for _, policy := range policies {
		var data []byte
		var plan metadata.TransferPlan
		var err error
		if policy == "default" {
			data, err = picsetgo.EncodeBytes(img, target, nil)
		} else {
			opts := metadata.ConversionOptions{Policy: policy}
			if policy == metadata.PolicyCustom {
				opts.Fields = []metadata.Field{metadata.Title, metadata.Authors}
			}
			data, plan, err = decoded.EncodeBytes(ctx, reg, img, target, decoded.EncodeOptions{Source: src, Transfer: opts})
		}
		var skipped []string
		for _, s := range plan.Skipped {
			skipped = append(skipped, s.Path())
		}
		warnings := strings.Join(plan.Warnings, " | ")
		prefix := []string{sample, source, target, string(policy)}
		if err != nil || c.Metadata == nil {
			status := "no-reader"
			if err != nil {
				if data != nil {
					panic("bytes returned on error")
				}
				if policy == metadata.PolicyStrict && len(skipped) > 0 && len(plan.Patch) == 0 {
					status = "rejected"
				} else {
					panic(fmt.Errorf("%v: %w", prefix, err))
				}
			} else if len(data) == 0 || len(plan.Patch) != 0 {
				panic("invalid result without metadata adapter")
			}
			row(append(prefix, status, strconv.Itoa(len(fieldsByScope(src))), "-", "-", "-", "-", names(skipped), warnings, "-", "-", "-", "-", "-", "-")...)
			continue
		}
		dst := read(c.Metadata.Format, data)
		from, to := fieldsByScope(src), fieldsByScope(dst)
		missing, changed, added := differences(from, to)
		equal := len(from) - len(missing) - len(changed)
		var mismatches []string
		for _, ch := range plan.Patch {
			k := label(ch.Field, ch.Frame)
			got := to[k]
			if ch.Field == metadata.DPI {
				got = []string{dpi(dst)}
			}
			if !slices.Equal(ch.Values, got) {
				mismatches = append(mismatches, k)
			}
		}
		profile, previews, playback := "-", "-", "-"
		if src.Color != nil && len(src.Color.ICCProfile) > 0 {
			switch {
			case dst.Color == nil || len(dst.Color.ICCProfile) == 0:
				profile = "missing"
			case bytes.Equal(src.Color.ICCProfile, dst.Color.ICCProfile):
				profile = "same"
			default:
				profile = "changed"
			}
		}
		if len(src.Previews) > 0 {
			previews = fmt.Sprintf("%d->%d", len(src.Previews), len(dst.Previews))
		}
		if src.Animation != nil {
			playback = timing(src) + "->" + timing(dst)
		}
		density := "-"
		if dpi(src) != "none" || dpi(dst) != "none" {
			density = dpi(src) + "->" + dpi(dst)
		}
		back := "-"
		if sample == "photo" && (policy == metadata.PolicyPreserve || policy == metadata.PolicyStrict) {
			// Start the return leg from the actual output, with no access to the original metadata.
			backImg := must(picsetgo.Decode(data))
			result, reverse, err := decoded.EncodeBytes(ctx, reg, backImg, source, decoded.EncodeOptions{Source: dst, Transfer: metadata.ConversionOptions{Policy: policy}})
			if err != nil || len(reverse.Skipped) > 0 {
				panic(fmt.Sprintf("return %v: %v %v", prefix, err, reverse.Skipped))
			}
			returned := fieldsByScope(read(source, result))
			lost, altered, extra := differences(from, returned)
			back = names(slices.Concat(lost, altered, extra))
			if back == "" {
				back = "same"
			}
		}
		row(append(prefix, "read", strconv.Itoa(len(from)), strconv.Itoa(equal), names(missing), names(changed), names(added), names(skipped), warnings, names(mismatches), profile, previews, playback, density, back)...)
	}
}

func differences(from, to map[string][]string) (missing, changed, added []string) {
	for key, values := range from {
		if v, ok := to[key]; !ok {
			missing = append(missing, key)
		} else if !slices.Equal(v, values) {
			changed = append(changed, key)
		}
	}
	for key := range to {
		if _, ok := from[key]; !ok {
			added = append(added, key)
		}
	}
	return
}

func names(keys []string) string {
	slices.Sort(keys)
	return strings.Join(keys, ",")
}

func label(f metadata.Field, frame *int) string {
	if frame != nil {
		return fmt.Sprintf("frame[%d].%s", *frame, f)
	}
	return string(f)
}

func fieldsByScope(m *metadata.Metadata) map[string][]string {
	out := map[string][]string{}
	for f, v := range m.Fields {
		out[string(f)] = v
	}
	for i, ff := range m.FrameFields {
		for f, v := range ff {
			out[label(f, &i)] = v
		}
	}
	return out
}

func timing(m *metadata.Metadata) string {
	a := m.Animation
	if a == nil {
		return "still"
	}
	loops := "?"
	if a.LoopCount != nil {
		loops = fmt.Sprint(*a.LoopCount)
	}
	return fmt.Sprintf("%vms/%s", a.FrameDurations, loops)
}

func dpi(m *metadata.Metadata) string {
	if m.Technical == nil || m.Technical.DPI == nil {
		return "none"
	}
	d := m.Technical.DPI
	return fmt.Sprintf("%g:%g", d.X, d.Y)
}
