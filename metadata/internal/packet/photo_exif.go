package packet

import (
	"cmp"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/rabenauge/picsetgo/internal/exifcomment"
	"github.com/rabenauge/picsetgo/internal/exifgps"
	"github.com/rabenauge/picsetgo/metadata"
)

const (
	exifIFD = 0x8769
	gpsIFD  = 0x8825
)

// A nonzero scope is the pointer tag in the image directory. GPS reference
// tags immediately precede the corresponding unsigned measurements.
type photoTag struct{ scope, tag, kind uint16 }

var photoTags = map[metadata.Field]photoTag{
	metadata.Comments:                 {exifIFD, exifcomment.Tag, 7},
	metadata.CameraMake:               {0, 271, 2},
	metadata.CameraModel:              {0, 272, 2},
	metadata.Orientation:              {0, 274, 3},
	metadata.XResolution:              {0, 282, 5},
	metadata.YResolution:              {0, 283, 5},
	metadata.ResolutionUnit:           {0, 296, 3},
	metadata.ModifiedAt:               {0, 306, 2},
	metadata.CameraSerial:             {exifIFD, 0xa431, 2},
	metadata.LensMake:                 {exifIFD, 0xa433, 2},
	metadata.LensModel:                {exifIFD, 0xa434, 2},
	metadata.LensSerial:               {exifIFD, 0xa435, 2},
	metadata.ExposureTime:             {exifIFD, 0x829a, 5},
	metadata.FNumber:                  {exifIFD, 0x829d, 5},
	metadata.ISO:                      {exifIFD, 0x8827, 3},
	metadata.DateTimeOriginal:         {exifIFD, 0x9003, 2},
	metadata.OffsetTimeOriginal:       {exifIFD, 0x9011, 2},
	metadata.WhiteBalance:             {exifIFD, 0xa403, 3},
	metadata.ExposureProgram:          {exifIFD, 0x8822, 3},
	metadata.MeteringMode:             {exifIFD, 0x9207, 3},
	metadata.ExposureCompensation:     {exifIFD, 0x9204, 10},
	metadata.FocusDistance:            {exifIFD, 0x9206, 5},
	metadata.FocalLength35mm:          {exifIFD, 0xa405, 3},
	metadata.FocalPlaneXResolution:    {exifIFD, 0xa20e, 5},
	metadata.FocalPlaneYResolution:    {exifIFD, 0xa20f, 5},
	metadata.FocalPlaneResolutionUnit: {exifIFD, 0xa210, 3},
	metadata.ImageID:                  {exifIFD, 0xa420, 2},
	metadata.Flash:                    {exifIFD, 0x9209, 3},
	metadata.FocalLength:              {exifIFD, 0x920a, 5},
	metadata.ColorSpace:               {exifIFD, 0xa001, 3},
	metadata.GPSLatitude:              {gpsIFD, 2, 5},
	metadata.GPSLongitude:             {gpsIFD, 4, 5},
	metadata.GPSAltitude:              {gpsIFD, 6, 5},
	metadata.GPSDirectionRef:          {gpsIFD, 16, 2},
	metadata.GPSDirection:             {gpsIFD, 17, 5},
}

// PhotoDirectory operates on validated raw TIFF entries. Subdirectory
// pointers and value offsets are relative to the original TIFF header.
type PhotoDirectory struct {
	NoChildNext bool // JPEG XR stores child directories without a next-IFD pointer.
	Data        []byte
	Order       binary.ByteOrder
	Big         bool
	Entries     [][]byte
}

func (d PhotoDirectory) sizes() (int, int) {
	if d.Big {
		return 8, 8
	}
	return 2, 4
}

func (d PhotoDirectory) word(b []byte) uint64 {
	if d.Big {
		return d.Order.Uint64(b)
	}
	return uint64(d.Order.Uint32(b))
}

func (d PhotoDirectory) put(b []byte, v int) {
	if d.Big {
		d.Order.PutUint64(b, uint64(v))
	} else {
		d.Order.PutUint32(b, uint32(v))
	}
}

func (d PhotoDirectory) child(tag uint16) ([][]byte, []byte, error) {
	count, w := d.sizes()
	nextSize := w
	if d.NoChildNext {
		nextSize = 0
	}
	stride := 4 + 2*w
	var rows [][]byte
	var next []byte
	bad := fmt.Errorf("%w: invalid or repeated EXIF directory %#x", metadata.ErrUnsupported, tag)
	for _, e := range d.Entries {
		if d.Order.Uint16(e) != tag {
			continue
		}
		if next != nil || d.word(e[4:]) != 1 {
			return nil, nil, bad
		}
		var off uint64
		switch d.Order.Uint16(e[2:]) {
		case 4, 13:
			off = uint64(d.Order.Uint32(e[4+w:]))
		case 16, 18:
			if !d.Big {
				return nil, nil, bad
			}
			off = d.word(e[4+w:])
		default:
			return nil, nil, bad
		}
		if off < uint64(2*w) || len(d.Data) < count+nextSize || off > uint64(len(d.Data)-count-nextSize) {
			return nil, nil, bad
		}
		table := d.Data[off:]
		n := uint64(d.Order.Uint16(table))
		if d.Big {
			n = d.word(table)
		}
		if n > math.MaxUint16 || n > uint64((len(table)-count-nextSize)/stride) {
			return nil, nil, bad
		}
		end := count + int(n)*stride
		for i := count; i < end; i += stride {
			rows = append(rows, table[i:i+stride])
		}
		next = table[end : end+nextSize]
	}
	return rows, next, nil
}

