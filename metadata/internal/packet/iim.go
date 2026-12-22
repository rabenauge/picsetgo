package packet

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/rabenauge/picsetgo/metadata"
)

const iimUTF8 = "\x1b%G"

// Each short dataset can occupy just five bytes on disk but needs a pair
// of slices in memory. This also accommodates every possible JPEG APP13.
const maxIIMDatasets = 16384

type iimDataset struct {
	record, id byte
	raw, data  []byte
}

type iimField struct {
	id       byte
	field    metadata.Field
	maxBytes int
	multiple bool
}

var iimFields = []iimField{
	{5, metadata.Title, 64, false},
	{10, metadata.Urgency, 1, false},
	{12, metadata.SubjectCode, 236, true},
	{15, metadata.CategoryCode, 3, false},
	{20, metadata.Category, 32, true},
	{25, metadata.Keywords, 64, true},
	{40, metadata.Instructions, 256, false},
	{55, metadata.DateCreated, 8, false},
	{60, metadata.TimeCreated, 11, false},
	{62, metadata.DigitizationDate, 8, false},
	{63, metadata.DigitizationTime, 11, false},
	{65, metadata.Software, 32, false},
	{70, metadata.SoftwareVersion, 10, false},
	{80, metadata.Authors, 32, true},
	{85, metadata.BylineTitle, 32, true},
	{90, metadata.City, 32, false},
	{92, metadata.LocationDescription, 32, false},
	{95, metadata.Region, 32, false},
	{100, metadata.CountryCode, 3, false},
	{101, metadata.Country, 64, false},
	{103, metadata.TransmissionReference, 32, false},
	{105, metadata.Subtitle, 256, false},
	{110, metadata.Credit, 32, false},
	{115, metadata.Source, 32, false},
	{116, metadata.Copyright, 128, false},
	{118, metadata.Contact, 128, false},
	{120, metadata.Description, 2000, false},
	{122, metadata.CaptionWriter, 32, true},
	{135, metadata.Language, 3, false},
}

func readIIM(raw []byte, limit int) ([]iimDataset, error) {
	if len(raw) > limit {
		return nil, fmt.Errorf("%w: IPTC exceeds size limit", metadata.ErrUnsupported)
	}
	var datasets []iimDataset
	for len(raw) > 0 {
		if len(datasets) == maxIIMDatasets {
			return nil, fmt.Errorf("%w: too many IPTC datasets", metadata.ErrUnsupported)
		}
		if len(raw) < 5 || raw[0] != 0x1c {
			return nil, fmt.Errorf("invalid IPTC dataset header")
		}
		count := uint32(binary.BigEndian.Uint16(raw[3:]))
		start := 5
		if count&0x8000 != 0 {
			n := int(count & 0x7fff)
			if n < 1 || n > 4 || n > len(raw)-start {
				return nil, fmt.Errorf("invalid IPTC extended length")
			}
			count = 0
			for _, b := range raw[start : start+n] {
				count = count<<8 | uint32(b)
			}
			start += n
		}
		if uint64(count) > uint64(len(raw)-start) {
			return nil, fmt.Errorf("truncated IPTC dataset")
		}
		end := start + int(count)
		datasets = append(datasets, iimDataset{raw[1], raw[2], raw[:end], raw[start:end]})
		raw = raw[end:]
	}
	return datasets, nil
}

func iimTextFields(datasets []iimDataset) (metadata.Fields, bool, error) {
	fields := make(metadata.Fields)
	declaredUTF8 := false
	for _, d := range datasets {
		if d.record == 1 && d.id == 90 {
			if string(d.data) != iimUTF8 {
				return nil, false, fmt.Errorf("%w: unknown IPTC character set", metadata.ErrUnsupported)
			}
			declaredUTF8 = true
		}
	}
	for _, d := range datasets {
		if d.record != 2 {
			continue
		}
		for _, f := range iimFields {
			if f.id != d.id {
				continue
			}
			if !utf8.Valid(d.data) || (!declaredUTF8 && (!IsASCII(d.data) || bytes.IndexAny(d.data, "\x0e\x0f\x1b") >= 0)) {
				return nil, false, fmt.Errorf("%w: IPTC %s text encoding", metadata.ErrUnsupported, f.field)
			}
			fields[f.field] = append(fields[f.field], decodeIIMValue(f.field, string(d.data)))
			break
		}
	}
	return fields, declaredUTF8, nil
}

