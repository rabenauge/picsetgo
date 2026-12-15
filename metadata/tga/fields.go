package tga

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math/big"
	"slices"
	"strconv"
	"strings"

	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/internal/dimensions"
)

// Truevision TGA 2.0 Extension Area fields 11, 12 and 16. Width includes
// the required final NUL of each row. Software maps only to the ID.
type textLayout struct {
	field  metadata.Field
	offset int
	width  int
	rows   int
}

var textLayouts = [...]textLayout{
	{metadata.Authors, 2, 41, 1},
	{metadata.Comments, 43, 81, 4},
	{metadata.Software, 426, 41, 1},
}

func textCapabilities() metadata.Capabilities {
	fields := make(map[metadata.Field]metadata.FieldCapabilities)
	for _, l := range textLayouts {
		fields[l.field] = metadata.FieldCapabilities{Read: true, Set: true, Remove: true, Multiple: l.rows > 1, Add: l.rows > 1}
	}
	for _, field := range []metadata.Field{metadata.Gamma, metadata.PixelAspectRatio, metadata.SoftwareVersion} {
		fields[field] = metadata.FieldCapabilities{Read: true, Set: true, Remove: true}
	}
	return metadata.Capabilities{Format: "tga", SupportedStandards: []string{"TGA"}, SupportsRawMetadata: true, SupportsUnicode: false, CanRead: true, CanRewriteLosslessly: true, CanSanitize: true, Fields: fields}.Describe()
}

func printableASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < ' ' || s[i] > '~' {
			return false
		}
	}
	return true
}

func validateTextPatch(p metadata.Patch) error {
	if err := textCapabilities().Validate(p); err != nil {
		return err
	}
	for _, c := range p {
		if _, _, err := numericField(c); err != nil {
			return err
		}
	}
	for _, l := range textLayouts {
		rows := 0
		for i, change := range p {
			if change.Field != l.field {
				continue
			}
			if change.Op != metadata.Add {
				rows = 0
			}
			rows += len(change.Values)
			if rows > l.rows {
				return fmt.Errorf("%w: TGA change %d exceeds %d %s rows", metadata.ErrInvalidPatch, i, l.rows, l.field)
			}
			for j, v := range change.Values {
				if len(v) >= l.width || !printableASCII(v) {
					return fmt.Errorf("%w: TGA change %d %s requires at most %d printable ASCII bytes per row", metadata.ErrInvalidPatch, i, l.field, l.width-1)
				}
				if j == len(change.Values)-1 && (v == "" || l.rows == 1 && strings.Trim(v, " ") == "") {
					return fmt.Errorf("%w: TGA change %d %s cannot store this blank value", metadata.ErrInvalidPatch, i, l.field)
				}
			}
		}
	}
	return nil
}

func (l textLayout) row(ext []byte, i int) []byte {
	start := l.offset + i*l.width
	return ext[start : start+l.width]
}

func (l textLayout) read(ext []byte) ([]string, error) {
	if ext == nil {
		return nil, nil
	}
	var values []string
	for i := 0; i < l.rows; i++ {
		row := l.row(ext, i)
		if row[len(row)-1] != 0 {
			return nil, fmt.Errorf("%w: TGA %s row %d lacks its final NUL and is available as native data", metadata.ErrUnsupported, l.field, i+1)
		}
		v := string(row[:bytes.IndexByte(row, 0)])
		if !printableASCII(v) {
			return nil, fmt.Errorf("%w: TGA %s row %d contains non-printable or non-ASCII text and is available as native data", metadata.ErrUnsupported, l.field, i+1)
		}
		if v == "" || l.rows == 1 && strings.Trim(v, " ") == "" {
			continue
		}
		for len(values) < i {
			values = append(values, "")
		}
		values = append(values, v)
	}
	return values, nil
}

func readFields(ext []byte) (metadata.Fields, []string) {
	fields := metadata.Fields{}
	var warnings []string
	for _, l := range textLayouts {
		values, err := l.read(ext)
		if err != nil {
			warnings = append(warnings, err.Error())
		} else if len(values) > 0 {
			fields[l.field] = values
		}
	}
	return fields, warnings
}

