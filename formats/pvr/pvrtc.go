package pvr

import (
	"image"

	"github.com/rabenauge/picsetgo/internal/pvrtc"
)

func decodePVRTC(img *image.NRGBA, data []byte, format pvrtc.Format, opaque bool) {
	format.Decode(data, img.Rect.Dx(), img.Rect.Dy(), opaque, func(x, y int, p [4]byte) {
		copy(img.Pix[img.PixOffset(x, y):], p[:])
	})
}
