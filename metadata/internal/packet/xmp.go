package packet

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"iter"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/rabenauge/picsetgo/metadata"
)

const (
	photoshopNS = "http://ns.adobe.com/photoshop/1.0/"
	iptcNS      = "http://iptc.org/std/Iptc4xmpCore/1.0/xmlns/"
	mediaNS     = "http://ns.adobe.com/xap/1.0/mm/"
	picsetgoNS  = "https://github.com/rabenauge/picsetgo/ns/1.0/"
	rdfNS       = "http://www.w3.org/1999/02/22-rdf-syntax-ns#"
	dcNS        = "http://purl.org/dc/elements/1.1/"
	xmpNS       = "http://ns.adobe.com/xap/1.0/"
	xmlNS       = "http://www.w3.org/XML/1998/namespace"
)

type propertyType struct {
	field     metadata.Field
	name      xml.Name
	container string // Empty for simple text.
}

var propertyTypes = []propertyType{
	{metadata.Urgency, xml.Name{Space: photoshopNS, Local: "Urgency"}, ""},
	{metadata.SubjectCode, xml.Name{Space: iptcNS, Local: "SubjectCode"}, "Bag"},
	{metadata.Instructions, xml.Name{Space: photoshopNS, Local: "Instructions"}, ""},
	{metadata.DateCreated, xml.Name{Space: photoshopNS, Local: "DateCreated"}, ""},
	{metadata.TimeCreated, xml.Name{Space: picsetgoNS, Local: "TimeCreated"}, ""},
	{metadata.DigitizationDate, xml.Name{Space: picsetgoNS, Local: "DigitizationDate"}, ""},
	{metadata.DigitizationTime, xml.Name{Space: picsetgoNS, Local: "DigitizationTime"}, ""},
	{metadata.BylineTitle, xml.Name{Space: photoshopNS, Local: "AuthorsPosition"}, ""},
	{metadata.CountryCode, xml.Name{Space: iptcNS, Local: "CountryCode"}, ""},
	{metadata.TransmissionReference, xml.Name{Space: photoshopNS, Local: "TransmissionReference"}, ""},
	{metadata.CaptionWriter, xml.Name{Space: photoshopNS, Local: "CaptionWriter"}, ""},
	{metadata.IntellectualGenre, xml.Name{Space: iptcNS, Local: "IntellectualGenre"}, ""},
	{metadata.MetadataDate, xml.Name{Space: xmpNS, Local: "MetadataDate"}, ""},
	{metadata.InstanceID, xml.Name{Space: mediaNS, Local: "InstanceID"}, ""},
	{metadata.RightsMarked, xml.Name{Space: rightsNS, Local: "Marked"}, ""},
	{metadata.Identifier, xml.Name{Space: dcNS, Local: "identifier"}, ""},
	{metadata.DCFormat, xml.Name{Space: dcNS, Local: "format"}, ""},

	{metadata.OffsetTime, xml.Name{Space: exifEXNS, Local: "OffsetTime"}, ""},
	{metadata.OffsetTimeDigitized, xml.Name{Space: exifEXNS, Local: "OffsetTimeDigitized"}, ""},
	{metadata.SubSecTime, xml.Name{Space: picsetgoNS, Local: "SubSecTime"}, ""},
	{metadata.SubSecTimeOriginal, xml.Name{Space: picsetgoNS, Local: "SubSecTimeOriginal"}, ""},
	{metadata.SubSecTimeDigitized, xml.Name{Space: picsetgoNS, Local: "SubSecTimeDigitized"}, ""},
	{metadata.CameraOwnerName, xml.Name{Space: exifEXNS, Local: "CameraOwnerName"}, ""},
	{metadata.LensSpecification, xml.Name{Space: exifEXNS, Local: "LensSpecification"}, ""},
	{metadata.LightSource, xml.Name{Space: exifNS, Local: "LightSource"}, ""},
	{metadata.ExposureMode, xml.Name{Space: exifNS, Local: "ExposureMode"}, ""},
	{metadata.DigitalZoomRatio, xml.Name{Space: exifNS, Local: "DigitalZoomRatio"}, ""},
	{metadata.SceneCaptureType, xml.Name{Space: exifNS, Local: "SceneCaptureType"}, ""},
	{metadata.Contrast, xml.Name{Space: exifNS, Local: "Contrast"}, ""},
	{metadata.Saturation, xml.Name{Space: exifNS, Local: "Saturation"}, ""},
	{metadata.Sharpness, xml.Name{Space: exifNS, Local: "Sharpness"}, ""},
	{metadata.GPSTimeStamp, xml.Name{Space: exifNS, Local: "GPSTimeStamp"}, ""},
	{metadata.GPSSpeedRef, xml.Name{Space: exifNS, Local: "GPSSpeedRef"}, ""},
	{metadata.GPSSpeed, xml.Name{Space: exifNS, Local: "GPSSpeed"}, ""},
	{metadata.GPSMapDatum, xml.Name{Space: exifNS, Local: "GPSMapDatum"}, ""},
	{metadata.GPSDateStamp, xml.Name{Space: picsetgoNS, Local: "GPSDateStamp"}, ""},

	{metadata.Title, xml.Name{Space: dcNS, Local: "title"}, "Alt"},
	{metadata.Description, xml.Name{Space: dcNS, Local: "description"}, "Alt"},
	{metadata.Comments, xml.Name{Space: exifNS, Local: "UserComment"}, "Alt"},
	{metadata.Copyright, xml.Name{Space: dcNS, Local: "rights"}, "Alt"},
	{metadata.Authors, xml.Name{Space: dcNS, Local: "creator"}, "Seq"},
	{metadata.Keywords, xml.Name{Space: dcNS, Local: "subject"}, "Bag"},
	{metadata.Software, xml.Name{Space: xmpNS, Local: "CreatorTool"}, ""},
	{metadata.Subtitle, xml.Name{Space: photoshopNS, Local: "Headline"}, ""},
	{metadata.Contributor, xml.Name{Space: dcNS, Local: "contributor"}, "Bag"},
	{metadata.Publisher, xml.Name{Space: dcNS, Local: "publisher"}, "Bag"},
	{metadata.Website, xml.Name{Space: iptcNS, Local: "CiUrlWork"}, ""},
	{metadata.Contact, xml.Name{Space: iptcNS, Local: "CiEmailWork"}, ""},
	{metadata.Category, xml.Name{Space: photoshopNS, Local: "SupplementalCategories"}, "Bag"},
	{metadata.CategoryCode, xml.Name{Space: photoshopNS, Local: "Category"}, ""},
	{metadata.Rating, xml.Name{Space: xmpNS, Local: "Rating"}, ""},
	{metadata.Label, xml.Name{Space: xmpNS, Local: "Label"}, ""},
	{metadata.Language, xml.Name{Space: dcNS, Local: "language"}, "Bag"},
	{metadata.DocumentID, xml.Name{Space: mediaNS, Local: "DocumentID"}, ""},
	{metadata.ImageID, xml.Name{Space: exifNS, Local: "ImageUniqueID"}, ""},
	{metadata.Source, xml.Name{Space: photoshopNS, Local: "Source"}, ""},
	{metadata.Credit, xml.Name{Space: photoshopNS, Local: "Credit"}, ""},
	{metadata.CreatedAt, xml.Name{Space: xmpNS, Local: "CreateDate"}, ""},
	{metadata.DigitizedAt, xml.Name{Space: exifNS, Local: "DateTimeDigitized"}, ""},
	// Keep these independent from dc:creator (Authors) and dc:subject (Keywords).
	{metadata.Creator, xml.Name{Space: picsetgoNS, Local: "Creator"}, ""},
	{metadata.Subject, xml.Name{Space: picsetgoNS, Local: "Subject"}, ""},
	{metadata.CopyrightYear, xml.Name{Space: picsetgoNS, Local: "CopyrightYear"}, ""},
	{metadata.SoftwareVersion, xml.Name{Space: picsetgoNS, Local: "SoftwareVersion"}, ""},
	{metadata.Organization, xml.Name{Space: picsetgoNS, Local: "Organization"}, ""},
	{metadata.Custom, xml.Name{Space: picsetgoNS, Local: "Custom"}, "Seq"},
	{metadata.ProjectName, xml.Name{Space: picsetgoNS, Local: "ProjectName"}, ""},
	{metadata.CameraMake, xml.Name{Space: tiffNS, Local: "Make"}, ""},
	{metadata.CameraModel, xml.Name{Space: tiffNS, Local: "Model"}, ""},
	{metadata.CameraSerial, xml.Name{Space: exifEXNS, Local: "BodySerialNumber"}, ""},
	{metadata.LensMake, xml.Name{Space: exifEXNS, Local: "LensMake"}, ""},
	{metadata.LensModel, xml.Name{Space: exifEXNS, Local: "LensModel"}, ""},
	{metadata.LensSerial, xml.Name{Space: exifEXNS, Local: "LensSerialNumber"}, ""},
	{metadata.WhiteBalance, xml.Name{Space: exifNS, Local: "WhiteBalance"}, ""},
	{metadata.ExposureProgram, xml.Name{Space: exifNS, Local: "ExposureProgram"}, ""},
	{metadata.MeteringMode, xml.Name{Space: exifNS, Local: "MeteringMode"}, ""},
	{metadata.ExposureCompensation, xml.Name{Space: exifNS, Local: "ExposureBiasValue"}, ""},
	{metadata.FocusDistance, xml.Name{Space: exifNS, Local: "SubjectDistance"}, ""},
	{metadata.FocalLength35mm, xml.Name{Space: exifNS, Local: "FocalLengthIn35mmFilm"}, ""},
	{metadata.FocalPlaneXResolution, xml.Name{Space: exifNS, Local: "FocalPlaneXResolution"}, ""},
	{metadata.FocalPlaneYResolution, xml.Name{Space: exifNS, Local: "FocalPlaneYResolution"}, ""},
	{metadata.FocalPlaneResolutionUnit, xml.Name{Space: exifNS, Local: "FocalPlaneResolutionUnit"}, ""},
	{metadata.City, xml.Name{Space: photoshopNS, Local: "City"}, ""},
	{metadata.LocationDescription, xml.Name{Space: iptcNS, Local: "Location"}, ""},
	{metadata.Region, xml.Name{Space: photoshopNS, Local: "State"}, ""},
	{metadata.Country, xml.Name{Space: photoshopNS, Local: "Country"}, ""},
	{metadata.FocalLength, xml.Name{Space: exifNS, Local: "FocalLength"}, ""},
	{metadata.ISO, xml.Name{Space: exifNS, Local: "ISOSpeedRatings"}, "Seq"},
	{metadata.Flash, xml.Name{Space: exifNS, Local: "Flash"}, ""},
	{metadata.ExposureTime, xml.Name{Space: exifNS, Local: "ExposureTime"}, ""},
	{metadata.FNumber, xml.Name{Space: exifNS, Local: "FNumber"}, ""},
	{metadata.DateTimeOriginal, xml.Name{Space: exifNS, Local: "DateTimeOriginal"}, ""},
	{metadata.OffsetTimeOriginal, xml.Name{Space: exifEXNS, Local: "OffsetTimeOriginal"}, ""},
	{metadata.ModifiedAt, xml.Name{Space: xmpNS, Local: "ModifyDate"}, ""},
	{metadata.GPSLatitude, xml.Name{Space: exifNS, Local: "GPSLatitude"}, ""},
	{metadata.GPSLongitude, xml.Name{Space: exifNS, Local: "GPSLongitude"}, ""},
	{metadata.GPSAltitude, xml.Name{Space: exifNS, Local: "GPSAltitude"}, ""},
	{metadata.GPSDirection, xml.Name{Space: exifNS, Local: "GPSImgDirection"}, ""},
	{metadata.GPSDirectionRef, xml.Name{Space: exifNS, Local: "GPSImgDirectionRef"}, ""},
	{metadata.Orientation, xml.Name{Space: tiffNS, Local: "Orientation"}, ""},
	{metadata.ColorSpace, xml.Name{Space: exifNS, Local: "ColorSpace"}, ""},
	{metadata.ResolutionUnit, xml.Name{Space: tiffNS, Local: "ResolutionUnit"}, ""},
	{metadata.XResolution, xml.Name{Space: tiffNS, Local: "XResolution"}, ""},
	{metadata.YResolution, xml.Name{Space: tiffNS, Local: "YResolution"}, ""},
	{metadata.RightsHolder, xml.Name{Space: rightsNS, Local: "Owner"}, "Bag"},
	{metadata.RightsUsageTerms, xml.Name{Space: rightsNS, Local: "UsageTerms"}, "Alt"},
	{metadata.License, xml.Name{Space: ccNS, Local: "license"}, ""},
	{metadata.LicenseURL, xml.Name{Space: rightsNS, Local: "WebStatement"}, ""},
	{altitudeRef, xml.Name{Space: exifNS, Local: "GPSAltitudeRef"}, ""},
}