func (d PhotoDirectory) raw(e []byte, kind uint16) []byte {
	if e == nil || d.Order.Uint16(e[2:]) != kind {
		return nil
	}
	_, w := d.sizes()
	n := d.word(e[4:])
	if n == 0 || n > 65535 {
		return nil
	}
	switch kind {
	case 1, 3:
		if n != 1 {
			return nil
		}
		if kind == 3 {
			n = 2
		}
	case 5, 10:
		if n != 1 && n != 3 {
			return nil
		}
		n *= 8
	}
	value := e[4+w:]
	if n <= uint64(w) {
		return value[:n]
	}
	off := d.word(value)
	if off < uint64(2*w) || off > uint64(len(d.Data)) || n > uint64(len(d.Data))-off {
		return nil
	}
	return d.Data[off : off+n]
}

func (d PhotoDirectory) decode(f metadata.Field, t photoTag, entries map[uint16][]byte) (string, bool) {
	raw := d.raw(entries[t.tag], t.kind)
	if raw == nil {
		return "", false
	}
	switch t.kind {
	case 7:
		return exifcomment.Decode(raw, d.Order)
	case 2:
		v, err := ParseTIFFText(f, 2, raw)
		if err != nil {
			return "", false
		}
		return v[0], true
	case 3:
		n := d.Order.Uint16(raw)
		if f == metadata.FocalLength35mm && n == 0 {
			return "", false
		}
		return strconv.Itoa(int(n)), true
	}
	if f == metadata.GPSLatitude || f == metadata.GPSLongitude || f == metadata.GPSAltitude {
		kind := uint16(2)
		if f == metadata.GPSAltitude {
			kind = 1
		}
		v, ok := exifgps.Measurement(t.tag, d.Order, raw, d.raw(entries[t.tag-1], kind))
		return decimal(v), ok
	}
	if len(raw) != 8 {
		return "", false
	}
	a, b := d.Order.Uint32(raw), d.Order.Uint32(raw[4:])
	if b == 0 {
		return "", false
	}
	if t.kind == 10 {
		return signedFraction(a, b), true
	}
	if f == metadata.FocusDistance {
		switch a {
		case 0:
			return "", false
		case math.MaxUint32:
			return "infinity", true
		}
	}
	if f == metadata.ExposureTime && a == 1 && b > 1 {
		return fmt.Sprintf("1/%d", b), true
	}
	return decimal(float64(a) / float64(b)), true
}

// Read returns the recognizable values. A malformed child is never followed
// recursively and cannot be overwritten by Edit.
func (d PhotoDirectory) Read() metadata.Fields {
	out := metadata.Fields{}
	for _, scope := range []uint16{0, exifIFD, gpsIFD} {
		rows := d.Entries
		if scope != 0 {
			rows, _, _ = d.child(scope)
		}
		byTag := make(map[uint16][]byte, len(rows))
		for _, e := range rows {
			byTag[d.Order.Uint16(e)] = e
		}
		for f, t := range photoTags {
			if t.scope != scope {
				continue
			}
			if v, ok := d.decode(f, t, byTag); ok {
				out[f] = []string{v}
			} else if f == metadata.Comments && byTag[t.tag] != nil {
				// Remember opaque storage for explicit replacement or removal.
				out[f] = nil
			}
		}
	}
	return out
}

// Normalize equivalent EXIF and XMP fractions before comparing copies.
func signedFraction(a, b uint32) string {
	n, q := int64(int32(a)), int64(int32(b))
	x, y := n, q
	for y != 0 {
		x, y = y, x%y
	}
	n, q = n/x, q/x
	if q < 0 {
		n, q = -n, -q
	}
	if q == 1 {
		return strconv.FormatInt(n, 10)
	}
	return fmt.Sprintf("%d/%d", n, q)
}

