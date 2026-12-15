// Package packet parses and rewrites EXIF, XMP and IPTC/IIM data for the
// metadata adapters. It maps descriptive, capture, GPS and rights fields,
// plans changes across copies and filters recognized private information.
package packet

import (
	"bytes"
	"cmp"
	"encoding/binary"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/rabenauge/picsetgo/metadata"
)

var exifFields = map[uint16]metadata.Field{
	0x010e: metadata.Description,
	0x0131: metadata.Software,
	0x013b: metadata.Authors,
	0x8298: metadata.Copyright,
}

// TIFFTextField returns the normalized field of a descriptive TIFF tag.
func TIFFTextField(tag uint16) metadata.Field { return exifFields[tag] }

// TIFFTextTag returns the descriptive TIFF tag of a normalized field, or zero.
func TIFFTextTag(f metadata.Field) uint16 {
	for tag, field := range exifFields {
		if field == f {
			return tag
		}
	}
	return 0
}

// PhotoDirectoryField distinguishes tags handled by PhotoDirectory from
// top-level descriptive text. This includes ExifIFD UserComment.
func PhotoDirectoryField(f metadata.Field) bool {
	_, ok := photoTags[f]
	return ok
}

// SupportsEXIFField reports whether the EXIF codec handles a normalized field.
func SupportsEXIFField(f metadata.Field) bool {
	return PhotoDirectoryField(f) || TIFFTextTag(f) != 0
}

type exifDirectory struct {
	order   binary.ByteOrder
	entries [][]byte
	next    []byte
	fields  metadata.Fields
}

// ParseEXIF reads fields from the first directory of a bare TIFF payload.
func ParseEXIF(tiff []byte, limit int) (metadata.Fields, error) {
	dir, err := readExifDirectory(tiff, limit)
	if err != nil {
		return nil, err
	}
	maps.Copy(dir.fields, PhotoDirectory{Data: tiff, Order: dir.order, Entries: dir.entries}.Read())
	return dir.fields, nil
}

func readExifDirectory(tiff []byte, limit int) (exifDirectory, error) {
	var dir exifDirectory
	if len(tiff) > limit || len(tiff) < 8 {
		return dir, fmt.Errorf("invalid EXIF header")
	}
	switch string(tiff[:2]) {
	case "II":
		dir.order = binary.LittleEndian
	case "MM":
		dir.order = binary.BigEndian
	default:
		return dir, fmt.Errorf("invalid EXIF byte order")
	}
	order := dir.order
	if order.Uint16(tiff[2:]) != 42 {
		return dir, fmt.Errorf("invalid EXIF TIFF signature")
	}
	offset := uint64(order.Uint32(tiff[4:]))
	if offset < 8 || offset+2 > uint64(len(tiff)) {
		return dir, fmt.Errorf("invalid EXIF IFD0 offset")
	}
	table := tiff[offset:]
	n := int(order.Uint16(table))
	end := 2 + 12*n
	if end+4 > len(table) {
		return dir, fmt.Errorf("truncated EXIF IFD0")
	}
	dir.next = table[end : end+4]
	next := uint64(order.Uint32(dir.next))
	if next != 0 && (next == offset || next < 8 || next+6 > uint64(len(tiff))) {
		return dir, fmt.Errorf("invalid next EXIF IFD offset")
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
		if count == 0 || count > uint64(len(tiff)) || count+uint64(total) > uint64(limit) {
			return dir, fmt.Errorf("invalid EXIF %s text size", field)
		}
		raw := entry[8:]
		if count > 4 {
			start := uint64(order.Uint32(raw))
			if start < 8 || start+count > uint64(len(tiff)) {
				return dir, fmt.Errorf("invalid EXIF %s value offset", field)
			}
			raw = tiff[start:]
		}
		values, err := ParseTIFFText(field, kind, raw[:count])
		if err != nil {
			return dir, err
		}
		dir.fields[field] = append(dir.fields[field], values...)
		total += int(count)
	}
	return dir, nil
}

// ParseTIFFText decodes a bounded ASCII or UTF-8 field in a TIFF directory.
func ParseTIFFText(field metadata.Field, kind uint16, raw []byte) ([]string, error) {
	if kind != 2 && kind != 129 {
		return nil, fmt.Errorf("%w: %s uses TIFF type %d", metadata.ErrUnsupported, field, kind)
	}
	if len(raw) == 0 || raw[len(raw)-1] != 0 {
		return nil, fmt.Errorf("unterminated TIFF %s", field)
	}
	raw = bytes.TrimRight(raw, "\x00")
	if !utf8.Valid(raw) || (kind == 2 && !IsASCII(raw)) {
		return nil, fmt.Errorf("%w: TIFF %s text encoding", metadata.ErrUnsupported, field)
	}
	// Copyright may contain two NUL-separated photographer/editor notices.
	if bytes.IndexByte(raw, 0) >= 0 && (field != metadata.Copyright || bytes.Count(raw, []byte{0}) != 1) {
		return nil, fmt.Errorf("%w: TIFF %s contains embedded NUL", metadata.ErrUnsupported, field)
	}
	return strings.Split(string(raw), "\x00"), nil
}