// Limit the tree as well as the wire size. A small XML element or attribute
// occupies considerably more space in the tree than in the source.
const maxXMLObjects = 1 << 16

// XMPFields returns independent capabilities for the normalized XMP fields.
func XMPFields() map[metadata.Field]metadata.FieldCapabilities {
	fields := make(map[metadata.Field]metadata.FieldCapabilities, len(propertyTypes))
	for _, typ := range propertyTypes {
		if typ.field == altitudeRef {
			continue
		}
		multi := typ.container == "Seq" && typ.field != metadata.ISO || typ.container == "Bag"
		fields[typ.field] = metadata.FieldCapabilities{Read: true, Set: true, Remove: true, Add: multi, Multiple: multi}
	}
	return fields
}

// XMPFieldOrder visits fields in a stable order for reporting conflicts.
func XMPFieldOrder() iter.Seq[metadata.Field] {
	return func(yield func(metadata.Field) bool) {
		for _, typ := range propertyTypes {
			if typ.field != altitudeRef && !yield(typ.field) {
				return
			}
		}
	}
}

var xmpCapabilities = metadata.Capabilities{Format: "XMP", CanRewriteLosslessly: true, Fields: XMPFields()}

// ValidateXMPText checks the XML 1.0 character repertoire.
func ValidateXMPText(value string) error {
	if !utf8.ValidString(value) {
		return fmt.Errorf("%w: XMP text must be UTF-8", metadata.ErrInvalidPatch)
	}
	for _, r := range value {
		if (r < 32 && r != 9 && r != 10 && r != 13) || r == 0xfffe || r == 0xffff {
			return fmt.Errorf("%w: text cannot be represented in XMP", metadata.ErrInvalidPatch)
		}
	}
	return nil
}