// editFields returns a replacement for the fixed extension only when a final
// value differs. Unchanged rows retain even their original padding.
func editFields(ext []byte, p metadata.Patch) ([]byte, error) {
	if err := validateTextPatch(p); err != nil {
		return nil, err
	}
	var out []byte
	ensureExtension := func() {
		if out != nil {
			return
		}
		if ext != nil {
			out = bytes.Clone(ext)
			return
		}
		out = make([]byte, standardExtensionSize)
		binary.LittleEndian.PutUint16(out, uint16(len(out)))
		out[469] = ' '
	}
	for _, field := range []metadata.Field{metadata.Gamma, metadata.PixelAspectRatio, metadata.SoftwareVersion} {
		for _, c := range slices.Backward(p) {
			if c.Field != field {
				continue
			}
			if c.Op != metadata.Remove || ext != nil {
				off, value, err := numericField(c)
				if err != nil {
					return nil, err
				}
				ensureExtension()
				copy(out[off:], value)
			}
			break
		}
	}
	for _, l := range textLayouts {
		old, readErr := l.read(ext)
		next := old
		for _, change := range p {
			if change.Field != l.field {
				continue
			}
			if readErr != nil {
				return nil, readErr
			}
			switch change.Op {
			case metadata.Set, metadata.Remove:
				next = change.Values
			case metadata.Add:
				if len(next)+len(change.Values) > l.rows {
					return nil, fmt.Errorf("%w: TGA %s accepts at most %d rows", metadata.ErrInvalidPatch, l.field, l.rows)
				}
				next = slices.Concat(next, change.Values)
			}
		}
		if slices.Equal(old, next) {
			continue
		}
		ensureExtension()
		for i := 0; i < max(len(old), len(next)); i++ {
			var before, after string
			if i < len(old) {
				before = old[i]
			}
			if i < len(next) {
				after = next[i]
			}
			if before != after {
				row := l.row(out, i)
				clear(row)
				copy(row, after)
			}
		}
	}
	if bytes.Equal(out, ext) {
		return nil, nil
	}
	return out, nil
}

// TGA 2.0 Extension Area fields 17, 19 and 20.
func readNumbers(ext []byte, fields metadata.Fields) {
	le := binary.LittleEndian
	n, letter := le.Uint16(ext[467:]), ext[469]
	if n != 0 && (letter == 0 || letter == ' ' || versionLetter(letter)) {
		version := fmt.Sprintf("%d.%02d", n/100, n%100)
		if versionLetter(letter) {
			version += string(letter)
		}
		fields[metadata.SoftwareVersion] = []string{version}
	}
	if x, y := le.Uint16(ext[474:]), le.Uint16(ext[476:]); x != 0 && y != 0 {
		fields[metadata.PixelAspectRatio] = []string{fmt.Sprintf("%d:%d", x, y)}
	}
	if n, d := le.Uint16(ext[478:]), le.Uint16(ext[480:]); n != 0 && d != 0 {
		fields[metadata.Gamma] = []string{fmt.Sprintf("%d/%d", n, d)}
	}
}

func versionLetter(b byte) bool { return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' }

func numericField(c metadata.Change) (int, []byte, error) {
	var off int
	var b [4]byte
	switch c.Field {
	case metadata.SoftwareVersion:
		off = 467
		b[2] = ' '
	case metadata.PixelAspectRatio:
		off = 474
	case metadata.Gamma:
		off = 478
	default:
		return 0, nil, nil
	}
	le := binary.LittleEndian
	if c.Op == metadata.Set {
		s := c.Values[0]
		switch c.Field {
		case metadata.SoftwareVersion:
			if len(s) > 0 && versionLetter(s[len(s)-1]) {
				b[2] = s[len(s)-1]
				s = s[:len(s)-1]
			}
			major, minor, _ := strings.Cut(s, ".")
			n, err := strconv.ParseUint(major+minor, 10, 16)
			if len(major) < 1 || len(major) > 3 || len(minor) != 2 || err != nil || n == 0 {
				return 0, nil, fmt.Errorf("%w: TGA software version requires N.NN and an optional letter", metadata.ErrInvalidPatch)
			}
			le.PutUint16(b[:], uint16(n))
		case metadata.PixelAspectRatio:
			x, y, ok := dimensions.Parse(s, 16)
			if !ok {
				return 0, nil, fmt.Errorf("%w: TGA aspect ratio requires two positive 16-bit integers", metadata.ErrInvalidPatch)
			}
			le.PutUint16(b[:], uint16(x))
			le.PutUint16(b[2:], uint16(y))
		case metadata.Gamma:
			// Bound input and disallow exponents before constructing an exact fraction.
			if len(s) > 64 || strings.Trim(s, "0123456789./") != "" {
				return 0, nil, fmt.Errorf("%w: invalid TGA gamma", metadata.ErrInvalidPatch)
			}
			// Rat interprets a leading zero in a fraction as octal.
			if n, d, fraction := strings.Cut(s, "/"); fraction {
				s = strings.TrimLeft(n, "0") + "/" + strings.TrimLeft(d, "0")
			}
			v, ok := new(big.Rat).SetString(s)
			if !ok || v.Sign() <= 0 || v.Num().BitLen() > 16 || v.Denom().BitLen() > 16 {
				return 0, nil, fmt.Errorf("%w: TGA gamma must fit two positive 16-bit integers", metadata.ErrInvalidPatch)
			}
			le.PutUint16(b[:], uint16(v.Num().Uint64()))
			le.PutUint16(b[2:], uint16(v.Denom().Uint64()))
		}
	}
	if off == 467 {
		return off, b[:3], nil
	}
	return off, b[:], nil
}
