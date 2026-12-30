package cameraraw

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"math"
	"slices"
	"strings"

	"github.com/rabenauge/picsetgo/metadata"
)

// Inspection describes camera-file metadata and embedded preview headers.
// Fields uses the scalar keys from DecodeMetadataFormat, and Native preserves
// the packets found in the container and its inspected previews.
type Inspection struct {
	Fields       map[string]any
	FieldSources metadata.FieldSources
	Camera       *metadata.CameraMetadata
	Previews     []metadata.PreviewInfo
	Native       []metadata.NativeBlock
	Warnings     []string
}

// InspectMetadata reports capture fields, warnings and previews without
// decompressing the sensor or preview pixels. An optional family hint has
// the same semantics as DecodeMetadataFormat. Previews are ordered largest
// first, with source order breaking equal-area ties.
func InspectMetadata(ctx context.Context, r io.Reader, family string) (Inspection, error) {
	doc, choices, err := inspectMetadata(ctx, r, family)
	if err != nil {
		return Inspection{}, err
	}
	result := Inspection{
		Fields: doc.meta, Warnings: doc.warnings,
	}
	result.recordSource(doc.meta, "container")
	sources := []map[string]any{doc.meta}
	for _, c := range choices {
		if err := ctx.Err(); err != nil {
			return Inspection{}, err
		}
		sources = append(sources, c.metadata)
		result.recordSource(c.metadata, c.origin)
		orientation, _ := c.metadata["previewOrientation"].(int)
		if orientation == 0 {
			orientation = c.orientation
		}
		p := metadata.PreviewInfo{Type: metadata.PreviewImage,
			Format: c.kind, Source: c.origin, Width: c.config.Width, Height: c.config.Height,
			Orientation: orientation,
		}
		if originalRange(c) {
			offset := c.offset
			p.Offset, p.Size = &offset, c.length
		}
		result.Previews = append(result.Previews, p)
	}
	result.Camera = captureFields(sources)

	if len(choices) > 0 {
		recordPreview(doc, choices[0])
	}
	for _, packet := range nativePacketKeys {
		delete(result.Fields, packet.key)
	}
	delete(result.Fields, "comments")
	if c := result.Camera; c != nil {
		// Avoid combining an EXIF timestamp and UTC offset from different sources.
		if c.DateTimeOriginal != "" {
			result.Fields["dateTimeOriginal"] = c.DateTimeOriginal
		}
		if c.OffsetTimeOriginal == "" {
			delete(result.Fields, "offsetTimeOriginal")
		} else {
			result.Fields["offsetTimeOriginal"] = c.OffsetTimeOriginal
		}
	}
	return result, ctx.Err()
}

func originalRange(c choice) bool {
	if c.raster == nil {
		return true
	}
	// A wrapped candidate can be a reconstructed TIFF or a corrected
	// JPEG. The untouched Epson case instead wraps the original section.
	r, _, _ := c.data.Outer()
	if section, ok := r.(*io.SectionReader); ok {
		_, off, size := section.Outer()
		return off == c.offset && size == c.length && size > 0
	}
	return false
}

var nativePacketKeys = [...]struct{ key, standard, name string }{
	{"exif", "EXIF", "EXIF"},
	{"exifUserComment", "EXIF", "UserComment"},
	{"xmp", "XMP", "XMP"},
	{"iptc", "IPTC", "IIM"},
	{"iccProfile", "ICC", "Profile"},
}

// NormalizedFields returns a snapshot of the capture and container values
// selected by the RAW reader, before supplemental XMP and IPTC processing.
func (r Inspection) NormalizedFields() metadata.Fields {
	values := normalizedFields(r.Camera, r.Fields)
	if comments := r.FieldSources[metadata.Comments]; len(comments) > 0 {
		values[metadata.Comments] = slices.Clone(comments[0].Values)
	}
	return values
}