// ParseIIM reads normalized descriptive fields from a bare IPTC IIM resource.
func ParseIIM(raw []byte, limit int) (metadata.Fields, error) {
	datasets, err := readIIM(raw, limit)
	if err != nil {
		return nil, err
	}
	fields, _, err := iimTextFields(datasets)
	return fields, err
}

// SupportsIIMField reports whether a field has a supported IIM text dataset.
func SupportsIIMField(field metadata.Field) bool {
	return slices.ContainsFunc(iimFields, func(f iimField) bool { return field == f.field })
}

func newDataset(record, id byte, value string) iimDataset {
	raw := []byte{0x1c, record, id, byte(len(value) >> 8), byte(len(value))}
	raw = append(raw, value...)
	return iimDataset{record, id, raw, raw[5:]}
}

// Keep existing occurrences in place, including the original raw bytes of
// each unchanged value. Append extra values after the last occurrence, or
// insert a new field in its record when absent.
func replaceDatasets(in []iimDataset, record, id byte, values []string) []iimDataset {
	last := -1
	occurrences := 0
	for i, d := range in {
		if d.record == record && d.id == id {
			last = i
			occurrences++
		}
	}
	insertAt := last + 1
	if last < 0 {
		insertAt = slices.IndexFunc(in, func(d iimDataset) bool {
			return d.record > record || (d.record == record && d.id > id)
		})
		if insertAt < 0 {
			insertAt = len(in)
		}
	}
	out := make([]iimDataset, 0, len(in)-occurrences+len(values))
	for _, d := range in[:insertAt] {
		if d.record != record || d.id != id {
			out = append(out, d)
			continue
		}
		if len(values) == 0 {
			continue
		}
		if string(d.data) != values[0] {
			d = newDataset(record, id, values[0])
		}
		out = append(out, d)
		values = values[1:]
	}
	for _, s := range values {
		out = append(out, newDataset(record, id, s))
	}
	return append(out, in[insertAt:]...)
}