// Byte offsets let us change a property without serializing unrelated XML.
// In particular, namespace prefixes in unknown properties can be significant.
type xmlNode struct {
	xml.StartElement
	start, openEnd, closeStart, end int
	children                        []*xmlNode
	text                            strings.Builder
	markup                          bool
}

type xmpPacket struct {
	data         []byte
	rdf          *xmlNode
	descriptions []*xmlNode
}

// encoding/xml collects every attribute of a start tag before it delivers a
// token. Check very large tags first so the decoder also stays within budget.
func oversizedAttributeList(raw []byte) bool {
	// Even an empty attribute needs a name, an equals sign, two quotes and space.
	if len(raw) < 5*maxXMLObjects || raw[0] != '<' || strings.ContainsRune("/?!", rune(raw[1])) {
		return false
	}
	var quote byte
	count := 0
	for _, b := range raw[1:] {
		if quote != 0 {
			if b == quote {
				quote = 0
			}
			continue
		}
		switch b {
		case '>':
			return false
		case '"', '\'':
			quote = b
		case '=':
			count++
			if count >= maxXMLObjects {
				return true
			}
		}
	}
	return false
}

func openXMP(data []byte, limit int) (*xmpPacket, error) {
	if len(data) > limit {
		return nil, fmt.Errorf("%w: oversized standard XMP", metadata.ErrUnsupported)
	}
	p := &xmpPacket{data: data}
	body := bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	base := len(data) - len(body)
	d := xml.NewDecoder(bytes.NewReader(body))
	var stack []*xmlNode
	var subject string
	roots := 0
	objects := 0
	for {
		start := base + int(d.InputOffset())
		if oversizedAttributeList(data[start:]) {
			return nil, fmt.Errorf("%w: too many XMP attributes", metadata.ErrUnsupported)
		}
		t, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("XMP: %w", err)
		}
		end := base + int(d.InputOffset())
		switch v := t.(type) {
		case xml.StartElement:
			objects += 1 + len(v.Attr)
			if objects > maxXMLObjects {
				return nil, fmt.Errorf("%w: too many XMP elements or attributes", metadata.ErrUnsupported)
			}
			if len(stack) >= 128 {
				return nil, errors.New("XMP nesting exceeds limit")
			}
			n := &xmlNode{StartElement: v.Copy(), start: start, openEnd: end}
			if len(stack) == 0 {
				roots++
			} else {
				parent := stack[len(stack)-1]
				parent.children = append(parent.children, n)
				if parent == p.rdf && v.Name == (xml.Name{Space: rdfNS, Local: "Description"}) {
					about, _ := attr(n, rdfNS, "about")
					_, nodeID := attr(n, rdfNS, "nodeID")
					_, id := attr(n, rdfNS, "ID")
					if nodeID || id || (len(p.descriptions) > 0 && about != subject) {
						return nil, fmt.Errorf("%w: ambiguous XMP subject", metadata.ErrUnsupported)
					}
					subject = about
					p.descriptions = append(p.descriptions, n)
				}
			}
			if v.Name == (xml.Name{Space: rdfNS, Local: "RDF"}) {
				if p.rdf != nil {
					return nil, fmt.Errorf("%w: multiple RDF graphs", metadata.ErrUnsupported)
				}
				p.rdf = n
			}
			stack = append(stack, n)
		case xml.EndElement:
			n := stack[len(stack)-1]
			n.closeStart, n.end = start, end
			stack = stack[:len(stack)-1]
		case xml.CharData:
			if len(stack) > 0 {
				stack[len(stack)-1].text.Write(v)
			} else if len(bytes.TrimSpace(v)) != 0 {
				return nil, errors.New("unexpected text outside XMP root")
			}
		case xml.Comment, xml.ProcInst, xml.Directive:
			if len(stack) > 0 {
				stack[len(stack)-1].markup = true
			}
		}
	}
	if roots != 1 {
		return nil, errors.New("XMP: expected one XML document with an RDF graph")
	}
	if p.rdf == nil {
		return nil, ErrNotXMP
	}
	return p, nil
}