// ValidateTIFFText checks if a single normalized value fits the selected type.
func ValidateTIFFText(field metadata.Field, kind uint16, value string) error {
	if kind != 2 && kind != 129 || strings.IndexByte(value, 0) >= 0 ||
		(kind == 2 && !IsASCII([]byte(value))) ||
		(kind == 129 && (!utf8.ValidString(value) || strings.HasPrefix(value, "\ufeff"))) {
		return fmt.Errorf("%w: TIFF %s cannot represent value", metadata.ErrUnsupported, field)
	}
	return nil
}

// IsASCII reports whether every byte is in the 7-bit ASCII range.
func IsASCII(value []byte) bool {
	for _, b := range value {
		if b >= utf8.RuneSelf {
			return false
		}
	}
	return true
}

// RewriteEXIF creates a TIFF payload when tiff is nil. For existing data it
// moves IFD0, leaving the original TIFF body in place. Opaque offsets in
// MakerNotes, subdirectories, thumbnails and shared values continue to point
// to their original bytes. Removed values may survive in unreferenced space.
func RewriteEXIF(tiff []byte, patch metadata.Patch, limit int) ([]byte, error) {
	src := tiff
	if src == nil {
		src = []byte("II\x2a\x00\x08\x00\x00\x00\x00\x00\x00\x00\x00\x00")
	}
	dir, err := readExifDirectory(src, limit)
	if err != nil {
		return nil, err
	}
	caps := metadata.Capabilities{Format: "EXIF", CanRewriteLosslessly: true, Fields: make(map[metadata.Field]metadata.FieldCapabilities)}
	for _, field := range exifFields {
		caps.Fields[field] = metadata.FieldCapabilities{Set: true, Remove: true}
	}
	var photos, text metadata.Patch
	for _, change := range patch {
		if PhotoDirectoryField(change.Field) {
			photos = append(photos, change)
			continue
		}
		text = append(text, change)
		if len(change.Values) > 1 {
			return nil, fmt.Errorf("%w: EXIF %s accepts one value", metadata.ErrUnsupported, change.Field)
		}
	}
	fields, err := caps.Apply(dir.fields, text)
	if err != nil {
		return nil, err
	}
	changed := make(map[metadata.Field]bool)
	for _, c := range text {
		if !slices.Equal(fields[c.Field], dir.fields[c.Field]) {
			changed[c.Field] = true
		}
	}
	var extra []byte
	if len(photos) > 0 {
		base := src
		if tiff == nil {
			base = src[:8]
		}
		entries, tail, err := (PhotoDirectory{Data: base, Order: dir.order, Entries: dir.entries}).Edit(photos, limit-len(base))
		if err != nil {
			return nil, err
		}
		if entries != nil {
			dir.entries = entries
			extra = tail
		} else {
			photos = nil
		}
	}
	if len(changed) == 0 && len(photos) == 0 {
		return tiff, nil
	}

	out := slices.Clone(src)
	// Discard the temporary empty directory when starting a new TIFF.
	if tiff == nil {
		out = out[:8]
	}
	out = append(out, extra...)
	order := dir.order
	var entries [][]byte
	textBytes := 0
	types := make(map[metadata.Field]uint16)
	for _, entry := range dir.entries {
		field := exifFields[order.Uint16(entry)]
		if !changed[field] {
			// Different entries can refer to the same bytes. Account for
			// each decoded value just as the reader does.
			if field != "" {
				textBytes += int(order.Uint32(entry[4:]))
			}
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
		if err := ValidateTIFFText(field, kind, value); err != nil {
			return nil, err
		}
		if len(value) >= limit-textBytes {
			return nil, fmt.Errorf("%w: EXIF %s exceeds text budget", metadata.ErrUnsupported, field)
		}
		textBytes += len(value) + 1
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
			if len(out)+len(value)+1 > limit {
				return nil, fmt.Errorf("%w: EXIF packet exceeds size limit", metadata.ErrUnsupported)
			}
			order.PutUint32(e[8:], uint32(len(out)))
			out = append(out, value...)
			out = append(out, 0)
		}
		entries = append(entries, e)
	}
	if len(entries) > math.MaxUint16 {
		return nil, fmt.Errorf("%w: too many EXIF IFD0 entries", metadata.ErrUnsupported)
	}
	slices.SortStableFunc(entries, func(a, b []byte) int { return cmp.Compare(order.Uint16(a), order.Uint16(b)) })
	if len(out)%2 != 0 {
		out = append(out, 0)
	}
	if len(out)+6+len(entries)*12 > limit {
		return nil, fmt.Errorf("%w: EXIF packet exceeds size limit", metadata.ErrUnsupported)
	}
	order.PutUint32(out[4:], uint32(len(out)))
	out = append(out, 0, 0)
	order.PutUint16(out[len(out)-2:], uint16(len(entries)))
	for _, e := range entries {
		out = append(out, e...)
	}
	return append(out, dir.next...), nil
}
