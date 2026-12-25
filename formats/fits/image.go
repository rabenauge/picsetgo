package fits

import (
	"encoding/binary"
	"image"
	"image/color"
	"math"
)

// Image retains exact samples in Pix, in FITS order (big endian, first
// row at the bottom, consecutive color planes). The image.Image view is
// a 16-bit preview. Use PhysicalAt for scaled scientific values.
type Image struct {
	Pix              []byte
	rect             image.Rectangle
	bitpix, channels int
	scale, zero      float64
	blank            *int64
	low, high        float64
}

func (im *Image) Bounds() image.Rectangle { return im.rect }
func (im *Image) ColorModel() color.Model { return model(im.channels) }
func (im *Image) Bitpix() int             { return im.bitpix }
func (im *Image) Channels() int           { return im.channels }

// PhysicalAt applies BSCALE and BZERO. The boolean is false for out-of-range
// coordinates, integer BLANK values, NaNs and infinities. Pix preserves
// integer precision even when the value cannot be represented by float64.
func (im *Image) PhysicalAt(x, y, channel int) (float64, bool) {
	if !image.Pt(x, y).In(im.rect) || channel < 0 || channel >= im.channels {
		return 0, false
	}
	return im.sample(((channel+1)*im.rect.Dy()-y-1)*im.rect.Dx() + x)
}

func (im *Image) sample(i int) (float64, bool) {
	var value float64
	var integer int64
	be := binary.BigEndian
	switch im.bitpix {
	case 8:
		integer = int64(im.Pix[i])
	case 16:
		integer = int64(int16(be.Uint16(im.Pix[2*i:])))
	case 32:
		integer = int64(int32(be.Uint32(im.Pix[4*i:])))
	case 64:
		integer = int64(be.Uint64(im.Pix[8*i:]))
	case -32:
		value = float64(math.Float32frombits(be.Uint32(im.Pix[4*i:])))
	case -64:
		value = math.Float64frombits(be.Uint64(im.Pix[8*i:]))
	}
	if im.bitpix > 0 {
		if im.blank != nil && integer == *im.blank {
			return 0, false
		}
		value = float64(integer)
	}
	value = value*im.scale + im.zero
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return 0, false
	}
	return value, true
}

func (im *Image) displayRange() {
	if im.scale == 1 {
		switch {
		case im.bitpix == 8 && im.zero == 0:
			im.high = 255
			return
		case (im.bitpix == 32 || im.bitpix == 64) && im.zero == math.Exp2(float64(im.bitpix-1)):
			im.high = 2*im.zero - 1
			return
		case im.bitpix == 16 && (im.zero == 0 || im.zero == 32768):
			im.low, im.high = im.zero-32768, im.zero+32767
			return
		}
	}
	lo, hi := math.Inf(1), math.Inf(-1)
	for i := range im.rect.Dx() * im.rect.Dy() * im.channels {
		if v, ok := im.sample(i); ok {
			lo, hi = min(lo, v), max(hi, v)
		}
	}
	if lo > hi || lo == 0 && hi == 0 || im.bitpix < 0 && lo >= 0 && hi <= 1 {
		lo, hi = 0, 1
	}
	if lo == hi {
		lo, hi = min(0, lo), max(0, hi)
	}
	im.low, im.high = lo, hi
}

func (im *Image) display(x, y, channel int) uint16 {
	v, ok := im.PhysicalAt(x, y, channel)
	if !ok {
		return 0
	}
	lo, hi := im.low, im.high
	if math.IsInf(hi-lo, 0) {
		lo, hi, v = lo/2, hi/2, v/2
	}
	return uint16(math.Round(min(1, max(0, (v-lo)/(hi-lo))) * 65535))
}

func (im *Image) At(x, y int) color.Color {
	if im.channels == 1 {
		return color.Gray16{Y: im.display(x, y, 0)}
	}
	if !image.Pt(x, y).In(im.rect) {
		return color.NRGBA64{}
	}
	return color.NRGBA64{R: im.display(x, y, 0), G: im.display(x, y, 1), B: im.display(x, y, 2), A: 65535}
}
