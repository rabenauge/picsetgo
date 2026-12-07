package iff

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"image"
	"io"
	"iter"

	"github.com/rabenauge/picsetgo"
	planar "github.com/rabenauge/picsetgo/formats/amigaplanar"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/nativeexport"
)

// The visible RGB cannot uniquely identify the HAM commands. Keep the encoded
// ILBM frames, including delta references and per-frame palette changes.
type hamAnimation struct {
	picsetgo.Metadata
	frames           []hamAnimationFrame
	bounds           image.Rectangle
	xAspect, yAspect byte
	wrappedFirst     bool
	firstHeader      bool
}

type hamAnimationFrame struct {
	form          []byte
	pixels        [sha256.Size]byte
	straightAlpha bool
	delay         int
}

func (s *hamAnimation) StillMetadata() picsetgo.Metadata { return s.Metadata }

func retainHAMAnimation(img *picsetgo.Image, forms [][]byte, frames []picsetgo.AnimationFrame, retained int64, head bmhd, first *animFrameData) picsetgo.Metadata {
	retained += int64(len(forms)) * 80
	for _, form := range forms {
		retained += int64(len(form))
	}
	// Keep the existing decode budget even for large, poorly compressed inputs.
	if retained > imagelimit.MaxBytes {
		img.Warnings = append(img.Warnings, "HAM animation decoded without native animation export data to stay within the decoded byte limit")
		return img.Hardware
	}
	s := &hamAnimation{
		Metadata:     img.Hardware,
		bounds:       img.Bounds(),
		wrappedFirst: first.bitmapHeader == nil,
		firstHeader:  first.header != nil,
		xAspect:      head.XAspect, yAspect: head.YAspect,
		frames: make([]hamAnimationFrame, len(forms)),
	}
	for i, f := range frames {
		pix, straight := hamPixelBytes(f.Image, s.bounds)
		if pix == nil {
			return img.Hardware
		}
		s.frames[i] = hamAnimationFrame{form: bytes.Clone(forms[i]), pixels: sha256.Sum256(pix), straightAlpha: straight, delay: f.Delay}
	}
	return s
}

// HAM decoding produces tightly packed RGBA or NRGBA. Check the layout as
// well as the pixels because callers can replace or edit either after decode.
func hamPixelBytes(src image.Image, bounds image.Rectangle) ([]byte, bool) {
	var pix []byte
	var stride int
	var straight bool
	switch p := src.(type) {
	case *image.RGBA:
		if p == nil {
			return nil, false
		}
		pix, stride = p.Pix, p.Stride
	case *image.NRGBA:
		if p == nil {
			return nil, false
		}
		pix, stride, straight = p.Pix, p.Stride, true
	default:
		return nil, false
	}
	if src.Bounds() != bounds || stride != 4*bounds.Dx() || len(pix) != stride*bounds.Dy() {
		return nil, false
	}
	return pix, straight
}

func (s *hamAnimation) matches(img *picsetgo.Image) bool {
	if img.Bounds() != s.bounds || len(img.Frames) != len(s.frames) {
		return false
	}
	for i, f := range img.Frames {
		pix, straight := hamPixelBytes(f.Image, s.bounds)
		if pix == nil || straight != s.frames[i].straightAlpha || sha256.Sum256(pix) != s.frames[i].pixels {
			return false
		}
	}
	return true
}

// These FORMs have already passed the ANIM and bitmap parsers. In the
// one supported wrapper layout, the outer ANHD controls the nested bitmap.
func hamFrameChunks(form []byte, wrapped bool) iter.Seq[planar.Chunk] {
	return func(yield func(planar.Chunk) bool) {
		for rest := form[12:]; len(rest) >= 8; {
			size := int(binary.BigEndian.Uint32(rest[4:8]))
			end := 8 + size
			packet := rest[:end]
			id := string(packet[:4])
			rest = rest[min(len(rest), end+size%2):]
			if wrapped && id == "FORM" && matchFormType(packet, "ILBM") {
				for chunk := range hamFrameChunks(packet, false) {
					if chunk.ID != "ANHD" && !yield(chunk) {
						return
					}
				}
			} else if !wrapped || id == "ANHD" {
				if !yield(planar.Chunk{ID: id, Data: packet[8:]}) {
					return
				}
			}
		}
	}
}

func (s *hamAnimation) encode(w io.Writer, frames []picsetgo.AnimationFrame, meta bitmapExportMetadata) error {
	retime := false
	for i, f := range frames {
		if f.Delay != s.frames[i].delay {
			retime = true
			break
		}
	}
	changeAspect := meta.hasAspect && (meta.xAspect != s.xAspect || meta.yAspect != s.yAspect)
	total := 12
	payloads := make([][]byte, len(frames))
	var clock animExportClock
	for i, source := range s.frames {
		var err error
		total, err = imagelimit.Add(total, 12) // nested FORM header and ILBM type
		if err != nil {
			return err
		}
		if i > 0 && !retime && !changeAspect && len(source.form)%2 == 0 {
			payloads[i] = source.form[12:]
			total, err = imagelimit.Add(total, len(payloads[i]))
			if err != nil {
				return err
			}
			continue
		}
		var absolute, relative uint32
		if retime {
			absolute = clock.ticks
			relative, err = clock.advance(frames[i].Delay)
			if err != nil {
				return fmt.Errorf("ANIM frame %d: %w", i, err)
			}
		}
		var buf bytes.Buffer
		emit := func(id string, data []byte) error {
			var err error
			total, err = imagelimit.Add(total, 8, len(data), len(data)%2)
			if err != nil {
				return err
			}
			return writeExportChunk(&buf, id, data)
		}
		// Only the initial frame may lack ANHD. A newly assigned duration
		// requires an explicit header before its bitmap.
		if retime && i == 0 && !s.firstHeader {
			h := make([]byte, 40)
			binary.BigEndian.PutUint16(h[2:], uint16(s.bounds.Dx()))
			binary.BigEndian.PutUint16(h[4:], uint16(s.bounds.Dy()))
			binary.BigEndian.PutUint32(h[14:], relative)
			if err := emit("ANHD", h); err != nil {
				return err
			}
		}
		for chunk := range hamFrameChunks(source.form, i == 0 && s.wrappedFirst) {
			id, data := chunk.ID, chunk.Data
			switch id {
			case "ANHD":
				if retime {
					data = bytes.Clone(data)
					binary.BigEndian.PutUint32(data[10:], absolute)
					binary.BigEndian.PutUint32(data[14:], relative)
				}
			case "BMHD":
				if changeAspect {
					data = bytes.Clone(data)
					data[14], data[15] = meta.xAspect, meta.yAspect
				}
			case "ANNO", "GRAB", "NAME", "AUTH", "(c) ":
				if i == 0 {
					continue
				}
			case "BODY", "DLTA":
				for _, c := range meta.chunks {
					if err := emit(c.ID, c.Data); err != nil {
						return err
					}
				}
				meta.chunks = nil
			}
			if err := emit(id, data); err != nil {
				return err
			}
		}
		payloads[i] = buf.Bytes()
	}
	if err := writeANIMFormHeader(w, "ANIM", total-8); err != nil {
		return err
	}
	for _, payload := range payloads {
		if err := writeANIMFormHeader(w, "ILBM", 4+len(payload)); err != nil {
			return err
		}
		if err := nativeexport.Write(w, payload); err != nil {
			return err
		}
	}
	return nil
}
