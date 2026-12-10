package jpeg

import (
	"bytes"
	"cmp"
	"encoding/binary"
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/rabenauge/picsetgo/metadata"
)

const exifID = "Exif\x00\x00"
const appPayloadLimit = 65533

var exifFields = map[uint16]metadata.Field{
	0x010e: metadata.Description,
	0x0131: metadata.Software,
	0x013b: metadata.Authors,
	0x8298: metadata.Copyright,
}

type exifDirectory struct {
	order   binary.ByteOrder
	entries [][]byte
	next    []byte
	fields  metadata.Fields
}

func parseEXIF(payload []byte) (metadata.Fields, error) {
	dir, err := readExifDirectory(payload)
	if err != nil {
		return nil, err
	}
	return dir.fields, nil
}

func readExifDirectory(payload []byte) (exifDirectory, error) {
	var dir exifDirectory
	if len(payload) > appPayloadLimit || !bytes.HasPrefix(payload, []byte(exifID)) || len(payload) < len(exifID)+8 {
		return dir, fmt.Errorf("jpeg: invalid EXIF header")
	}
	tiff := payload[len(exifID):]
	switch string(tiff[:2]) {
	case "II":
		dir.order = binary.LittleEndian
	case "MM":
		dir.order = binary.BigEndian
	default:
		return dir, fmt.Errorf("jpeg: invalid EXIF byte order")
	}
	order := dir.order
	if order.Uint16(tiff[2:]) != 42 {
		return dir, fmt.Errorf("jpeg: invalid EXIF TIFF signature")
	}
	offset := uint64(order.Uint32(tiff[4:]))
	if offset < 8 || offset+2 > uint64(len(tiff)) {
		return dir, fmt.Errorf("jpeg: invalid EXIF IFD0 offset")
	}
	table := tiff[offset:]
	n := int(order.Uint16(table))
	end := 2 + 12*n
	if end+4 > len(table) {
		return dir, fmt.Errorf("jpeg: truncated EXIF IFD0")
	}
	dir.next = table[end : end+4]
	next := uint64(order.Uint32(dir.next))
	if next != 0 && (next == offset || next < 8 || next+6 > uint64(len(tiff))) {
		return dir, fmt.Errorf("jpeg: invalid next EXIF IFD offset")
	}
	dir.fields = make(metadata.Fields)
	total := 0
	for pos := 2; pos < end; pos += 12 {
		entry := table[pos : pos+12]
		dir.entries = append(dir.entries, entry)
		field, ok := exifFields[order.Uint16(entry)]
		if !ok {
			continue
		}
		kind := order.Uint16(entry[2:])
		if kind != 2 && kind != 129 {
			return dir, fmt.Errorf("%w: EXIF %s uses TIFF type %d", metadata.ErrUnsupported, field, kind)
		}
		count := uint64(order.Uint32(entry[4:]))
		if count == 0 || count > uint64(len(tiff)) || count+uint64(total) > appPayloadLimit {
			return dir, fmt.Errorf("jpeg: invalid EXIF %s text size", field)
		}
		raw := entry[8:]
		if count > 4 {
			start := uint64(order.Uint32(raw))
			if start < 8 || start+count > uint64(len(tiff)) {
				return dir, fmt.Errorf("jpeg: invalid EXIF %s value offset", field)
			}
			raw = tiff[start:]
		}
		raw = raw[:count]
		if raw[len(raw)-1] != 0 {
			return dir, fmt.Errorf("jpeg: unterminated EXIF %s", field)
		}
		raw = bytes.TrimRight(raw, "\x00")
		if !utf8.Valid(raw) || (kind == 2 && !asciiBytes(raw)) {
			return dir, fmt.Errorf("%w: EXIF %s text encoding", metadata.ErrUnsupported, field)
		}
		// Copyright may contain two NUL-separated photographer/editor notices.
		if bytes.IndexByte(raw, 0) >= 0 && (field != metadata.Copyright || bytes.Count(raw, []byte{0}) != 1) {
			return dir, fmt.Errorf("%w: EXIF %s contains embedded NUL", metadata.ErrUnsupported, field)
		}
		dir.fields[field] = append(dir.fields[field], strings.Split(string(raw), "\x00")...)
		total += int(count)
	}
	return dir, nil
}