// RewriteIIM edits supported text datasets in a bare IPTC IIM resource.
func RewriteIIM(raw []byte, patch metadata.Patch, limit int) ([]byte, error) {
	datasets, err := readIIM(raw, limit)
	if err != nil {
		return nil, err
	}
	fields, declaredUTF8, err := iimTextFields(datasets)
	if err != nil {
		return nil, err
	}
	caps := metadata.Capabilities{Format: "IPTC IIM", CanRewriteLosslessly: true, Fields: make(map[metadata.Field]metadata.FieldCapabilities)}
	for _, f := range iimFields {
		caps.Fields[f.field] = metadata.FieldCapabilities{Set: true, Add: f.multiple, Multiple: f.multiple, Remove: true}
	}
	// Apply copies the value slices, including intermediate Set and Add edits.
	remaining := maxIIMDatasets
	for _, change := range patch {
		if len(change.Values) > remaining {
			return nil, fmt.Errorf("%w: too many IPTC patch values", metadata.ErrUnsupported)
		}
		remaining -= len(change.Values)
	}
	next, err := caps.Apply(fields, patch)
	if err != nil {
		return nil, err
	}
	original := datasets
	changed := false
	needUTF8 := false
	for _, f := range iimFields {
		values := next[f.field]
		if slices.Equal(values, fields[f.field]) {
			continue
		}
		changed = true
		size := 0
		wire := make([]string, len(values))
		for i, value := range values {
			v := encodeIIMValue(f.field, value)
			wire[i] = v
			if len(v) > f.maxBytes {
				return nil, fmt.Errorf("%w: IPTC %s exceeds %d bytes", metadata.ErrUnsupported, f.field, f.maxBytes)
			}
			for _, c := range v {
				if unicode.IsControl(c) && !((f.field == metadata.Description || f.field == metadata.Instructions) && (c == '\r' || c == '\n')) {
					return nil, fmt.Errorf("%w: IPTC %s contains control character", metadata.ErrUnsupported, f.field)
				}
			}
			size += 5 + len(v)
			if size > limit {
				return nil, fmt.Errorf("%w: IPTC exceeds size limit", metadata.ErrUnsupported)
			}
			needUTF8 = needUTF8 || !IsASCII([]byte(v))
		}
		datasets = replaceDatasets(datasets, 2, f.id, wire)
	}
	if !changed {
		return raw, nil
	}
	if needUTF8 && !declaredUTF8 {
		// Adding a declaration affects even unknown datasets in the application
		// records. Do not relabel legacy or escape-coded private text.
		for _, d := range original {
			if d.record >= 2 && (!IsASCII(d.data) || bytes.IndexAny(d.data, "\x0e\x0f\x1b") >= 0) {
				return nil, fmt.Errorf("%w: cannot declare UTF-8 over existing IPTC data", metadata.ErrUnsupported)
			}
		}
		datasets = replaceDatasets(datasets, 1, 90, []string{iimUTF8})
	}
	if len(raw) == 0 {
		datasets = replaceDatasets(datasets, 2, 0, []string{"\x00\x04"})
	}
	if len(datasets) > maxIIMDatasets {
		return nil, fmt.Errorf("%w: too many IPTC datasets", metadata.ErrUnsupported)
	}
	size := 0
	for _, d := range datasets {
		if len(d.raw) > limit-size {
			return nil, fmt.Errorf("%w: IPTC exceeds size limit", metadata.ErrUnsupported)
		}
		size += len(d.raw)
	}
	out := make([]byte, 0, size)
	for _, d := range datasets {
		out = append(out, d.raw...)
	}
	return out, nil
}

// XMPAndIIMFields also allows repeated IIM byline titles and writers.
// The packet writers still enforce the selected standard's cardinality.
func XMPAndIIMFields() map[metadata.Field]metadata.FieldCapabilities {
	fields := XMPFields()
	for _, f := range iimFields {
		if f.multiple {
			fields[f.field] = metadata.FieldCapabilities{Read: true, Set: true, Add: true, Multiple: true, Remove: true}
		}
	}
	return fields
}

// Keep date and time independent so partial IIM records survive edits.
func decodeIIMValue(field metadata.Field, value string) string {
	switch field {
	case metadata.DateCreated, metadata.DigitizationDate:
		if len(value) == 8 {
			return value[:4] + "-" + value[4:6] + "-" + value[6:]
		}
	case metadata.TimeCreated, metadata.DigitizationTime:
		if len(value) == 11 {
			return value[:2] + ":" + value[2:4] + ":" + value[4:9] + ":" + value[9:]
		}
	case metadata.SubjectCode:
		if len(value) == 13 {
			return strings.TrimPrefix(value, "IPTC:")
		}
	}
	return value
}

func encodeIIMValue(field metadata.Field, value string) string {
	switch field {
	case metadata.DateCreated, metadata.DigitizationDate:
		return strings.ReplaceAll(value, "-", "")
	case metadata.TimeCreated, metadata.DigitizationTime:
		return strings.ReplaceAll(value, ":", "")
	case metadata.SubjectCode:
		// Appending to an existing list can encounter structured references
		// from another provider. Keep their provider and description intact.
		if len(value) == 8 {
			return "IPTC:" + value
		}
	}
	return value
}

// IPTCCompanion identifies date/time components that should share a packet
// when a new field completes a partial timestamp.
func IPTCCompanion(f metadata.Field) metadata.Field {
	switch f {
	case metadata.DateCreated:
		return metadata.TimeCreated
	case metadata.TimeCreated:
		return metadata.DateCreated
	case metadata.DigitizationDate:
		return metadata.DigitizationTime
	case metadata.DigitizationTime:
		return metadata.DigitizationDate
	}
	return ""
}
