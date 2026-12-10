package jpeg

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/rabenauge/picsetgo/metadata"
)

const (
	rdfNS = "http://www.w3.org/1999/02/22-rdf-syntax-ns#"
	dcNS  = "http://purl.org/dc/elements/1.1/"
	xmpNS = "http://ns.adobe.com/xap/1.0/"
	xmlNS = "http://www.w3.org/XML/1998/namespace"
)

type propertyType struct {
	field     metadata.Field
	name      xml.Name
	container string // Empty for simple text.
}

var propertyTypes = []propertyType{
	{metadata.Title, xml.Name{Space: dcNS, Local: "title"}, "Alt"},
	{metadata.Description, xml.Name{Space: dcNS, Local: "description"}, "Alt"},
	{metadata.Copyright, xml.Name{Space: dcNS, Local: "rights"}, "Alt"},
	{metadata.Authors, xml.Name{Space: dcNS, Local: "creator"}, "Seq"},
	{metadata.Keywords, xml.Name{Space: dcNS, Local: "subject"}, "Bag"},
	{metadata.Software, xml.Name{Space: xmpNS, Local: "CreatorTool"}, ""},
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

func openXMP(data []byte) (*xmpPacket, error) {
	if len(data) > appPayloadLimit {
		return nil, fmt.Errorf("%w: oversized standard XMP", metadata.ErrUnsupported)
	}
	p := &xmpPacket{data: data}
	body := bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	base := len(data) - len(body)
	d := xml.NewDecoder(bytes.NewReader(body))
	var stack []*xmlNode
	var subject string
	roots := 0
	for {
		start := base + int(d.InputOffset())
		t, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("JPEG XMP: %w", err)
		}
		end := base + int(d.InputOffset())
		switch v := t.(type) {
		case xml.StartElement:
			if len(stack) >= 128 {
				return nil, errors.New("JPEG XMP nesting exceeds limit")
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
	if roots != 1 || p.rdf == nil {
		return nil, errors.New("JPEG XMP: expected one XML document with an RDF graph")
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

func (p *xmpPacket) properties(typ propertyType) []property {
	var found []property
	for _, desc := range p.descriptions {
		for i, a := range desc.Attr {
			if a.Name == typ.name {
				found = append(found, property{desc, i})
			}
		}
		for _, n := range desc.children {
			if n.Name == typ.name {
				found = append(found, property{n, -1})
			}
		}
	}
	return found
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

func parseXMP(data []byte) (metadata.Fields, error) {
	p, err := openXMP(data)
	if err != nil {
		return nil, err
	}
	out := metadata.Fields{}
	for _, typ := range propertyTypes {
		props := p.properties(typ)
		if len(props) > 0 {
			// A nil value still records presence for the writer, so a complex
			// native property cannot be accidentally shadowed by a new one.
			out[typ.field], _, _ = props[0].values(typ)
		}
	}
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

func escape(s string) string {
	var b strings.Builder
	xml.EscapeText(&b, []byte(s))
	return b.String()
}

func renderProperty(t propertyType, vs []string) string {
	prefix := "dc"
	if t.name.Space == xmpNS {
		prefix = "xmp"
	}
	name := prefix + ":" + t.name.Local
	var b strings.Builder
	fmt.Fprintf(&b, `<%s xmlns:%s="%s" xmlns:rdf="%s">`, name, prefix, t.name.Space, rdfNS)
	if t.container == "" {
		b.WriteString(escape(vs[0]))
	} else {
		fmt.Fprintf(&b, "<rdf:%s>", t.container)
		for _, s := range vs {
			if t.container == "Alt" {
				b.WriteString(`<rdf:li xml:lang="x-default">`)
			} else {
				b.WriteString("<rdf:li>")
			}
			b.WriteString(escape(s))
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
	for j := 0; i < n.openEnd; j++ {
		start := i
		for i < n.openEnd && xmlSpace(data[i]) {
			i++
		}
		for i < n.openEnd && data[i] != '=' {
			i++
		}
		i++
		for i < n.openEnd && xmlSpace(data[i]) {
			i++
		}
		if i >= n.openEnd || (data[i] != '"' && data[i] != '\'') {
			break
		}
		q := data[i]
		i++
		for i < n.openEnd && data[i] != q {
			i++
		}
		i++
		if j == index && i <= n.openEnd {
			return start, i, nil
		}
	}
	return 0, 0, errors.New("JPEG XMP: cannot locate RDF attribute")
}

func rewriteXMP(data []byte, patch metadata.Patch) ([]byte, error) {
	if len(data) == 0 {
		data = []byte(`<x:xmpmeta xmlns:x="adobe:ns:meta/"><rdf:RDF xmlns:rdf="` + rdfNS + `"><rdf:Description rdf:about=""/></rdf:RDF></x:xmpmeta>`)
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
		p, err := openXMP(data)
		if err != nil {
			return nil, err
		}
		data, err = p.edit(typ, edits)
		if err != nil {
			return nil, err
		}
		if len(data)+len(xmpHeader) > appPayloadLimit {
			return nil, fmt.Errorf("%w: XMP packet exceeds JPEG segment", metadata.ErrUnsupported)
		}
	}
	return data, nil
}

func (p *xmpPacket) edit(typ propertyType, patch metadata.Patch) ([]byte, error) {
	props := p.properties(typ)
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
	f, err := (Adapter{}).Capabilities().Apply(old, patch)
	if err != nil {
		return nil, err
	}
	values, keep := f[typ.field]
	size := 0
	for _, v := range values {
		size += len(v)
		if size > appPayloadLimit {
			return nil, fmt.Errorf("%w: XMP values exceed JPEG segment", metadata.ErrUnsupported)
		}
	}
	if len(props) == 0 {
		if !keep {
			return p.data, nil
		}
		if len(p.descriptions) > 0 {
			return addContent(p.data, p.descriptions[0], renderProperty(typ, values), false), nil
		}
		desc := `<rdf:Description xmlns:rdf="` + rdfNS + `" rdf:about="">` + renderProperty(typ, values) + "</rdf:Description>"
		return addContent(p.data, p.rdf, desc, false), nil
	}
	v := props[0]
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
			item := `<rdf:li xmlns:rdf="` + rdfNS + `" xml:lang="x-default">` + escape(values[0]) + "</rdf:li>"
			return addContent(p.data, n.children[0], item, true), nil
		}
		if def.openEnd == def.end {
			return addContent(p.data, def, escape(values[0]), false), nil
		}
		return splice(p.data, def.openEnd, def.closeStart, escape(values[0])), nil
	}
	return splice(p.data, n.start, n.end, renderProperty(typ, values)), nil
}
