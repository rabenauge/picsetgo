package iff

import (
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	"math"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/nativeexport"
)

// GIF stores offset overlays. ANIM needs the displayed raster after applying
// each overlay and the previous frame's disposal.
type gifCanvas struct {
	image      *image.NRGBA
	background color.Color
	disposal   []int
	lastRect   image.Rectangle
	clearColor color.Color
	restore    *image.NRGBA
}

func newGIFCanvas(img *picsetgo.Image) (*gifCanvas, error) {
	w, _ := img.Meta["width"].(int)
	h, _ := img.Meta["height"].(int)
	if w == 0 && h == 0 {
		w, h = img.Bounds().Max.X, img.Bounds().Max.Y
	}
	if w > math.MaxUint16 || h > math.MaxUint16 || imagelimit.Dimensions(w, h) != nil {
		return nil, nativeexport.InvalidOptions("invalid GIF logical screen dimensions")
	}
	if _, err := imagelimit.Bytes(w, h, 4, len(img.Frames)); err != nil {
		return nil, err
	}
	c := &gifCanvas{image: image.NewNRGBA(image.Rect(0, 0, w, h)), background: color.Transparent}
	c.disposal, _ = img.Meta["disposal"].([]int)
	pal, _ := img.Meta["globalPalette"].(color.Palette)
	if i, ok := img.Meta["backgroundIndex"].(int); ok && i >= 0 && i < len(pal) && pal[i] != nil {
		c.background = pal[i]
	}
	return c, nil
}

func (c *gifCanvas) draw(src image.Image, frameIndex int) (image.Image, error) {
	p, ok := src.(*image.Paletted)
	if !ok || p == nil || p.Rect.Empty() || !p.Rect.In(c.image.Rect) {
		return nil, nativeexport.InvalidOptions("invalid GIF overlay or bounds")
	}
	// Validate the borrowed overlay before handing it to image/draw.
	if !validPalettedStorage(p) {
		return nil, nativeexport.InvalidOptions("incomplete GIF overlay pixels")
	}
	if len(p.Palette) == 0 || len(p.Palette) > 256 {
		return nil, nativeexport.InvalidOptions("invalid GIF palette size")
	}
	clearColor := c.background
	for _, entry := range p.Palette {
		value, exact := trueColor8(entry)
		if !exact {
			return nil, nativeexport.InvalidOptions("invalid GIF palette entry")
		}
		if value.A == 0 {
			clearColor = color.Transparent
		}
	}
	for y := range p.Rect.Dy() {
		for _, index := range p.Pix[y*p.Stride:][:p.Rect.Dx()] {
			if int(index) >= len(p.Palette) {
				return nil, nativeexport.InvalidOptions("GIF pixel references a missing palette entry")
			}
		}
	}
	switch {
	case frameIndex == 0:
		draw.Draw(c.image, c.image.Rect, image.NewUniform(clearColor), image.Point{}, draw.Src)
	case c.restore != nil:
		draw.Draw(c.image, c.lastRect, c.restore, c.lastRect.Min, draw.Src)
	case c.clearColor != nil:
		draw.Draw(c.image, c.lastRect, image.NewUniform(c.clearColor), image.Point{}, draw.Src)
	}
	c.restore, c.clearColor = nil, nil
	c.lastRect = p.Rect
	if frameIndex < len(c.disposal) {
		switch c.disposal[frameIndex] {
		case gif.DisposalBackground:
			c.clearColor = clearColor
		case gif.DisposalPrevious:
			c.restore = image.NewNRGBA(p.Rect)
			draw.Draw(c.restore, p.Rect, c.image, p.Rect.Min, draw.Src)
		}
	}
	draw.Draw(c.image, p.Rect, p, p.Rect.Min, draw.Over)
	return c.image, nil
}
