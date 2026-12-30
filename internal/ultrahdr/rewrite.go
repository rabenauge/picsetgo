package ultrahdr

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
)

// SameDeclarations checks that an ordinary metadata edit did not change
// the gain parameters or the directory, even if they were nested inside
// the edited field.
func SameDeclarations(before, after []byte) bool {
	a, b := parseXMP(before), parseXMP(after)
	return a != nil && b != nil && a.size == b.size && a.skip == b.skip && maps.EqualFunc(a.fields, b.fields, slices.Equal[[]string])
}

// EditXMP verifies the directory against the actual JPEG boundaries. Only
// the GainMap Length attribute changes when filtering the auxiliary JPEG.
// Full stripping rebuilds just the rendering properties.
func EditXMP(data []byte, primary bool, padding, oldSize, newSize int, strip bool) ([]byte, error) {
	p := parseXMP(data)
	if p == nil || !primary && !valid(p.parameters()) {
		return nil, errGainMap
	}
	start, end, err := gainLength(data)
	if err != nil || (start != 0) != (p.size != 0) || p.size != 0 && (!primary || p.size != oldSize || p.skip != padding) {
		return nil, errGainMap
	}
	if strip {
		return p.renderingXMP(newSize)
	}
	if start == 0 || oldSize == newSize {
		return data, nil
	}
	out := strconv.AppendInt(bytes.Clone(data[:start]), int64(newSize), 10)
	return append(out, data[end:]...), nil
}

// Locate the quoted attribute via namespace and token offsets. An unrelated
// property may have the same local name or contain the same decimal value.
func gainLength(data []byte) (start, end int, err error) {
	d := xml.NewDecoder(bytes.NewReader(bytes.TrimRight(data, "\x00")))
	for {
		at := int(d.InputOffset())
		t, err := d.Token()
		if err == io.EOF {
			return start, end, nil
		}
		if err != nil {
			return 0, 0, err
		}
		tag, ok := t.(xml.StartElement)
		if !ok {
			continue
		}
		item := false
		for _, a := range tag.Attr {
			if a.Name.Space != itemNS || a.Name.Local != "Semantic" {
				continue
			}
			switch a.Value {
			case "Primary":
			case "GainMap":
				if start != 0 || item {
					return 0, 0, errGainMap
				}
				item = true
			default:
				return 0, 0, errGainMap
			}
		}
		if !item {
			continue
		}
		limit := int(d.InputOffset())
		for _, a := range tag.Attr {
			i := bytes.IndexAny(data[at:limit], "'\"")
			if i < 0 {
				return 0, 0, errGainMap
			}
			at += i + 1
			j := bytes.IndexByte(data[at:limit], data[at-1])
			if j < 0 {
				return 0, 0, errGainMap
			}
			if a.Name.Space == itemNS && a.Name.Local == "Length" {
				if start != 0 {
					return 0, 0, errGainMap
				}
				start, end = at, at+j
			}
			at += j + 1
		}
		if start == 0 {
			return 0, 0, errGainMap
		}
	}
}

// Build an allowlist of numeric or boolean gain properties. Copying an
// entire RDF description would also retain private attributes and siblings.
func (p *packet) renderingXMP(size int) ([]byte, error) {
	var out strings.Builder
	out.WriteString(`<rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#"><rdf:Description xmlns:g="` + GainNS + `" g:Version="1.0">`)
	for _, key := range []string{"BaseRenditionIsHDR", "GainMapMin", "GainMapMax", "Gamma", "OffsetSDR", "OffsetHDR", "HDRCapacityMin", "HDRCapacityMax"} {
		values := p.fields[key]
		if len(values) == 0 {
			continue
		}
		if len(values) != 1 && len(values) != 3 {
			return nil, errGainMap
		}
		out.WriteString("<g:" + key + ">")
		if len(values) == 3 {
			out.WriteString("<rdf:Seq>")
		}
		for _, v := range values {
			if key == "BaseRenditionIsHDR" {
				b, err := strconv.ParseBool(strings.ToLower(v))
				if err != nil {
					return nil, errGainMap
				}
				v = "False"
				if b {
					v = "True"
				}
			} else {
				value := number(v)
				if math.IsNaN(value) {
					return nil, errGainMap
				}
				v = strconv.FormatFloat(value, 'g', -1, 64)
			}
			if len(values) == 3 {
				out.WriteString("<rdf:li>" + v + "</rdf:li>")
			} else {
				out.WriteString(v)
			}
		}
		if len(values) == 3 {
			out.WriteString("</rdf:Seq>")
		}
		out.WriteString("</g:" + key + ">")
	}
	if p.size != 0 {
		fmt.Fprintf(&out, `<c:Directory xmlns:c="http://ns.google.com/photos/1.0/container/" xmlns:i="%s"><rdf:Seq><rdf:li rdf:parseType="Resource"><c:Item i:Semantic="Primary" i:Mime="image/jpeg" i:Padding="%d"/></rdf:li><rdf:li rdf:parseType="Resource"><c:Item i:Semantic="GainMap" i:Mime="image/jpeg" i:Length="%d"/></rdf:li></rdf:Seq></c:Directory>`, itemNS, p.skip, size)
	}
	out.WriteString("</rdf:Description></rdf:RDF>")
	return []byte(out.String()), nil
}
