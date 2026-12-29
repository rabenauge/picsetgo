package picsetgo

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"image"
	"image/color"
	"io"
	"math"
)

type apngEncoder struct{}

func (apngEncoder) FormatInfo() ExportFormatInfo {
	return ExportFormatInfo{
		FormatInfo:        FormatInfo{Format: "apng", Description: "Animated PNG", Extensions: []string{".apng"}, MimeTypes: []string{"image/apng"}},
		SupportsAnimation: true, SupportsTransparency: true, SupportsPartialAlpha: true, MaxBitDepth: 16,
	}
}

// All frames share one IHDR. Force straight RGBA even when an individual
// frame happens to be opaque, paletted or grayscale.
type apngRaster struct {
	image.Image
	model color.Model
}

func (r apngRaster) Opaque() bool            { return false }
func (r apngRaster) ColorModel() color.Model { return r.model }
func (r apngRaster) At(x, y int) color.Color {
	c := r.Image.At(x, y)
	if r.model == color.NRGBA64Model {
		if v, ok := c.(color.NRGBA); ok {
			return expandPixel(v)
		}
	}
	return c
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
	model := color.NRGBAModel
	for i, f := range img.Frames {
		if pixelInfo(&Image{Image: f.Image}).SampleBits > 8 {
			model = color.NRGBA64Model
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
	be := binary.BigEndian
	var seq uint32
	var buf bytes.Buffer
	err = p.ForEach(func(i int, pixels image.Image) error {
		buf.Reset()
		if err := (pngEncoder{}).Encode(&buf, &Image{Image: apngRaster{pixels, model}}, options); err != nil {
			return err
		}
		data := buf.Bytes()
		if i == 0 {
			// Keep the PNG signature and IHDR. IDAT is the first displayed frame.
			if _, err := w.Write(data[:33]); err != nil {
				return err
			}
			control := be.AppendUint32(nil, uint32(len(p.Timing)))
			if err := pngChunk(w, "acTL", be.AppendUint32(control, p.Plays)); err != nil {
				return err
			}
		}
		var ctl [26]byte
		be.PutUint32(ctl[:], seq)
		seq++
		copy(ctl[4:12], data[16:24])
		be.PutUint16(ctl[20:], uint16(p.Timing[i].Ticks))
		be.PutUint16(ctl[22:], uint16(p.Timing[i].TimeBase))
		// Full-canvas SOURCE blending also replaces previously opaque pixels.
		if err := pngChunk(w, "fcTL", ctl[:]); err != nil {
			return err
		}
		for data = data[33:]; len(data) > 0; {
			n := int(be.Uint32(data))
			if string(data[4:8]) == "IDAT" {
				if i == 0 {
					if _, err := w.Write(data[:n+12]); err != nil {
						return err
					}
				} else {
					// Reuse the type bytes in the scratch buffer for the fdAT sequence.
					be.PutUint32(data[4:], seq)
					seq++
					if err := pngChunk(w, "fdAT", data[4:8+n]); err != nil {
						return err
					}
				}
			}
			data = data[n+12:]
		}
		return nil
	})
	if err != nil {
		return err
	}
	return pngChunk(w, "IEND", nil)
}

func pngChunk(w io.Writer, kind string, data []byte) error {
	var head [8]byte
	binary.BigEndian.PutUint32(head[:], uint32(len(data)))
	copy(head[4:], kind)
	sum := crc32.Update(crc32.ChecksumIEEE(head[4:]), crc32.IEEETable, data)
	if _, err := w.Write(head[:]); err != nil {
		return err
	}
	if len(data) > 0 {
		if _, err := w.Write(data); err != nil {
			return err
		}
	}
	binary.BigEndian.PutUint32(head[:], sum)
	_, err := w.Write(head[:4])
	return err
}
