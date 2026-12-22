//go:build ignore

// Run from the module root with go run ./scripts/metadata-coverage.go.
// Probe one field per file, since a writer may route an entire batch
// differently or reject it because of a single unsupported field.
package main

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"flag"
	"fmt"
	"image"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/rabenauge/picsetgo"
	_ "github.com/rabenauge/picsetgo/formats/all"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/all"
	"github.com/rabenauge/picsetgo/metadata/heif"
	"github.com/rabenauge/picsetgo/metadata/jpeg"
	"github.com/rabenauge/picsetgo/metadata/jpeg2000"
	"github.com/rabenauge/picsetgo/metadata/jpegxl"
	"github.com/rabenauge/picsetgo/metadata/jpegxr"
	"github.com/rabenauge/picsetgo/metadata/psd"
	"github.com/rabenauge/picsetgo/metadata/tiff"
	"github.com/rabenauge/picsetgo/metadata/webp"
)

var (
	ctx      = context.Background()
	registry = must(all.NewRegistry())
	transfer = flag.Bool("transfer", false, "audit field transfers between default adapters")
	samples  = flag.String("samples", "", "new directory for optional single-field JPEGs")
)

// Two distinct values per normalized field. Use compact ASCII strings so
// that native character limits do not obscure which mappings exist.
var values = map[metadata.Field][2]string{
	"urgency":               {"1", "3"},
	"subjectCode":           {"01002003", "01003000"},
	"instructions":          {"Credit", "Review"},
	"dateCreated":           {"2025-01-02", "2026-03-04"},
	"timeCreated":           {"03:04:05+00:00", "12:34:56-03:30"},
	"digitizationDate":      {"2025-01-02", "2026-03-04"},
	"digitizationTime":      {"03:04:05+00:00", "12:34:56-03:30"},
	"bylineTitle":           {"Reporter", "Photographer"},
	"countryCode":           {"DEU", "FRA"},
	"transmissionReference": {"Job123", "Job456"},
	"captionWriter":         {"Ada", "Lee"},
	"intellectualGenre":     {"Interview", "Report"},
	"metadataDate":          {"2025-01-02T03:04:05Z", "2026-03-04T05:06:07Z"},
	"instanceID":            {"uuid:12345678-1234-1234-1234-123456789abc", "uuid:12345678-1234-1234-1234-123456789def"},
	"rightsMarked":          {"True", "False"},
	"identifier":            {"Photo123", "Photo456"},
	"dcFormat":              {"image/jpeg", "image/png"},

	"offsetTime":          {"+01:00", "-02:00"},
	"offsetTimeDigitized": {"+03:00", "-02:00"},
	"subSecTime":          {"007", "123"},
	"subSecTimeOriginal":  {"007", "123"},
	"subSecTimeDigitized": {"007", "123"},
	"cameraOwnerName":     {"Ada", "Lee"},
	"lensSpecification":   {"24/1 70/1 28/10 40/10", "35/1 80/1 4/1 4/1"},
	"lightSource":         {"1", "4"},
	"exposureMode":        {"1", "2"},
	"digitalZoomRatio":    {"1.5", "2"},
	"sceneCaptureType":    {"1", "3"},
	"contrast":            {"0", "1"},
	"saturation":          {"1", "2"},
	"sharpness":           {"1", "2"},
	"gpsTimeStamp":        {"03:04:05.125", "12:34:56"},
	"gpsSpeedRef":         {"K", "M"},
	"gpsSpeed":            {"60", "15.5"},
	"gpsMapDatum":         {"WGS-84", "NAD83"},
	"gpsDateStamp":        {"2025:01:02", "2026:03:04"},

	"authors": {"Ada", "Lee"}, "comments": {"Note", "Text"}, "copyright": {"Studio", "Press"},
	"description": {"North", "South"}, "keywords": {"blue", "red"}, "software": {"Tool", "Editor"}, "title": {"Sea", "Sky"},
	"cameraMake": {"Maker", "Vendor"}, "cameraModel": {"Model", "Body"}, "cameraSerial": {"ABC123", "DEF456"},
	"category": {"Nature", "Water"}, "categoryCode": {"NAT", "ART"}, "city": {"Bern", "Lyon"}, "colorSpace": {"1", "65535"},
	"contact": {"a@example.org", "b@example.org"}, "contributor": {"One", "Two"}, "copyrightYear": {"2025", "2026"},
	"country": {"France", "Germany"}, "createdAt": {"2025-01-02T03:04:05Z", "2026-04-03T02:01:00Z"},
	"creator": {"Ada", "Lee"}, "credit": {"Studio", "Press"}, "custom": {"a=one", "b=two"},
	"dateTimeOriginal": {"2025:01:02 03:04:05", "2026:04:03 02:01:00"},
	"digitizedAt":      {"2025-01-02T03:04:05Z", "2026-04-03T02:01:00Z"},
	"documentID":       {"uuid:123", "uuid:456"}, "exposureCompensation": {"-1/3", "1/3"},
	"exposureProgram": {"3", "4"}, "exposureTime": {"1/125", "1/250"}, "fNumber": {"2.8", "4"}, "flash": {"25", "0"},
	"focalLength": {"50", "80"}, "focalLength35mm": {"75", "120"}, "focalPlaneResolutionUnit": {"2", "3"},
	"focalPlaneXResolution": {"4000", "4500"}, "focalPlaneYResolution": {"4000", "4500"}, "focusDistance": {"1.5", "2.5"},
	"gpsAltitude": {"-7.5", "8.5"}, "gpsDirection": {"270.5", "90.5"}, "gpsDirectionRef": {"M", "T"},
	"gpsLatitude": {"-33.875", "42.5"}, "gpsLongitude": {"151.25", "-22.5"},
	"imageID": {"0123456789abcdef0123456789abcdef", "1123456789abcdef0123456789abcdef"},
	"iso":     {"400", "800"}, "label": {"green", "blue"}, "language": {"eng", "deu"},
	"lensMake": {"Glass", "Lens"}, "lensModel": {"Prime", "Zoom"}, "lensSerial": {"XYZ456", "ABC123"},
	"license": {"https://example.org/a", "https://example.org/b"}, "licenseURL": {"https://example.org/c", "https://example.org/d"},
	"locationDescription": {"Park", "Bay"}, "meteringMode": {"5", "2"}, "modifiedAt": {"2025:01:02 03:04:05", "2026:04:03 02:01:00"},
	"offsetTimeOriginal": {"+02:00", "-04:00"}, "organization": {"Studio", "Museum"}, "orientation": {"6", "3"},
	"projectName": {"Sea", "Birds"}, "publisher": {"One", "Two"}, "rating": {"4", "5"}, "region": {"West", "East"},
	"resolutionUnit": {"2", "3"}, "rightsHolder": {"Ada", "Lee"}, "rightsUsageTerms": {"News", "Print"},
	"softwareVersion": {"1.0", "2.0"}, "source": {"Archive", "Press"}, "subject": {"Ocean", "Birds"},
	"subtitle": {"Coast", "Mountains"}, "website": {"https://example.org/e", "https://example.org/f"},
	"whiteBalance": {"0", "1"}, "xResolution": {"300", "600"}, "yResolution": {"150", "300"},
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

func check(err error) {
	if err != nil {
		panic(err)
	}
}

type target struct {
	format, preference string
	writer             *metadata.Registry
	input              []byte
}

func targets() []target {
	img := &picsetgo.Image{Image: image.NewNRGBA(image.Rect(0, 0, 8, 8))}
	fixtures := map[string][]byte{}
	for _, f := range []string{"jpeg", "png", "tiff", "webp", "avif", "jp2"} {
		fixtures[f] = must(picsetgo.EncodeBytes(img, f, nil))
	}
	if *samples != "" {
		check(os.WriteFile(filepath.Join(*samples, "base.jpg"), fixtures["jpeg"], 0600))
	}
	for key, path := range map[string]string{
		"psd": "testimgs/psd/swatches.psd", "jpegxl": "metadata/jpegxl/testdata/icc.jxl",
		"jpegxr": "formats/jpegxr/testdata/gray-spatial.wdp", "heic": "internal/heif/testdata/opaque.heic",
	} {
		fixtures[key] = must(os.ReadFile(path))
	}
	// Exercise the generic HEIF key with the same item layout as HEIC.
	fixtures["heif"] = bytes.Clone(fixtures["heic"])
	copy(fixtures["heif"][8:12], "mif1")
	copy(fixtures["heif"][20:24], "mif1")
	var out []target
	for _, key := range slices.Sorted(maps.Keys(fixtures)) {
		out = append(out, target{key, "default", registry, fixtures[key]})
	}
	add := func(pref string, a metadata.CapabilityProvider) {
		var r metadata.Registry
		check(r.Register(a))
		key := a.Capabilities().Format
		out = append(out, target{key, pref, &r, fixtures[key]})
	}
	for _, std := range []string{"XMP", "EXIF", "IPTC"} {
		add(std, jpeg.Adapter{NewFieldStandard: std})
	}
	add("JXR", jpegxr.Adapter{NewFieldStandard: "JXR"})
	add("IPTC", psd.Adapter{NewFieldStandard: "IPTC"})
	add("TIFF", tiff.Adapter{NewFieldStandard: "TIFF"})
	add("EXIF", jpeg2000.Adapter{NewFieldStandard: "EXIF"})
	add("EXIF", jpegxl.Adapter{NewFieldStandard: "EXIF"})
	add("EXIF", webp.Adapter{NewFieldStandard: "EXIF"})
	for _, f := range []string{"avif", "heic", "heif"} {
		add("EXIF", heif.Adapter{Format: f, NewFieldStandard: "EXIF"})
	}
	return out
}

func (t target) name() string { return t.format + "/" + t.preference }

func (t target) probe(f metadata.Field, pair [2]string, multiple bool) string {
	update := func(r *metadata.Registry, b []byte, op metadata.Operation, v ...string) ([]byte, error) {
		var out bytes.Buffer
		err := r.Update(ctx, t.format, bytes.NewReader(b), &out, metadata.Patch{{Field: f, Op: op, Values: v}})
		return out.Bytes(), err
	}
	read := func(b []byte, want ...string) string {
		m := must(registry.Read(ctx, t.format, bytes.NewReader(b)))
		if !slices.Equal(m.Fields[f], want) || len(want) == 0 && len(m.FieldSources[f]) != 0 {
			return "mismatch"
		}
		var names []string
		for _, s := range m.FieldSources[f] {
			if !slices.Equal(s.Values, want) {
				return "conflict"
			}
			names = append(names, s.Standard)
		}
		if len(names) == 0 && len(want) > 0 {
			return "unknown"
		}
		slices.Sort(names)
		return strings.Join(slices.Compact(names), "+")
	}
	b, err := update(t.writer, t.input, metadata.Set, pair[0])
	if err != nil {
		if !errors.Is(err, metadata.ErrUnsupported) && !errors.Is(err, metadata.ErrInvalidPatch) {
			panic(err)
		}
		fmt.Fprintf(os.Stderr, "%s %s: %v\n", t.name(), f, err)
		return "rejected"
	}
	standard := read(b, pair[0])
	if *samples != "" && t.format == "jpeg" && t.preference == standard {
		check(os.WriteFile(filepath.Join(*samples, t.preference+"-"+string(f)+".jpg"), b, 0600))
	}
	if standard == "mismatch" || standard == "conflict" || standard == "unknown" {
		return standard
	}
	// Edit with the default writer to test discovery of the existing packet.
	edited, err := update(registry, b, metadata.Set, pair[1])
	if err != nil || read(edited, pair[1]) != standard {
		return standard + "!edit"
	}
	removed, err := update(registry, edited, metadata.Remove)
	if err != nil || read(removed) != "" {
		return standard + "!remove"
	}
	if multiple {
		added, err := update(registry, b, metadata.Add, pair[1])
		if err == nil {
			if read(added, pair[0], pair[1]) != standard {
				return standard + "!add"
			}
			return standard + "*"
		}
		if !errors.Is(err, metadata.ErrUnsupported) && !errors.Is(err, metadata.ErrInvalidPatch) {
			panic(err)
		}
		return standard + "-"
	}
	return standard
}

func main() {
	flag.Parse()
	if *samples != "" {
		check(os.Mkdir(*samples, 0700))
	}
	fields := must(registry.Capabilities("jpeg")).Fields
	delete(fields, metadata.DPI) // Registry shorthand for three physical tags.
	if !slices.Equal(slices.Sorted(maps.Keys(fields)), slices.Sorted(maps.Keys(values))) {
		panic("update the sample values for the JPEG field catalog")
	}
	ts := targets()
	report := csv.NewWriter(os.Stdout)
	report.Comma = '\t'
	if *transfer {
		auditTransfers(report, ts)
		report.Flush()
		check(report.Error())
		return
	}
	header := []string{"field", "group"}
	for _, t := range ts {
		header = append(header, t.name())
	}
	check(report.Write(header))
	for _, f := range slices.Sorted(maps.Keys(values)) {
		def, _ := metadata.LookupField(f)
		row := []string{string(f), string(def.Group)}
		for _, t := range ts {
			row = append(row, t.probe(f, values[f], def.Multiple))
		}
		check(report.Write(row))
	}
	report.Flush()
	check(report.Error())
}

// Exercise real source and destination packets separately from the pixel encoder.
// A successful plan alone cannot prove that the destination retained the value.
func auditTransfers(report *csv.Writer, targets []target) {
	adapters := slices.DeleteFunc(targets, func(t target) bool { return t.preference != "default" })
	header := []string{"source", "field"}
	for _, dst := range adapters {
		header = append(header, dst.format)
	}
	check(report.Write(header))
	for _, src := range adapters {
		for _, f := range slices.Sorted(maps.Keys(values)) {
			value := []string{values[f][0]}
			var buf bytes.Buffer
			err := registry.Update(ctx, src.format, bytes.NewReader(src.input), &buf, metadata.Patch{{Field: f, Op: metadata.Set, Values: value}})
			if errors.Is(err, metadata.ErrUnsupported) {
				continue
			} // Recorded by the single-field audit.
			check(err)
			m := must(registry.Read(ctx, src.format, bytes.NewReader(buf.Bytes())))
			if !slices.Equal(m.Fields[f], value) {
				panic(fmt.Sprintf("source %s/%s mismatch", src.format, f))
			}
			row := []string{src.format, string(f)}
			for _, dst := range adapters {
				opts := metadata.ConversionOptions{Policy: metadata.PolicyCustom, Fields: []metadata.Field{f}}
				plan := must(registry.PlanConversion(m, &metadata.Metadata{Format: dst.format}, opts))
				if len(plan.Skipped) > 0 {
					opts.Strict = true
					strict, err := registry.PlanConversion(m, &metadata.Metadata{Format: dst.format}, opts)
					if err == nil || len(strict.Patch) != 0 || strict.CopyICC {
						panic("strict mode accepted a skipped field")
					}
					row = append(row, "skipped")
					continue
				}
				if len(plan.Patch) == 0 {
					panic(fmt.Sprintf("empty plan %s/%s to %s", src.format, f, dst.format))
				}
				var out bytes.Buffer
				check(registry.Update(ctx, dst.format, bytes.NewReader(dst.input), &out, plan.Patch))
				got := must(registry.Read(ctx, dst.format, bytes.NewReader(out.Bytes())))
				if !slices.Equal(got.Fields[f], value) {
					panic(fmt.Sprintf("transfer %s/%s to %s mismatch", src.format, f, dst.format))
				}
				row = append(row, "ok")
			}
			check(report.Write(row))
		}
	}
}
