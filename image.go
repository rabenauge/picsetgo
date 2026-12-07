package picsetgo

import (
	"image"
	"image/color"
)

// AnimationFrame is an optional decoded animation frame. Delay is measured in
// centiseconds. The largest delay a GIF can store in one frame is 65535.
type AnimationFrame struct {
	Image image.Image
	Delay int
}

// Image is the decoded, normalized representation used by picsetgo.
// Pixel data is always exposed as a standard Go image.Image so the package
// can be used by CLIs, servers, desktop apps, Wails apps, and tests.
// Warnings contains non-fatal decode notes for inputs that were accepted with
// compatibility handling.
type Image struct {
	Image    image.Image
	Frames   []AnimationFrame
	Format   string
	Meta     map[string]any
	Warnings []string
	Hardware Metadata
}

var _ image.Image = (*Image)(nil)

// ColorModel returns the underlying image's color model. An empty or nil
// Image uses color.NRGBAModel.
func (i *Image) ColorModel() color.Model {
	if i == nil || i.Image == nil {
		return color.NRGBAModel
	}
	return i.Image.ColorModel()
}

// At returns the underlying pixel without converting its color or precision.
// An empty or nil Image returns transparent black.
func (i *Image) At(x, y int) color.Color {
	if i == nil || i.Image == nil {
		return color.NRGBA{}
	}
	return i.Image.At(x, y)
}

func (i *Image) Bounds() image.Rectangle {
	if i == nil || i.Image == nil {
		return image.Rectangle{}
	}
	return i.Image.Bounds()
}