func attr(n *xmlNode, space, local string) (string, bool) {
	for _, a := range n.Attr {
		if a.Name.Space == space && a.Name.Local == local {
			return a.Value, true
		}
	}
	return "", false
}

type property struct {
	node      *xmlNode
	attrIndex int // -1 for an element
}

// IPTC contact fields are properties of the contact resource. Preserve
// unknown siblings and support older, flat properties on the main subject.
func (p *xmpPacket) contactResource() (*xmlNode, error) {
	var node *xmlNode
	for _, desc := range p.descriptions {
		for _, n := range desc.children {
			if n.Name != (xml.Name{Space: iptcNS, Local: "CreatorContactInfo"}) {
				continue
			}
			if node != nil || strings.TrimSpace(n.text.String()) != "" {
				return nil, fmt.Errorf("%w: ambiguous XMP contact", metadata.ErrUnsupported)
			}
			if len(n.children) == 1 && n.children[0].Name == (xml.Name{Space: rdfNS, Local: "Description"}) {
				node = n.children[0]
				continue
			}
			if kind, _ := attr(n, rdfNS, "parseType"); kind != "Resource" {
				return nil, fmt.Errorf("%w: unsupported XMP contact", metadata.ErrUnsupported)
			}
			node = n
		}
	}
	return node, nil
}

