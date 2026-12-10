package jpeg

import (
	"bytes"
	"crypto/md5" // Photoshop's IPTCDigest is defined as MD5 of the IIM resource.
	"encoding/binary"
	"fmt"
	"slices"
	"unicode"
	"unicode/utf8"

	"github.com/rabenauge/picsetgo/internal/photoshopresource"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/internal/packet"
)

const photoshopID = "Photoshop 3.0\x00"
const iimResource = 0x0404
const iimDigest = 0x0425
const iimUTF8 = "\x1b%G"

type adobeResource struct {
	id                uint16
	header, data, pad []byte
}

// A resource ID is scoped to its signature. Private signatures may reuse a
// Photoshop ID for entirely different data.
func (r adobeResource) isPhotoshopID(id uint16) bool {
	return r.id == id && string(r.header[:4]) == "8BIM"
}

func readAdobeResources(payload []byte) ([]adobeResource, error) {
	if len(payload) > appPayloadLimit || !bytes.HasPrefix(payload, []byte(photoshopID)) {
		return nil, fmt.Errorf("jpeg: invalid Photoshop APP13 header")
	}
	var resources []adobeResource
	for body := payload[len(photoshopID):]; len(body) > 0; {
		reader := bytes.NewReader(body)
		_, id, n, err := photoshopresource.Header(reader)
		if err != nil {
			return nil, fmt.Errorf("jpeg: Photoshop image resource: %w", err)
		}
		if n+n%2 > int64(reader.Len()) {
			return nil, fmt.Errorf("jpeg: truncated Photoshop image resource %04x", id)
		}
		start := len(body) - reader.Len()
		end := start + int(n)
		padded := end + int(n%2)
		resources = append(resources, adobeResource{id, body[:start], body[start:end], body[end:padded]})
		body = body[padded:]
	}
	return resources, nil
}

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
	{25, metadata.Keywords, 64, true},
	{80, metadata.Authors, 32, true},
	{116, metadata.Copyright, 128, false},
	{120, metadata.Description, 2000, false},
}

func readIIM(raw []byte) ([]iimDataset, error) {
	var datasets []iimDataset
	for len(raw) > 0 {
		if len(raw) < 5 || raw[0] != 0x1c {
			return nil, fmt.Errorf("jpeg: invalid IPTC dataset header")
		}
		count := uint32(binary.BigEndian.Uint16(raw[3:]))
		start := 5
		if count&0x8000 != 0 {
			n := int(count & 0x7fff)
			if n < 1 || n > 4 || n > len(raw)-start {
				return nil, fmt.Errorf("jpeg: invalid IPTC extended length")
			}
			count = 0
			for _, b := range raw[start : start+n] {
				count = count<<8 | uint32(b)
			}
			start += n
		}
		if uint64(count) > uint64(len(raw)-start) {
			return nil, fmt.Errorf("jpeg: truncated IPTC dataset")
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
				return nil, false, fmt.Errorf("%w: IPTC character set %x", metadata.ErrUnsupported, d.data)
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
			if !utf8.Valid(d.data) || (!declaredUTF8 && (!packet.IsASCII(d.data) || bytes.IndexAny(d.data, "\x0e\x0f\x1b") >= 0)) {
				return nil, false, fmt.Errorf("%w: IPTC %s text encoding", metadata.ErrUnsupported, f.field)
			}
			fields[f.field] = append(fields[f.field], string(d.data))
			break
		}
	}
	return fields, declaredUTF8, nil
}

func parseIPTC(payload []byte) (metadata.Fields, error) {
	resources, err := readAdobeResources(payload)
	if err != nil {
		return nil, err
	}
	out := make(metadata.Fields)
	for _, r := range resources {
		if !r.isPhotoshopID(iimResource) {
			continue
		}
		datasets, err := readIIM(r.data)
		if err != nil {
			return nil, err
		}
		fields, _, err := iimTextFields(datasets)
		if err != nil {
			return nil, err
		}
		for k, v := range fields {
			out[k] = append(out[k], v...)
		}
	}
	return out, nil
}

func newDataset(record, id byte, value []byte) iimDataset {
	raw := []byte{0x1c, record, id, byte(len(value) >> 8), byte(len(value))}
	raw = append(raw, value...)
	return iimDataset{record, id, raw, raw[5:]}
}

