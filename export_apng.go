package picsetgo

import (
	"encoding/binary"
	"fmt"
	"image"
	"io"
	"math"

	"github.com/rabenauge/picsetgo/internal/framearea"
)

type apngEncoder struct{}

func (apngEncoder) FormatInfo() ExportFormatInfo {
	return ExportFormatInfo{
		FormatInfo:        FormatInfo{Format: "apng", Description: "Animated PNG", Extensions: []string{".apng"}, MimeTypes: []string{"image/apng"}},
		SupportsAnimation: true, SupportsTransparency: true, SupportsPartialAlpha: true, MaxBitDepth: 16,
	}
}

func (apngEncoder) Encode(w io.Writer, img *Image, options any) error {
	if len(img.Frames) == 0 {
		return (pngEncoder{}).Encode(w, img, options)
	}
	p, err := img.Playback()
	if err != nil {
		return err
	}
	if p.Plays > math.MaxInt32 {
		return fmt.Errorf("APNG play count exceeds %d", math.MaxInt32)
	}
	bpp := 4
	for i, f := range img.Frames {
		if pixelInfo(&Image{Image: f.Image}).SampleBits > 8 {
			bpp = 8
		}
		t := p.Timing[i]
		a, b := t.Ticks, t.TimeBase
		for b != 0 {
			a, b = b, a%b
		}
		t.Ticks /= a
		t.TimeBase /= a
		if t.Ticks > math.MaxUint16 || t.TimeBase > math.MaxUint16 {
			return fmt.Errorf("frame %d duration cannot be represented in APNG", i)
		}
		p.Timing[i] = t
	}
	level, err := pngCompression(options)
	if err != nil {
		return err
	}
	var stream pngStream
	if err := stream.start(w, p.Size, bpp, level); err != nil {
		return err
	}
	be := binary.BigEndian
	var control [8]byte
	be.PutUint32(control[:], uint32(len(p.Timing)))
	be.PutUint32(control[4:], p.Plays)
	if err := stream.chunk("acTL", nil, control[:]); err != nil {
		return err
	}

	areas := framearea.Tracker{Reused: img.Format == "gif"}
	err = p.ForEach(func(i int, pixels image.Image) error {
		r := areas.Next(pixels)
		if r.Empty() {
			// Preserve duplicate frames and their exact durations.
			r = image.Rect(0, 0, 1, 1)
		}
		var ctl [26]byte
		stream.sequence(ctl[:])
		be.PutUint32(ctl[4:], uint32(r.Dx()))
		be.PutUint32(ctl[8:], uint32(r.Dy()))
		be.PutUint32(ctl[12:], uint32(r.Min.X))
		be.PutUint32(ctl[16:], uint32(r.Min.Y))
		be.PutUint16(ctl[20:], uint16(p.Timing[i].Ticks))
		be.PutUint16(ctl[22:], uint16(p.Timing[i].TimeBase))
		// NONE disposal keeps the canvas. SOURCE replaces even transparent pixels.
		if err := stream.chunk("fcTL", nil, ctl[:]); err != nil {
			return err
		}
		return stream.frame(pixels, r.Add(pixels.Bounds().Min))
	})
	if err != nil {
		return err
	}
	return stream.chunk("IEND", nil, nil)
}