func (n *xmlNode) properties(typ propertyType, found []property) []property {
	for i, a := range n.Attr {
		if typ.matches(a.Name) {
			found = append(found, property{n, i})
		}
	}
	for _, child := range n.children {
		if typ.matches(child.Name) {
			found = append(found, property{child, -1})
		}
	}
	return found
}

func (typ propertyType) isContact() bool {
	return typ.field == metadata.Contact || typ.field == metadata.Website
}

func (p *xmpPacket) properties(typ propertyType) ([]property, error) {
	var found []property
	for _, subject := range p.rdf.children {
		before := len(found)
		found = subject.properties(typ, found)
		// Only rdf:Description subjects underwent openXMP's identity checks.
		if len(found) > before && subject.Name != (xml.Name{Space: rdfNS, Local: "Description"}) {
			return nil, fmt.Errorf("%w: XMP %s on a typed RDF subject", metadata.ErrUnsupported, typ.name.Local)
		}
	}
	if typ.isContact() || typ.field == metadata.LocationDescription {
		node, err := p.contactResource()
		if err != nil {
			return nil, err
		}
		if node != nil {
			found = node.properties(typ, found)
		}
	}
	return found, nil
}

func plain(n *xmlNode, lang bool) bool {
	if n.markup {
		return false
	}
	for _, a := range n.Attr {
		if a.Name.Space == "xmlns" || (a.Name.Space == "" && a.Name.Local == "xmlns") {
			continue
		}
		if lang && a.Name == (xml.Name{Space: xmlNS, Local: "lang"}) {
			continue
		}
		return false
	}
	return true
}

