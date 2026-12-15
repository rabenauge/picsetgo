package tga

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"slices"
	"strings"

	"github.com/rabenauge/picsetgo/metadata"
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
		if out == nil {
			if ext != nil {
				out = bytes.Clone(ext)
			} else {
				out = make([]byte, 495)
				binary.LittleEndian.PutUint16(out, uint16(len(out)))
				out[469] = ' ' // Unspecified version letter. Existing version bytes stay native.
			}
		}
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
	return out, nil
}