func asciiBytes(value []byte) bool {
	for _, b := range value {
		if b >= utf8.RuneSelf {
			return false
		}
	}
	return true
}

// Move IFD0, leaving the original TIFF body in place. Opaque offsets in
// MakerNotes, subdirectories, thumbnails and shared values continue to point
// to their original bytes. Removed values may survive in unreferenced space.
func rewriteEXIF(payload []byte, patch metadata.Patch) ([]byte, error) {
	src := payload
	if src == nil {
		src = []byte(exifID + "II\x2a\x00\x08\x00\x00\x00\x00\x00\x00\x00\x00\x00")
	}
	dir, err := readExifDirectory(src)
	if err != nil {
		return nil, err
	}
	caps := metadata.Capabilities{Format: "EXIF", CanRewriteLosslessly: true, Fields: make(map[metadata.Field]metadata.FieldCapabilities)}
	for _, field := range exifFields {
		caps.Fields[field] = metadata.FieldCapabilities{Set: true, Remove: true}
	}
	for _, change := range patch {
		if len(change.Values) > 1 {
			return nil, fmt.Errorf("%w: EXIF %s accepts one value", metadata.ErrUnsupported, change.Field)
		}
	}
	fields, err := caps.Apply(dir.fields, patch)
	if err != nil {
		return nil, err
	}
	changed := make(map[metadata.Field]bool)
	for _, c := range patch {
		if !slices.Equal(fields[c.Field], dir.fields[c.Field]) {
			changed[c.Field] = true
		}
	}
	if len(changed) == 0 {
		return payload, nil
	}

	out := slices.Clone(src)
	// Discard the temporary empty directory when starting a new TIFF.
	if payload == nil {
		out = out[:len(exifID)+8]
	}
	order := dir.order
	var entries [][]byte
	types := make(map[metadata.Field]uint16)
	for _, entry := range dir.entries {
		field := exifFields[order.Uint16(entry)]
		if !changed[field] {
			entries = append(entries, entry)
			continue
		}
		types[field] = order.Uint16(entry[2:])
	}
	for _, tag := range slices.Sorted(maps.Keys(exifFields)) {
		field := exifFields[tag]
		if !changed[field] || len(fields[field]) == 0 {
			continue
		}
		value := fields[field][0]
		kind := types[field]
		if kind == 0 {
			kind = 2
		}
		if strings.IndexByte(value, 0) >= 0 || (kind == 2 && !asciiBytes([]byte(value))) || (kind == 129 && strings.HasPrefix(value, "\ufeff")) {
			return nil, fmt.Errorf("%w: EXIF %s cannot represent value", metadata.ErrUnsupported, field)
		}
		if len(value) >= appPayloadLimit {
			return nil, fmt.Errorf("%w: EXIF %s too large", metadata.ErrUnsupported, field)
		}
		e := make([]byte, 12)
		order.PutUint16(e, tag)
		order.PutUint16(e[2:], kind)
		order.PutUint32(e[4:], uint32(len(value)+1))
		if len(value) < 4 {
			copy(e[8:], value)
		} else {
			if len(out)%2 != 0 {
				out = append(out, 0)
			}
			if len(out)+len(value)+1 > appPayloadLimit {
				return nil, fmt.Errorf("%w: EXIF exceeds APP1 size limit", metadata.ErrUnsupported)
			}
			order.PutUint32(e[8:], uint32(len(out)-len(exifID)))
			out = append(out, value...)
			out = append(out, 0)
		}
		entries = append(entries, e)
	}
	slices.SortStableFunc(entries, func(a, b []byte) int { return cmp.Compare(order.Uint16(a), order.Uint16(b)) })
	if len(out)%2 != 0 {
		out = append(out, 0)
	}
	if len(out)+6+len(entries)*12 > appPayloadLimit {
		return nil, fmt.Errorf("%w: EXIF exceeds APP1 size limit", metadata.ErrUnsupported)
	}
	order.PutUint32(out[len(exifID)+4:], uint32(len(out)-len(exifID)))
	out = append(out, 0, 0)
	order.PutUint16(out[len(out)-2:], uint16(len(entries)))
	for _, e := range entries {
		out = append(out, e...)
	}
	return append(out, dir.next...), nil
}