// values also identifies the x-default item. Other languages remain native.
func (v property) values(typ propertyType) (values []string, def *xmlNode, ok bool) {
	n := v.node
	if v.attrIndex >= 0 {
		return []string{n.Attr[v.attrIndex].Value}, nil, true
	}
	if typ.field == metadata.License || typ.field == metadata.LicenseURL {
		if resource, ok := attr(n, rdfNS, "resource"); ok {
			return []string{resource}, nil, true
		}
	}
	if typ.field == metadata.Flash && (len(n.children) > 0 || len(n.Attr) > 0 && n.text.Len() == 0) {
		return parseFlash(n)
	}
	if !plain(n, false) {
		return nil, nil, false
	}
	if len(n.children) == 0 {
		return []string{n.text.String()}, nil, true
	}
	if len(n.children) != 1 || strings.TrimSpace(n.text.String()) != "" {
		return nil, nil, false
	}
	c := n.children[0]
	if c.Name != (xml.Name{Space: rdfNS, Local: typ.container}) || !plain(c, false) || strings.TrimSpace(c.text.String()) != "" {
		return nil, nil, false
	}
	for _, li := range c.children {
		if li.Name != (xml.Name{Space: rdfNS, Local: "li"}) {
			return nil, nil, false
		}
		if typ.container == "Alt" {
			lang, exists := attr(li, xmlNS, "lang")
			if !exists {
				return nil, nil, false
			}
			if !strings.EqualFold(lang, "x-default") {
				continue
			}
			if def != nil {
				return nil, nil, false
			}
			def = li
		}
		if len(li.children) > 0 || !plain(li, typ.container == "Alt") {
			return nil, nil, false
		}
		values = append(values, li.text.String())
	}
	return values, def, true
}

// WideXMP recognizes UTF-16/32 packets by their BOM or opening XML tag.
func WideXMP(b []byte) bool {
	for _, signature := range []string{"\xff\xfe", "\xfe\xff", "\x00\x00\xfe\xff", "<\x00", "\x00<", "\x00\x00\x00<"} {
		if bytes.HasPrefix(b, []byte(signature)) {
			return true
		}
	}
	return false
}

// ErrNotXMP identifies an XML document with no XMP RDF graph.
var ErrNotXMP = errors.New("XMP: expected one XML document with an RDF graph")

// ParseXMP reads normalized properties while keeping ambiguous values opaque.
func ParseXMP(data []byte, limit int) (metadata.Fields, error) {
	p, err := openXMP(data, limit)
	if err != nil {
		return nil, err
	}
	out := metadata.Fields{}
	for _, typ := range propertyTypes {
		props, err := p.properties(typ)
		if err != nil {
			out[typ.field] = nil
		} else if len(props) > 0 {
			// A nil value still records presence for the writer, so a complex
			// native property cannot be accidentally shadowed by a new one.
			out[typ.field], _, _ = props[0].values(typ)
		}
	}
	normalizeXMP(out)
	return out, nil
}

func splice(data []byte, a, b int, s string) []byte {
	out := make([]byte, 0, len(data)-(b-a)+len(s))
	out = append(out, data[:a]...)
	out = append(out, s...)
	return append(out, data[b:]...)
}

// addContent expands an empty-element tag while preserving its qualified name.
func addContent(data []byte, n *xmlNode, content string, first bool) []byte {
	if n.openEnd != n.end {
		pos := n.closeStart
		if first {
			pos = n.openEnd
		}
		return splice(data, pos, pos, content)
	}
	name := data[n.start+1 : n.openEnd-2]
	if i := bytes.IndexAny(name, " \t\r\n"); i >= 0 {
		name = name[:i]
	}
	return splice(data, n.openEnd-2, n.end, ">"+content+"</"+string(name)+">")
}

// Escape within the packet budget. Entity expansion can otherwise allocate
// several times the limit before a finished property is checked.
type escapedText struct {
	strings.Builder
	limit int
}

func (b *escapedText) Write(data []byte) (int, error) {
	if len(data) > b.limit-b.Len() {
		return 0, fmt.Errorf("%w: XMP values exceed size limit", metadata.ErrUnsupported)
	}
	return b.Builder.Write(data)
}

