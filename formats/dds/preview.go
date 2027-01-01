package dds

import (
	"context"
	"image"
	"image/color"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/previewscale"
)

// Preview samples the original base level, even when the file contains
// smaller mipmaps. Those may be independently authored images.
func (d Decoder) Preview(ctx context.Context, data []byte, o picsetgo.PreviewOptions) (*picsetgo.Image, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if o.FullSize {
		return d.DecodeLimited(data, o.Limits())
	}
	return d.decodeMip(data, 0, o.Limits(), image.Pt(o.MaxWidth, o.MaxHeight))
}

func (h textureHeader) blockPreview(data []byte, m mipSurface, box image.Point) *image.NRGBA {
	// Keep HDR conversion and alpha normalization before interpolation on
	// the full raster path. For modest reductions most blocks are needed.
	if h.blockSize == 0 || h.compression == "BC6H_UF16" || h.compression == "BC6H_SF16" ||
		h.compression == "DXT2" || h.compression == "DXT4" || h.dx10.miscFlags2&7 >= 2 {
		return nil
	}
	size := image.Pt(m.Width, m.Height)
	out := previewscale.Fit(size, box)
	if out.X > m.Width/4 || out.Y > m.Height/4 {
		return nil
	}
	src := &blockImage{
		rect: image.Rectangle{Max: size}, data: data, stride: m.stride,
		size: h.blockSize, decode: h.blockDecoder(h.compression),
	}
	return previewscale.Shrink(src, out)
}

// The bilinear sampler touches up to four adjacent 4×4 blocks per output
// pixel. Cache one of each parity so crossing an edge never evicts a neighbor.
type blockImage struct {
	rect         image.Rectangle
	data         []byte
	stride, size int
	decode       func([]byte, *[16][4]byte)
	cache        [4]struct {
		end    int
		pixels [16][4]byte
	}
}

func (b *blockImage) Bounds() image.Rectangle { return b.rect }
func (b *blockImage) ColorModel() color.Model { return color.NRGBAModel }
func (b *blockImage) At(x, y int) color.Color { return b.pixel(x, y) }
func (b *blockImage) RGBA64At(x, y int) color.RGBA64 {
	r, g, blue, a := b.pixel(x, y).RGBA()
	return color.RGBA64{R: uint16(r), G: uint16(g), B: uint16(blue), A: uint16(a)}
}

func (b *blockImage) pixel(x, y int) color.NRGBA {
	if !image.Pt(x, y).In(b.rect) {
		return color.NRGBA{}
	}
	bx, by := x/4, y/4
	block := &b.cache[(by&1)*2+(bx&1)]
	end := by*b.stride + (bx+1)*b.size
	if block.end != end {
		b.decode(b.data[end-b.size:end], &block.pixels)
		block.end = end
	}
	p := block.pixels[(y%4)*4+x%4]
	return color.NRGBA{R: p[0], G: p[1], B: p[2], A: p[3]}
}