// Preserve explicit fractions and bound decimal approximations to the
// numerator range of the target TIFF type.
func rational(s string, maxNumerator uint32) (uint32, uint32, error) {
	if a, b, ok := strings.Cut(s, "/"); ok {
		n, e := strconv.ParseUint(a, 10, 32)
		q, e2 := strconv.ParseUint(b, 10, 32)
		if e == nil && e2 == nil && q > 0 {
			return uint32(n), uint32(q), nil
		}
	}
	v, ok := metadata.Number(s)
	if !ok || v < 0 || v > float64(maxNumerator) {
		return 0, 0, fmt.Errorf("%w: invalid rational", metadata.ErrUnsupported)
	}
	q := uint32(1000000000)
	for v*float64(q) > float64(maxNumerator) {
		q /= 10
	}
	n := uint32(math.Round(v * float64(q)))
	if n == 0 && v != 0 {
		return 0, 0, fmt.Errorf("%w: rational below TIFF precision", metadata.ErrUnsupported)
	}
	a, b := n, q
	for b != 0 {
		a, b = b, a%b
	}
	return n / a, q / a, nil
}

// photoRational returns the two TIFF words, including signed exposure bias
// and the special subject-distance numerator for infinity.
func photoRational(f metadata.Field, s string) (uint32, uint32, error) {
	if f == metadata.FocusDistance && s == "infinity" {
		return math.MaxUint32, 1, nil
	}
	maxNumerator := uint32(math.MaxUint32)
	negative := false
	if f == metadata.ExposureCompensation {
		maxNumerator = math.MaxInt32
		s, negative = strings.CutPrefix(s, "-")
		if negative {
			maxNumerator++
		}
	}
	n, q, err := rational(s, maxNumerator)
	if err != nil {
		return 0, 0, err
	}
	switch f {
	case metadata.ExposureCompensation:
		if q > math.MaxInt32 || n > maxNumerator {
			return 0, 0, fmt.Errorf("%w: signed EXIF rational out of range", metadata.ErrUnsupported)
		}
		if negative {
			n = -n
		}
	case metadata.FocusDistance:
		if n == math.MaxUint32 {
			return 0, 0, fmt.Errorf("%w: reserved subject distance", metadata.ErrUnsupported)
		}
	}
	return n, q, nil
}

type photoWriter struct {
	PhotoDirectory
	extra []byte
	limit int
}

func (d *photoWriter) store(b []byte) (int, error) {
	align, _ := d.sizes()
	off := len(d.Data) + len(d.extra)
	pad := (align - off%align) % align
	if len(b) > d.limit-len(d.extra)-pad {
		return 0, fmt.Errorf("%w: EXIF size limit", metadata.ErrUnsupported)
	}
	d.extra = append(d.extra, make([]byte, pad)...)
	d.extra = append(d.extra, b...)
	return off + pad, nil
}

func (d *photoWriter) entry(tag, kind uint16, n int, b []byte) ([]byte, error) {
	_, w := d.sizes()
	e := make([]byte, 4+2*w)
	d.Order.PutUint16(e, tag)
	d.Order.PutUint16(e[2:], kind)
	d.put(e[4:], n)
	if len(b) <= w {
		copy(e[4+w:], b)
	} else {
		off, err := d.store(b)
		if err != nil {
			return nil, err
		}
		d.put(e[4+w:], off)
	}
	return e, nil
}

func validHexID(s string) bool {
	var id [16]byte
	if len(s) != 2*len(id) {
		return false
	}
	_, err := hex.Decode(id[:], []byte(s))
	return err == nil
}

func (d *photoWriter) encode(f metadata.Field, t photoTag, s string) ([]byte, error) {
	switch t.kind {
	case 7:
		if strings.IndexByte(s, 0) >= 0 {
			return nil, fmt.Errorf("%w: NUL in EXIF UserComment", metadata.ErrInvalidPatch)
		}
		b := exifcomment.Encode(s, d.Order)
		if b == nil {
			return nil, fmt.Errorf("%w: EXIF UserComment exceeds %d bytes", metadata.ErrUnsupported, exifcomment.MaxBytes)
		}
		return d.entry(t.tag, t.kind, len(b), b)
	case 2:
		if f == metadata.ImageID {
			if !validHexID(s) {
				return nil, fmt.Errorf("%w: EXIF ImageUniqueID requires 32 hexadecimal digits", metadata.ErrUnsupported)
			}
		}
		if len(s) >= 65535 || !IsASCII([]byte(s)) {
			return nil, fmt.Errorf("%w: EXIF ASCII %s", metadata.ErrUnsupported, f)
		}
		return d.entry(t.tag, 2, len(s)+1, append([]byte(s), 0))
	case 3:
		n, _ := strconv.Atoi(s)
		b := make([]byte, 2)
		d.Order.PutUint16(b, uint16(n))
		return d.entry(t.tag, 3, 1, b)
	}
	parts := []string{s}
	if f == metadata.GPSLatitude || f == metadata.GPSLongitude {
		v, _ := metadata.Number(s)
		// Round the total before splitting so seconds cannot round up to 60.
		const unit = 10000000
		ticks := int64(math.Round(math.Abs(v) * 3600 * unit))
		parts = []string{strconv.FormatInt(ticks/(3600*unit), 10), strconv.FormatInt(ticks/(60*unit)%60, 10), decimal(float64(ticks%(60*unit)) / unit)}
	} else if f == metadata.GPSAltitude {
		s = strings.TrimPrefix(s, "-")
		parts[0] = s
	}
	var b []byte
	for _, p := range parts {
		n, q, err := photoRational(f, p)
		if err != nil {
			return nil, err
		}
		b = append(b, make([]byte, 8)...)
		d.Order.PutUint32(b[len(b)-8:], n)
		d.Order.PutUint32(b[len(b)-4:], q)
	}
	return d.entry(t.tag, t.kind, len(parts), b)
}

