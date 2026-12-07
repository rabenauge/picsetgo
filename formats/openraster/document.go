// Package openraster reads and writes editable OpenRaster (.ora) documents.
package openraster

import (
	"encoding/xml"
	"errors"
	"fmt"
	"image"
	"math"
)

const (
	format         = "openraster"
	mimeType       = "image/openraster"
	specVersion    = "0.0.6"
	mimeName       = "mimetype"
	stackName      = "stack.xml"
	mergedName     = "mergedimage.png"
	thumbnailName  = "Thumbnails/thumbnail.png"
	normalBlend    = "svg:src-over"
	maxStackDepth  = 128
	maxStackBytes  = 4 << 20
	maxLayerOffset = math.MaxInt32
)

var errUnsupportedLayer = errors.New("unsupported OpenRaster layer")

// Document is the editable layer stack, stored in the decoded Image.Hardware.
// Image.Image holds the rendered canvas. Update it too when editing the layers
// before export. XRes and YRes are pixels per inch, or zero if unspecified.
type Document struct {
	Name       string
	XRes, YRes int
	Layers     []Layer // Topmost first.
}

// Layer is either a raster image or a group. A group has a nil Image and
// holds its children in Layers, topmost first. Set Opacity to 1 for a fully
// opaque layer. Empty CompositeOp and Isolation use the OpenRaster defaults.
type Layer struct {
	Name          string
	Image         image.Image
	Layers        []Layer
	Offset        image.Point
	Opacity       float64
	Hidden        bool
	CompositeOp   string
	Isolation     string // Groups only.
	Selected      bool
	EditLocked    bool
	AlphaPreserve bool
}

func (*Document) SystemName() string { return "OpenRaster" }

func (d *Document) Fields() map[string]any {
	layers, groups := stackCounts(d.Layers)
	fields := map[string]any{"layerCount": layers, "groupCount": groups}
	if d.Name != "" {
		fields["name"] = d.Name
	}
	if d.XRes > 0 && d.YRes > 0 {
		fields["xres"], fields["yres"] = d.XRes, d.YRes
	}
	return fields
}

func stackCounts(layers []Layer) (images, groups int) {
	for _, layer := range layers {
		if layer.Image != nil {
			images++
		} else {
			imagesInGroup, groupsInGroup := stackCounts(layer.Layers)
			images += imagesInGroup
			groups += groupsInGroup + 1
		}
	}
	return images, groups
}

type documentXML struct {
	XMLName xml.Name  `xml:"image"`
	Version string    `xml:"version,attr,omitempty"`
	Name    string    `xml:"name,attr,omitempty"`
	Width   int       `xml:"w,attr"`
	Height  int       `xml:"h,attr"`
	XRes    int       `xml:"xres,attr,omitempty"`
	YRes    int       `xml:"yres,attr,omitempty"`
	Roots   []nodeXML `xml:"stack"`
}

type nodeXML struct {
	XMLName       xml.Name
	Name          string    `xml:"name,attr,omitempty"`
	Source        string    `xml:"src,attr,omitempty"`
	X             int32     `xml:"x,attr,omitempty"`
	Y             int32     `xml:"y,attr,omitempty"`
	Opacity       *float64  `xml:"opacity,attr,omitempty"`
	Visibility    string    `xml:"visibility,attr,omitempty"`
	CompositeOp   string    `xml:"composite-op,attr,omitempty"`
	Isolation     string    `xml:"isolation,attr,omitempty"`
	Selected      bool      `xml:"selected,attr,omitempty"`
	EditLocked    bool      `xml:"edit-locked,attr,omitempty"`
	AlphaPreserve bool      `xml:"alpha-preserve,attr,omitempty"`
	Nodes         []nodeXML `xml:",any"`
}

func (n nodeXML) layer() (Layer, error) {
	opacity := 1.0
	if n.Opacity != nil {
		opacity = *n.Opacity
	}
	if !validOpacity(opacity) {
		return Layer{}, fmt.Errorf("invalid OpenRaster opacity %g", opacity)
	}
	switch n.Visibility {
	case "visible", "hidden", "":
	default:
		return Layer{}, fmt.Errorf("invalid OpenRaster visibility %q", n.Visibility)
	}
	layer := Layer{
		Name: n.Name, Opacity: opacity, Hidden: n.Visibility == "hidden", CompositeOp: n.CompositeOp,
		Selected: n.Selected, EditLocked: n.EditLocked, AlphaPreserve: n.AlphaPreserve,
	}
	switch n.XMLName.Local {
	case "layer":
		if len(n.Nodes) != 0 {
			return Layer{}, fmt.Errorf("%w in %q", errUnsupportedLayer, n.Name)
		}
		layer.Offset = image.Pt(int(n.X), int(n.Y))
	case "stack":
		if !validIsolation(n.Isolation) {
			return Layer{}, fmt.Errorf("invalid OpenRaster isolation %q", n.Isolation)
		}
		layer.Isolation = n.Isolation
	default:
		return Layer{}, fmt.Errorf("%w <%s>", errUnsupportedLayer, n.XMLName.Local)
	}
	return layer, nil
}

func validOpacity(opacity float64) bool { return opacity >= 0 && opacity <= 1 }

func validIsolation(isolation string) bool {
	return isolation == "" || isolation == "auto" || isolation == "isolate"
}