func normalizedFields(camera *metadata.CameraMetadata, fields map[string]any) metadata.Fields {
	values := metadata.CaptureFields(camera)
	if values == nil {
		values = metadata.Fields{}
	}
	for _, f := range []metadata.Field{metadata.Orientation, metadata.ColorSpace, metadata.ResolutionUnit,
		metadata.XResolution, metadata.YResolution, metadata.GPSLatitude, metadata.GPSLongitude, metadata.GPSAltitude} {
		if v, ok := fields[string(f)]; ok {
			values[f] = []string{fmt.Sprint(v)}
		}
	}
	return values
}

// Keep each capture separate before combining the container and previews.
// In particular an offset can belong to a timestamp from a different preview.
func (r *Inspection) recordSource(fields map[string]any, source string) {
	if len(fields) == 0 {
		return
	}
	values := normalizedFields(captureFields([]map[string]any{fields}), fields)
	if v, ok := fields["previewOrientation"].(int); ok && v > 0 && len(values[metadata.Orientation]) == 0 {
		values[metadata.Orientation] = []string{fmt.Sprint(v)}
	}
	for _, packet := range nativePacketKeys {
		if data, ok := fields[packet.key].([]byte); ok {
			block := metadata.NativeBlock{Standard: packet.standard, Name: packet.name, Source: source, Data: data}
			if packet.key == "exifUserComment" {
				if value, ok := fields["comments"].(string); ok {
					r.FieldSources.RecordBlock(len(r.Native), block, metadata.Fields{metadata.Comments: {value}})
				}
			} else if packet.standard == "EXIF" {
				r.FieldSources.RecordBlock(len(r.Native), block, values)
				values = nil
			}
			r.Native = append(r.Native, block)
		}
	}
	r.FieldSources.Record("RAW", source, values)
}

func captureFields(sources []map[string]any) *metadata.CameraMetadata {
	// The camera container takes precedence, then previews in preference order.
	fields := make(map[string]any)
	for i := len(sources) - 1; i >= 0; i-- {
		maps.Copy(fields, sources[i])
	}
	c := metadata.CameraMetadata{}
	c.Make, _ = fields["make"].(string)
	c.Model, _ = fields["model"].(string)
	c.ModifiedAt, _ = fields["dateTime"].(string)
	c.SensorWidth, _ = sources[0]["sensorWidth"].(int)
	c.SensorHeight, _ = sources[0]["sensorHeight"].(int)
	if c.SensorWidth > 0 && c.SensorHeight > 0 && c.SensorWidth <= math.MaxInt32 && c.SensorHeight <= math.MaxInt32 {
		c.SensorResolution = int64(c.SensorWidth) * int64(c.SensorHeight)
	}
	for _, source := range sources {
		at, _ := source["dateTimeOriginal"].(string)
		offset, _ := source["offsetTimeOriginal"].(string)
		if at != "" {
			c.DateTimeOriginal, c.OffsetTimeOriginal = at, offset
			break
		}
		if c.OffsetTimeOriginal == "" {
			c.OffsetTimeOriginal = offset
		}
	}
	// Other capture keys already use the normalized field names.
	m := metadata.Metadata{Fields: metadata.Fields{}}
	if c != (metadata.CameraMetadata{}) {
		m.Camera = &c
	}
	for f := range metadata.RawCameraFields() {
		if f == metadata.DateTimeOriginal || f == metadata.OffsetTimeOriginal {
			continue
		}
		if v, ok := fields[string(f)]; ok {
			m.Fields[f] = []string{fmt.Sprint(v)}
		}
	}
	return m.WithDetails().Camera
}

func inspectMetadata(ctx context.Context, r io.Reader, family string) (*document, []choice, error) {
	s, doc, err := openDocument(ctx, r, strings.TrimPrefix(strings.ToLower(family), "."))
	if err != nil {
		return nil, nil, err
	}
	choices, err := inspect(s, doc)
	if err != nil && !errors.Is(err, ErrNoPreview) {
		return nil, nil, err
	}
	sortChoices(choices, request{})
	return doc, choices, nil
}