func (d PhotoDirectory) replace(rows [][]byte, changes map[uint16][]byte) [][]byte {
	out := make([][]byte, 0, len(rows)+len(changes))
	for _, e := range rows {
		if _, ok := changes[d.Order.Uint16(e)]; !ok {
			out = append(out, e)
		}
	}
	for _, e := range changes {
		if e != nil {
			out = append(out, e)
		}
	}
	slices.SortStableFunc(out, func(a, b []byte) int { return cmp.Compare(d.Order.Uint16(a), d.Order.Uint16(b)) })
	return out
}

// Edit returns replacement image directory entries and bytes to append at
// EOF. Unchanged values, private entries and MakerNote offsets stay in place.
func (d PhotoDirectory) Edit(p metadata.Patch, limit int) ([][]byte, []byte, error) {
	caps := metadata.Capabilities{Format: "EXIF", CanRewriteLosslessly: true, Fields: map[metadata.Field]metadata.FieldCapabilities{}}
	for f := range photoTags {
		caps.Fields[f] = metadata.FieldCapabilities{Set: true, Remove: true}
	}
	old := d.Read()
	fields, err := caps.Apply(old, p)
	if err != nil {
		return nil, nil, err
	}
	writer := photoWriter{PhotoDirectory: d, limit: limit}
	root := map[uint16][]byte{}
	count, w := d.sizes()
	for _, scope := range []uint16{0, exifIFD, gpsIFD} {
		changes := map[uint16][]byte{}
		for _, f := range slices.Sorted(maps.Keys(photoTags)) {
			t := photoTags[f]
			before, existed := old[f]
			after, present := fields[f]
			if t.scope != scope || existed == present && slices.Equal(before, after) {
				continue
			}
			changes[t.tag] = nil
			paired := scope == gpsIFD && t.tag <= 6
			if paired {
				changes[t.tag-1] = nil
			}
			if len(fields[f]) == 0 {
				continue
			}
			s := fields[f][0]
			if paired {
				v, _ := metadata.Number(s)
				sign := byte(0)
				if v < 0 {
					sign = 1
				}
				kind := uint16(1)
				ref := []byte{sign}
				if f != metadata.GPSAltitude {
					dirs := "NS"
					if f == metadata.GPSLongitude {
						dirs = "EW"
					}
					kind = 2
					ref = []byte{dirs[sign], 0}
				}
				changes[t.tag-1], err = writer.entry(t.tag-1, kind, len(ref), ref)
				if err != nil {
					return nil, nil, err
				}
			}
			changes[t.tag], err = writer.encode(f, t, s)
			if err != nil {
				return nil, nil, err
			}
		}
		if scope == 0 {
			root = changes
			continue
		}
		if len(changes) == 0 {
			continue
		}
		rows, next, err := d.child(scope)
		if err != nil {
			return nil, nil, err
		}
		rows = d.replace(rows, changes)
		if len(rows) == 0 && (len(next) == 0 || d.word(next) == 0) {
			root[scope] = nil
			continue
		}
		if len(rows) > math.MaxUint16 {
			return nil, nil, fmt.Errorf("%w: EXIF directory too large", metadata.ErrUnsupported)
		}
		table := make([]byte, count)
		if d.Big {
			d.put(table, len(rows))
		} else {
			d.Order.PutUint16(table, uint16(len(rows)))
		}
		for _, e := range rows {
			table = append(table, e...)
		}
		if next == nil && !d.NoChildNext {
			next = make([]byte, w)
		}
		off, err := writer.store(append(table, next...))
		if err != nil {
			return nil, nil, err
		}
		ptr := make([]byte, w)
		d.put(ptr, off)
		kind := uint16(4)
		if d.Big {
			kind = 18
		}
		root[scope], err = writer.entry(scope, kind, 1, ptr)
		if err != nil {
			return nil, nil, err
		}
	}
	if len(root) == 0 {
		return nil, nil, nil
	}
	return d.replace(d.Entries, root), writer.extra, nil
}