func escapeValues(values []string, limit int) error {
	if len(values) > maxXMLObjects {
		return fmt.Errorf("%w: too many XMP values", metadata.ErrUnsupported)
	}
	for i, v := range values {
		if len(v) > limit {
			return fmt.Errorf("%w: XMP values exceed size limit", metadata.ErrUnsupported)
		}
		b := escapedText{limit: limit}
		if err := xml.EscapeText(&b, []byte(v)); err != nil {
			return err
		}
		values[i] = b.String()
		limit -= b.Len()
	}
	return nil
}

func renderProperty(t propertyType, escaped []string) string {
	prefix := prefixes[t.name.Space]
	name := prefix + ":" + t.name.Local
	if t.field == metadata.Flash {
		return renderFlash(escaped[0])
	}
	if t.field == metadata.License || t.field == metadata.LicenseURL {
		return fmt.Sprintf(`<%s xmlns:%s="%s" xmlns:rdf="%s" rdf:resource="%s"/>`, name, prefix, t.name.Space, rdfNS, escaped[0])
	}
	var b strings.Builder
	fmt.Fprintf(&b, `<%s xmlns:%s="%s" xmlns:rdf="%s">`, name, prefix, t.name.Space, rdfNS)
	if t.container == "" {
		b.WriteString(escaped[0])
	} else {
		fmt.Fprintf(&b, "<rdf:%s>", t.container)
		for _, s := range escaped {
			if t.container == "Alt" {
				b.WriteString(`<rdf:li xml:lang="x-default">`)
			} else {
				b.WriteString("<rdf:li>")
			}
			b.WriteString(s)
			b.WriteString("</rdf:li>")
		}
		fmt.Fprintf(&b, "</rdf:%s>", t.container)
	}
	fmt.Fprintf(&b, "</%s>", name)
	return b.String()
}

func xmlSpace(b byte) bool { return b == ' ' || b == '\r' || b == '\n' || b == '\t' }

// attributeSpan locates the nth attribute in an already validated start tag.
// The decoder retains the lexical attribute order, including xmlns attributes.
func attributeSpan(data []byte, n *xmlNode, index int) (int, int, error) {
	i := n.start + 1
	for i < n.openEnd && !xmlSpace(data[i]) {
		i++
	}
	for j := 0; j <= index; j++ {
		end, err := attributeEnd(data, i, n.openEnd)
		if err != nil {
			return 0, 0, err
		}
		if j == index {
			return i, end, nil
		}
		i = end
	}
	return 0, 0, errors.New("XMP: cannot locate RDF attribute")
}

func attributeEnd(data []byte, i, limit int) (int, error) {
	for i < limit && data[i] != '=' {
		i++
	}
	i++
	for i < limit && xmlSpace(data[i]) {
		i++
	}
	if i < limit && (data[i] == '"' || data[i] == 39) {
		if n := bytes.IndexByte(data[i+1:limit], data[i]); n >= 0 {
			return i + 2 + n, nil
		}
	}
	return 0, errors.New("XMP: cannot locate RDF attribute")
}

// RewriteXMP edits selected properties and preserves unrelated XML verbatim.
func RewriteXMP(data []byte, patch metadata.Patch, limit int) ([]byte, error) {
	if err := xmpCapabilities.Validate(patch); err != nil {
		return nil, err
	}
	for _, change := range patch {
		for _, v := range change.Values {
			if err := ValidateXMPText(v); err != nil {
				return nil, err
			}
		}
	}
	if data == nil {
		data = []byte(`<x:xmpmeta xmlns:x="adobe:ns:meta/"><rdf:RDF xmlns:rdf="` + rdfNS + `"><rdf:Description rdf:about=""/></rdf:RDF></x:xmpmeta>`)
	}
	p, err := openXMP(data, limit)
	if err != nil {
		return nil, err
	}
	patch, err = xmpChanges(data, patch, limit)
	if err != nil {
		return nil, err
	}
	for _, typ := range propertyTypes {
		var edits metadata.Patch
		for _, ch := range patch {
			if ch.Field == typ.field {
				edits = append(edits, ch)
			}
		}
		if len(edits) == 0 {
			continue
		}
		data, err = p.edit(typ, edits, limit)
		if err != nil {
			return nil, err
		}
		// The next edit needs fresh offsets. Check the last result as well,
		// since adding properties can exceed the element or nesting limits.
		p, err = openXMP(data, limit)
		if err != nil {
			return nil, err
		}
	}
	return data, nil
}

