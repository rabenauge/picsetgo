package openraster

import (
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

func renderCanvas(bounds image.Rectangle, layers []Layer, budget int) (image.Image, error) {
	canvas, size, err := newRenderSurface(bounds, budget)
	if err != nil {
		return nil, err
	}
	if err := renderLayers(canvas, layers, 1, budget-size); err != nil {
		return nil, err
	}
	return canvas, nil
}

func newRenderSurface(bounds image.Rectangle, budget int) (*image.RGBA64, int, error) {
	size, err := imagelimit.Bytes(bounds.Dx(), bounds.Dy(), 8)
	if err != nil || size > budget {
		return nil, 0, fmt.Errorf("OpenRaster composite exceeds the memory limit: %w", picsetgo.ErrDecodeLimit)
	}
	return image.NewRGBA64(bounds), size, nil
}

func renderLayers(dst *image.RGBA64, layers []Layer, parentOpacity float64, budget int) error {
	for i := len(layers) - 1; i >= 0; i-- {
		layer := layers[i]
		if layer.Hidden || layer.Opacity == 0 {
			continue
		}
		bounds := layerBounds(layer, dst.Bounds())
		if bounds.Empty() {
			continue
		}
		opacity := parentOpacity * layer.Opacity
		if layer.Image == nil && layer.Isolation == "auto" && !layer.AlphaPreserve {
			// Non-isolated stacks pass opacity through to each child and
			// use each child's compositing operation on the current backdrop.
			if err := renderLayers(dst, layer.Layers, opacity, budget); err != nil {
				return err
			}
			continue
		}
		if (layer.CompositeOp != "" && layer.CompositeOp != normalBlend) || layer.AlphaPreserve {
			return fmt.Errorf("OpenRaster layer %q needs a saved canvas for its blending mode", layer.Name)
		}
		if layer.Image != nil {
			source := layer.Image.Bounds().Min.Add(bounds.Min.Sub(layer.Offset))
			drawLayer(dst, bounds, layer.Image, source, opacity)
			continue
		}
		group, size, err := newRenderSurface(bounds, budget)
		if err != nil {
			return err
		}
		if err := renderLayers(group, layer.Layers, 1, budget-size); err != nil {
			return err
		}
		drawLayer(dst, bounds, group, bounds.Min, opacity)
	}
	return nil
}

func layerBounds(layer Layer, canvas image.Rectangle) image.Rectangle {
	if layer.Hidden || layer.Opacity == 0 {
		return image.Rectangle{}
	}
	if layer.Image == nil {
		var bounds image.Rectangle
		for _, child := range layer.Layers {
			bounds = bounds.Union(layerBounds(child, canvas))
		}
		return bounds
	}
	origin, size := layer.Offset, layer.Image.Bounds().Size()
	// Check before adding the size, including on 32-bit builds.
	if origin.X <= canvas.Min.X-size.X || origin.Y <= canvas.Min.Y-size.Y ||
		origin.X >= canvas.Max.X || origin.Y >= canvas.Max.Y {
		return image.Rectangle{}
	}
	return (image.Rectangle{Min: origin, Max: origin.Add(size)}).Intersect(canvas)
}

func drawLayer(dst *image.RGBA64, bounds image.Rectangle, src image.Image, origin image.Point, opacity float64) {
	if pixels, ok := src.(image.RGBA64Image); ok {
		const full = 0xffff
		mask := uint32(math.Round(opacity * full))
		if mask == 0 {
			return
		}
		for y := range bounds.Dy() {
			start := dst.PixOffset(bounds.Min.X, bounds.Min.Y+y)
			row := dst.Pix[start : start+8*bounds.Dx()]
			for x := range bounds.Dx() {
				c := pixels.RGBA64At(origin.X+x, origin.Y+y)
				if c.A == 0 {
					continue
				}
				p := row[x*8:][:8]
				// Porter-Duff source-over on premultiplied 16-bit channels,
				// with the same integer rounding as image/draw.
				remain := full - uint32(c.A)*mask/full
				blend := func(off int, src uint16) {
					old := binary.BigEndian.Uint16(p[off:])
					binary.BigEndian.PutUint16(p[off:], uint16((uint32(old)*remain+uint32(src)*mask)/full))
				}
				blend(0, c.R)
				blend(2, c.G)
				blend(4, c.B)
				blend(6, c.A)
			}
		}
		return
	}
	if opacity == 1 {
		draw.Draw(dst, bounds, src, origin, draw.Over)
		return
	}
	mask := image.NewUniform(color.Alpha16{A: uint16(math.Round(opacity * 65535))})
	draw.DrawMask(dst, bounds, src, origin, mask, image.Point{}, draw.Over)
}
