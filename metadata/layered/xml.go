package layered

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"

	"github.com/rabenauge/picsetgo/metadata"
)

func attr(el xml.StartElement, name string) string {
	for _, a := range el.Attr {
		if a.Name.Space == "" && a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}

// Some Krita templates have an empty mimetype. Require both the editor
// and image MIME declarations in that case, as the image decoder does.
func kritaHeader(f *zip.File) bool {
	r, err := f.Open()
	if err != nil {
		return false
	}
	defer r.Close()
	x := xml.NewDecoder(io.LimitReader(r, 1<<20))
	var root xml.Name
	for {
		t, err := x.Token()
		if err != nil {
			return false
		}
		switch el := t.(type) {
		case xml.StartElement:
			if root.Local != "" {
				return el.Name == (xml.Name{Space: root.Space, Local: "IMAGE"}) && attr(el, "mime") == "application/x-kra"
			}
			if el.Name.Local != "DOC" || attr(el, "editor") != "Krita" {
				return false
			}
			root = el.Name
		case xml.EndElement:
			return false
		}
	}
}

func parseXML(ctx context.Context, data []byte, m *metadata.Metadata) error {
	d := m.Document
	krita := m.Format == "krita"
	x := xml.NewDecoder(bytes.NewReader(data))
	var root xml.Name
	var path []string
	var imageSeen bool
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		t, err := x.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		switch el := t.(type) {
		case xml.StartElement:
			n := len(path)
			if n >= 256 {
				return errors.New("XML nesting exceeds 256 elements")
			}
			if n == 0 {
				if root.Local != "" || (krita && el.Name.Local != "DOC") || (!krita && el.Name.Local != "image") {
					return errors.New("unexpected document root")
				}
				root = el.Name
				m.Technical.FormatVersion = attr(el, "version")
				if krita {
					m.Technical.FormatVersion = attr(el, "syntaxVersion")
				}
			}
			// Only follow the native stack structure. Ignore extension
			// subtrees, including elements that reuse native layer names.
			var parent, kind string
			if n > 0 {
				parent = path[n-1]
			}
			if el.Name.Space == root.Space {
				switch name := el.Name.Local; {
				case n == 0 && krita:
					kind = "DOC"
				case n == 0 || parent == "DOC" && name == "IMAGE":
					if imageSeen {
						return errors.New("duplicate canvas")
					}
					imageSeen = true
					if err := canvas(el, d, krita); err != nil {
						return err
					}
					kind = "image"
				case !krita && parent == "image" && name == "stack",
					krita && (parent == "image" || parent == "group") && name == "layers":
					if parent == "image" {
						if d.LayerCount != nil {
							return errors.New("duplicate layer stack")
						}
						d.LayerCount = new(int)
					}
					kind = "stack"
				case parent == "stack" && (name == "layer" || !krita && name == "stack"):
					if len(d.Layers) >= 65536 {
						return errors.New("too many layers and groups")
					}
					depth := n - 2 // image/stack/...
					if krita {
						depth = (n - 3) / 2 // DOC/IMAGE/layers/layer/layers/...
					}
					layer, err := layerInfo(el, depth, krita)
					if err != nil {
						return err
					}
					d.Layers = append(d.Layers, layer)
					if !layer.Group {
						(*d.LayerCount)++
					} else if krita {
						kind = "group"
					} else {
						kind = "stack"
					}
				}
			}
			path = append(path, kind)
		case xml.EndElement:
			path = path[:len(path)-1]
		case xml.CharData:
			if len(path) == 0 && len(bytes.TrimSpace(el)) != 0 {
				return errors.New("text outside XML root")
			}
		}
	}
	if !imageSeen || !krita && d.LayerCount == nil {
		return errors.New("missing image or layer stack")
	}
	return nil
}

func canvas(el xml.StartElement, d *metadata.DocumentMetadata, krita bool) error {
	w, h, x, y := "w", "h", "xres", "yres"
	if krita {
		w, h, x, y = "width", "height", "x-res", "y-res"
	}
	width, e1 := strconv.ParseInt(attr(el, w), 10, 32)
	height, e2 := strconv.ParseInt(attr(el, h), 10, 32)
	if e1 != nil || e2 != nil || width <= 0 || height <= 0 {
		return errors.New("invalid canvas dimensions")
	}
	d.Width, d.Height = int(width), int(height)
	for key, dst := range map[string]*float64{x: &d.XResolution, y: &d.YResolution} {
		if value := attr(el, key); value != "" {
			v, err := strconv.ParseFloat(value, 64)
			if err != nil || !(v >= 0 && v <= math.MaxUint32) {
				return fmt.Errorf("invalid %s resolution", key)
			}
			*dst = v
		}
	}
	return nil
}

func layerInfo(el xml.StartElement, depth int, krita bool) (metadata.LayerInfo, error) {
	l := metadata.LayerInfo{Name: attr(el, "name"), Depth: depth}
	opacity := attr(el, "opacity")
	if krita {
		l.Group = attr(el, "nodetype") == "grouplayer"
		l.BlendMode = attr(el, "compositeop")
		if s := attr(el, "visible"); s != "" {
			v, err := strconv.ParseBool(s)
			if err != nil {
				return l, errors.New("invalid layer visibility")
			}
			l.Visible = &v
		}
		if opacity != "" {
			v, err := strconv.ParseUint(opacity, 10, 8)
			if err != nil {
				return l, errors.New("invalid layer opacity")
			}
			l.Opacity = new(float64(v) / 255)
		}
	} else {
		l.Group = el.Name.Local == "stack"
		l.BlendMode = attr(el, "composite-op")
		if l.BlendMode == "" {
			l.BlendMode = "svg:src-over"
		}
		switch attr(el, "visibility") {
		case "", "visible":
			l.Visible = new(true)
		case "hidden":
			l.Visible = new(false)
		default:
			return l, errors.New("invalid layer visibility")
		}
		l.Opacity = new(1.0)
		if opacity != "" {
			v, err := strconv.ParseFloat(opacity, 64)
			if err != nil || !(v >= 0 && v <= 1) {
				return l, errors.New("invalid layer opacity")
			}
			l.Opacity = &v
		}
	}
	return l, nil
}

var infoFields = map[string]metadata.Field{
	"about/title": metadata.Title, "about/subject": metadata.Subject,
	"about/abstract": metadata.Description, "about/keyword": metadata.Keywords,
	"author/full-name": metadata.Authors,
}

func documentInfo(ctx context.Context, data []byte) (metadata.Fields, error) {
	x := xml.NewDecoder(bytes.NewReader(data))
	fields := metadata.Fields{}
	var path []string
	var text strings.Builder
	var seen bool
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		t, err := x.Token()
		if err == io.EOF && seen {
			return fields, nil
		}
		if err != nil {
			return nil, err
		}
		switch el := t.(type) {
		case xml.StartElement:
			if len(path) >= 256 {
				return nil, errors.New("XML nesting exceeds 256 elements")
			}
			if len(path) == 0 {
				if seen || el.Name.Local != "document-info" {
					return nil, errors.New("unexpected document information root")
				}
				seen = true
			}
			path = append(path, el.Name.Local)
		case xml.CharData:
			if len(path) == 3 {
				text.Write(el)
			}
		case xml.EndElement:
			if len(path) == 3 {
				field := infoFields[path[1]+"/"+path[2]]
				s := strings.TrimSpace(text.String())
				if field != "" && s != "" {
					fields[field] = append(fields[field], s)
				}
				text.Reset()
			}
			path = path[:len(path)-1]
		}
	}
}
