// Package jxl implements the JPEG XL decoder used by PicSetGo.
// [ReadImageHeader] inspects codestream headers. [Limits] bounds the
// resources used during decoding.
package jxl

import (
	"errors"
	"fmt"
	"io"

	"github.com/rabenauge/picsetgo/internal/gojxl/bitio"
)

// ErrLimit reports that an image exceeds the caller's decoding budget.
var ErrLimit = errors.New("jxl: resource limit exceeded")

// Limits bound image and frame area, the major decoding buffers, and the number
// of frames processed. Each decoder has its own limits.
type Limits struct {
	MaxPixels uint64
	MaxBytes  uint64
	MaxFrames int
}

// ReadImageHeader reads the raw codestream header, stopping before the
// optional ICC profile and frame data. An incomplete prefix returns
// io.ErrUnexpectedEOF so callers can extend it incrementally.
func ReadImageHeader(data []byte) (*ImageHeader, error) {
	br := bitio.NewReader(data)
	h, err := readImageHeader(br)
	if br.Overflowed() {
		return nil, io.ErrUnexpectedEOF
	}
	return h, err
}

// ReadImageMetadata reads the image header and optional original ICC profile
// from a raw codestream prefix. It stops before the first frame.
func ReadImageMetadata(data []byte, maxICCBytes uint64) (*ImageHeader, []byte, error) {
	br := bitio.NewReader(data)
	h, err := readImageHeader(br)
	if br.Overflowed() {
		return nil, nil, io.ErrUnexpectedEOF
	}
	if err != nil {
		return nil, nil, err
	}
	if !h.Colour.WantICC {
		return h, nil, nil
	}
	profile, err := readICCProfile(br, maxICCBytes)
	if br.Overflowed() || errors.Is(err, bitio.ErrEOF) {
		return nil, nil, io.ErrUnexpectedEOF
	}
	if err != nil {
		return nil, nil, err
	}
	return h, profile, nil
}

func checkArea(width, height uint32, maxPixels uint64) error {
	if width == 0 || height == 0 {
		return invalid("zero-sized image or frame")
	}
	if uint64(width)*uint64(height) > maxPixels {
		return fmt.Errorf("%w: %dx%d dimensions exceed %d pixels", ErrLimit, width, height, maxPixels)
	}
	return nil
}

// CheckImage bounds the canvas and the output/plane storage knowable from the
// image header. Actual frame sizes are checked separately before decoding.
func (l Limits) CheckImage(h *ImageHeader) error {
	if err := checkArea(h.Size.Width, h.Size.Height, l.MaxPixels); err != nil {
		return err
	}
	area := uint64(h.Size.Width) * uint64(h.Size.Height)
	// One float32 plane per color/extra channel and the largest Go output.
	planes := uint64(3 + len(h.ExtraChannels))
	if area > l.MaxBytes/(4*planes+8) {
		return fmt.Errorf("%w: canvas and output buffers", ErrLimit)
	}
	return nil
}

func (d *Decoder) checkFrame(f *FrameHeader) error {
	if err := checkArea(f.Width, f.Height, d.limits.MaxPixels); err != nil {
		return err
	}
	w, h := uint64(f.XSize), uint64(f.YSize)
	if f.Encoding == EncVarDCT {
		// Coefficient planes round to block boundaries.
		w, h = (w+31)&^31, (h+31)&^31
	}
	area := max(uint64(f.Width)*uint64(f.Height), w*h)
	canvas := uint64(d.Header.Size.Width) * uint64(d.Header.Size.Height)
	planes := uint64(3 + len(d.Header.ExtraChannels))
	// Reserve space for coefficients, reconstructed planes and filter scratch.
	// This is a conservative bound on the major pixel buffers, not Go heap use.
	frameBytes := area * 12 * planes
	if f.Flags&FlagNoise != 0 {
		frameBytes += 12 * area
	}
	var outputBytes uint64
	if f.Type != FrameLF {
		outputBytes = 8*canvas + 12*uint64(d.Header.Size.Width)
		if !f.isFullReplace(d.Header) {
			outputBytes += 4 * canvas * planes
		}
		if !f.IsLast {
			// A reference and a displayed frame can coexist with the canvas.
			outputBytes += 8 * max(canvas, area) * planes
		} else if hasSpot(d.Header) {
			outputBytes += 4 * canvas * planes
		}
	}
	retained := d.retainedPlaneBytes()
	used := d.encodedBytes + retained + frameBytes + outputBytes
	if used > d.limits.MaxBytes {
		return fmt.Errorf("%w: frame, references and output buffers require %d bytes (budget %d, retained planes %d)", ErrLimit, used, d.limits.MaxBytes, retained)
	}
	d.featureBytes = d.limits.MaxBytes - used
	return nil
}

func (d *Decoder) retainedPlaneBytes() uint64 {
	seen := make(map[*Plane]bool)
	var size uint64
	count := func(p *Plane) {
		if p != nil && !seen[p] {
			seen[p] = true
			size += uint64(cap(p.Pix)) * 4
		}
	}
	countFrame := func(r *refFrame) {
		if r == nil {
			return
		}
		for _, p := range r.color {
			count(p)
		}
		for _, p := range r.ec {
			count(p)
		}
	}
	countFrame(d.canvas)
	for _, r := range d.refs {
		countFrame(r)
	}
	for _, r := range d.lf {
		countFrame(r)
	}
	return size
}