func (p *xmpPacket) edit(typ propertyType, patch metadata.Patch, limit int) ([]byte, error) {
	props, err := p.properties(typ)
	if err != nil {
		return nil, err
	}
	if len(props) > 1 {
		return nil, fmt.Errorf("%w: duplicate XMP %s", metadata.ErrUnsupported, typ.name.Local)
	}
	var old metadata.Fields
	var def *xmlNode
	if len(props) > 0 {
		vals, d, ok := props[0].values(typ)
		if !ok {
			return nil, fmt.Errorf("%w: structured XMP %s", metadata.ErrUnsupported, typ.name.Local)
		}
		old = metadata.Fields{typ.field: vals}
		def = d
	}
	// The public patch has already been validated. At this point values
	// use XMP wire syntax, including paired coordinates and date offsets.
	values, keep := old[typ.field]
	values = slices.Clone(values)
	for _, ch := range patch {
		switch ch.Op {
		case metadata.Set:
			values, keep = slices.Clone(ch.Values), true
		case metadata.Add:
			values, keep = append(values, ch.Values...), true
		case metadata.Remove:
			values, keep = nil, false
		}
	}
	// Older releases nested Location under CreatorContactInfo. Move only
	// the edited property, leaving unknown contact details intact.
	var legacy bool
	if typ.field == metadata.LocationDescription && keep && len(props) == 1 {
		contact, err := p.contactResource()
		if err != nil {
			return nil, err
		}
		legacy = contact != nil && len(contact.properties(typ, nil)) != 0
	}
	if before, present := old[typ.field]; !legacy && present == keep && slices.Equal(before, values) {
		return p.data, nil
	}
	// Apply returns independent slices; escaping cannot change the patch or source.
	if err := escapeValues(values, limit); err != nil {
		return nil, err
	}
	if len(props) == 0 {
		rendered := renderProperty(typ, values)
		if typ.isContact() {
			node, err := p.contactResource()
			if err != nil {
				return nil, err
			}
			if node != nil {
				return addContent(p.data, node, rendered, false), nil
			}
			rendered = `<Iptc4xmpCore:CreatorContactInfo xmlns:Iptc4xmpCore="` + iptcNS + `" xmlns:rdf="` + rdfNS + `" rdf:parseType="Resource">` + rendered + "</Iptc4xmpCore:CreatorContactInfo>"
		}
		if len(p.descriptions) > 0 {
			return addContent(p.data, p.descriptions[0], rendered, false), nil
		}
		desc := `<rdf:Description xmlns:rdf="` + rdfNS + `" rdf:about="">` + rendered + "</rdf:Description>"
		return addContent(p.data, p.rdf, desc, false), nil
	}
	v := props[0]
	if legacy {
		a, b := v.node.start, v.node.end
		if v.attrIndex >= 0 {
			a, b, err = attributeSpan(p.data, v.node, v.attrIndex)
			if err != nil {
				return nil, err
			}
		}
		// Reparse after removal because offsets in the image description changed.
		clean, err := openXMP(splice(p.data, a, b, ""), limit)
		if err != nil {
			return nil, err
		}
		return addContent(clean.data, clean.descriptions[0], renderProperty(typ, values), false), nil
	}
	if v.attrIndex >= 0 {
		a, b, err := attributeSpan(p.data, v.node, v.attrIndex)
		if err != nil {
			return nil, err
		}
		out := p.data
		if keep {
			out = addContent(out, v.node, renderProperty(typ, values), false)
		}
		return splice(out, a, b, ""), nil
	}
	n := v.node
	if !keep {
		return splice(p.data, n.start, n.end, ""), nil
	}
	if typ.container == "Alt" && len(n.children) > 0 {
		if def == nil {
			item := `<rdf:li xmlns:rdf="` + rdfNS + `" xml:lang="x-default">` + values[0] + "</rdf:li>"
			return addContent(p.data, n.children[0], item, true), nil
		}
		if def.openEnd == def.end {
			return addContent(p.data, def, values[0], false), nil
		}
		return splice(p.data, def.openEnd, def.closeStart, values[0]), nil
	}
	return splice(p.data, n.start, n.end, renderProperty(typ, values)), nil
}