// Keep existing occurrences in place, including the original raw bytes of
// each unchanged value. Append extra values after the last occurrence, or
// insert a new field in its record when absent.
func replaceDatasets(in []iimDataset, record, id byte, values []string) []iimDataset {
	last := -1
	for i, d := range in {
		if d.record == record && d.id == id {
			last = i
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
	out := make([]iimDataset, 0, len(in)+len(values))
	for _, d := range in[:insertAt] {
		if d.record != record || d.id != id {
			out = append(out, d)
			continue
		}
		if len(values) == 0 {
			continue
		}
		if string(d.data) != values[0] {
			d = newDataset(record, id, []byte(values[0]))
		}
		out = append(out, d)
		values = values[1:]
	}
	for _, s := range values {
		out = append(out, newDataset(record, id, []byte(s)))
	}
	return append(out, in[insertAt:]...)
}

func editIIM(raw []byte, patch metadata.Patch) ([]byte, error) {
	datasets, err := readIIM(raw)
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
		for _, v := range values {
			if len(v) > f.maxBytes {
				return nil, fmt.Errorf("%w: IPTC %s exceeds %d bytes", metadata.ErrUnsupported, f.field, f.maxBytes)
			}
			for _, c := range v {
				if unicode.IsControl(c) && !(f.field == metadata.Description && (c == '\r' || c == '\n')) {
					return nil, fmt.Errorf("%w: IPTC %s contains control character", metadata.ErrUnsupported, f.field)
				}
			}
			size += 5 + len(v)
			if size > appPayloadLimit {
				return nil, fmt.Errorf("%w: IPTC exceeds APP13 size limit", metadata.ErrUnsupported)
			}
			needUTF8 = needUTF8 || !packet.IsASCII([]byte(v))
		}
		datasets = replaceDatasets(datasets, 2, f.id, values)
	}
	if !changed {
		return raw, nil
	}
	if needUTF8 && !declaredUTF8 {
		// Adding a declaration affects even unknown datasets in the application
		// records. Do not relabel legacy or escape-coded private text.
		for _, d := range original {
			if d.record >= 2 && (!packet.IsASCII(d.data) || bytes.IndexAny(d.data, "\x0e\x0f\x1b") >= 0) {
				return nil, fmt.Errorf("%w: cannot declare UTF-8 over existing IPTC data", metadata.ErrUnsupported)
			}
		}
		datasets = replaceDatasets(datasets, 1, 90, []string{iimUTF8})
	}
	if len(raw) == 0 {
		datasets = replaceDatasets(datasets, 2, 0, []string{"\x00\x04"})
	}
	var out []byte
	for _, d := range datasets {
		if len(out)+len(d.raw) > appPayloadLimit {
			return nil, fmt.Errorf("%w: IPTC exceeds APP13 size limit", metadata.ErrUnsupported)
		}
		out = append(out, d.raw...)
	}
	return out, nil
}

func rewriteIPTC(payload []byte, patch metadata.Patch) ([]byte, error) {
	src := payload
	if src == nil {
		src = []byte(photoshopID)
	}
	resources, err := readAdobeResources(src)
	if err != nil {
		return nil, err
	}
	index := -1
	var raw []byte
	for i, r := range resources {
		if r.isPhotoshopID(iimResource) {
			if index >= 0 {
				return nil, fmt.Errorf("%w: multiple IPTC resources in one APP13", metadata.ErrUnsupported)
			}
			index = i
			raw = r.data
		}
	}
	next, err := editIIM(raw, patch)
	if err != nil {
		return nil, err
	}
	if bytes.Equal(raw, next) {
		return payload, nil
	}
	if index < 0 {
		index = len(resources)
		resources = append(resources, adobeResource{id: iimResource, header: []byte("8BIM\x04\x04\x00\x00\x00\x00\x00\x00")})
	}
	result := []byte(photoshopID)
	digest := md5.Sum(next)
	for i, r := range resources {
		start := len(result)
		result = append(result, r.header...)
		switch {
		case i == index:
			binary.BigEndian.PutUint32(result[len(result)-4:], uint32(len(next)))
			result = append(result, next...)
			if len(next)%2 == 1 {
				if len(r.pad) > 0 {
					result = append(result, r.pad...)
				} else {
					result = append(result, 0)
				}
			}
		case r.isPhotoshopID(iimDigest):
			old := md5.Sum(raw)
			if !bytes.Equal(r.data, old[:]) {
				return nil, fmt.Errorf("%w: existing Photoshop IPTC digest does not match IIM data", metadata.ErrUnsupported)
			}
			result = append(result, digest[:]...)
		default:
			result = append(result, r.data...)
			result = append(result, r.pad...)
		}
		if len(result) > appPayloadLimit {
			return nil, fmt.Errorf("%w: Photoshop resource %04x at %d exceeds APP13 size limit", metadata.ErrUnsupported, r.id, start)
		}
	}
	return result, nil
}
