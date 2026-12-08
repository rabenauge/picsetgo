package texturemobile

import (
	"fmt"
	"image"

	"github.com/rabenauge/picsetgo/internal/texturemobile/astcblock"
)

// The caller validates the footprint, image dimensions and exact block count.
func decodeASTC(src []byte, w, h, bw, bh int, srgb bool) (*image.NRGBA, error) {
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y += bh {
		for x := 0; x < w; x += bw {
			dst := out.Pix[out.PixOffset(x, y):]
			if err := astcblock.Decode(src[:16], bw, bh, srgb, dst, out.Stride, min(w-x, bw), min(h-y, bh)); err != nil {
				return nil, fmt.Errorf("ASTC block (%d,%d): %w", x/bw, y/bh, err)
			}
			src = src[16:]
		}
	}
	return out, nil
}
