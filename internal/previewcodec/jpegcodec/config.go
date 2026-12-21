// Package jpegcodec checks JPEG preview dimensions and memory limits before
// pixel decoding.
package jpegcodec

import (
	"encoding/binary"
	"errors"
	"image"
	stdjpeg "image/jpeg"
	"io"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

func JPEGConfig(r io.Reader) (image.Config, error) {
	if r == nil {
		return image.Config{}, errors.New("nil JPEG reader")
	}
	cfg, err := stdjpeg.DecodeConfig(io.LimitReader(r, imagelimit.MaxBytes))
	if err != nil {
		return image.Config{}, err
	}
	if err := imagelimit.Dimensions(cfg.Width, cfg.Height); err != nil {
		return cfg, err
	}
	// The decoder pads component planes to MCU boundaries. A progressive
	// scan can store 64 int32 coefficients per 8x8 block of a component.
	if _, err := imagelimit.Bytes((cfg.Width+31)&^31, (cfg.Height+31)&^31, 4); err != nil {
		return cfg, err
	}
	return cfg, nil
}

// PlaneBytes reports the backing storage of image/jpeg's padded pixel
// planes for a SOF payload. Nonstandard sampling uses full-sized chroma
// planes even when the stream carries fewer chroma blocks.
func PlaneBytes(frame []byte) (int64, error) {
	if len(frame) < 9 {
		return 0, errors.New("short JPEG frame")
	}
	w, h := int64(binary.BigEndian.Uint16(frame[3:])), int64(binary.BigEndian.Uint16(frame[1:]))
	components := int(frame[5])
	if len(frame) != 6+components*3 || (components != 1 && components != 3 && components != 4) {
		return 0, errors.New("invalid JPEG components")
	}
	if components == 1 {
		return ((w + 7) / 8) * ((h + 7) / 8) * 64, nil
	}
	var x, y [4]int64
	var mx, my int64
	for i := range components {
		hv := frame[7+3*i]
		x[i], y[i] = int64(hv>>4), int64(hv&15)
		if x[i] < 1 || x[i] > 4 || y[i] < 1 || y[i] > 4 {
			return 0, errors.New("invalid JPEG sampling factors")
		}
		mx, my = max(mx, x[i]), max(my, y[i])
	}
	blocks := mx * my
	if x[0] == mx && y[0] == my && x[1] == x[2] && y[1] == y[2] && mx%x[1] == 0 && my%y[1] == 0 && mx/x[1] != 3 && my/y[1] <= 2 {
		blocks += 2 * x[1] * y[1]
	} else {
		blocks *= 3
	}
	blocks += x[3] * y[3]
	return ((w + 8*mx - 1) / (8 * mx)) * ((h + 8*my - 1) / (8 * my)) * blocks * 64, nil
}
