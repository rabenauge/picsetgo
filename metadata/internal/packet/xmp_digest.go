package packet

import (
	"bytes"
	"crypto/md5" // Photoshop fingerprints the raw IIM resource with MD5.
	"encoding/xml"
	"fmt"
	"strings"

	"github.com/rabenauge/picsetgo/metadata"
)

// UpdateLegacyIPTCDigest synchronizes an existing Photoshop XMP digest after
// an IIM edit. A stale digest can indicate independent edits to the two copies.
func UpdateLegacyIPTCDigest(data, oldIIM, newIIM []byte, limit int) ([]byte, error) {
	if len(data) == 0 {
		return data, nil
	}
	p, err := openXMP(data, limit)
	if err != nil {
		return nil, fmt.Errorf("%w: cannot inspect XMP for IPTC digest: %v", metadata.ErrUnsupported, err)
	}
	typ := propertyType{name: xml.Name{Space: "http://ns.adobe.com/photoshop/1.0/", Local: "LegacyIPTCDigest"}}
	props, err := p.properties(typ)
	if err != nil {
		return nil, err
	}
	if len(props) == 0 {
		return data, nil
	}
	if len(props) != 1 {
		return nil, fmt.Errorf("%w: duplicate XMP LegacyIPTCDigest", metadata.ErrUnsupported)
	}
	prop := props[0]
	values, _, ok := prop.values(typ)
	if !ok || len(values) != 1 {
		return nil, fmt.Errorf("%w: structured XMP LegacyIPTCDigest", metadata.ErrUnsupported)
	}
	value := values[0]
	if !strings.EqualFold(value, fmt.Sprintf("%x", md5.Sum(oldIIM))) {
		return nil, fmt.Errorf("%w: XMP LegacyIPTCDigest does not match IIM data", metadata.ErrUnsupported)
	}
	next := fmt.Sprintf("%x", md5.Sum(newIIM))
	if strings.EqualFold(next, value) {
		return data, nil
	}
	if strings.ToUpper(value) == value {
		next = strings.ToUpper(next)
	}

	start, end := prop.node.openEnd, prop.node.closeStart
	if prop.attrIndex >= 0 {
		a, b, err := attributeSpan(data, prop.node, prop.attrIndex)
		if err != nil {
			return nil, fmt.Errorf("%w: %v", metadata.ErrUnsupported, err)
		}
		// The span ends just after the closing quote. Leave both the quote
		// style and any whitespace around the attribute name and '=' intact.
		start = a + bytes.IndexByte(data[a:b], data[b-1]) + 1
		end = b - 1
	}
	return splice(data, start, end, next), nil
}
