package pvr

import (
	"image"

	"github.com/rabenauge/picsetgo/internal/pvrtc"
)

func decodePVRTC(img *image.NRGBA, data []byte, width int, opaque bool) {
	pvrtc.Decode(data, img.Rect.Dx(), img.Rect.Dy(), width, opaque, func(x, y int, p [4]byte) {
		copy(img.Pix[img.PixOffset(x, y):], p[:])
	})
}
