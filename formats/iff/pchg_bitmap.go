package iff

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"io"

	"github.com/rabenauge/picsetgo"
	planar "github.com/rabenauge/picsetgo/formats/amigaplanar"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/nativeexport"
)

// A single pixel index can have a different color on every line. Retain the
// original plane rows, including mask bits, to reproduce this display on save.
type scanlineBitmap struct {
	display                     parsed
	body                        []byte
	rowBytes, stride, registers int
}

func (*scanlineBitmap) SystemName() string     { return "Amiga" }
func (*scanlineBitmap) Fields() map[string]any { return nil }
func (s *scanlineBitmap) StillMetadata() picsetgo.Metadata {
	still := *s
	still.display.cycleChunks = nil
	return &still
}

func renderScanlineBitmap(p *parsed, inputRowBytes int, readRow bitmapRows) (image.Image, *scanlineBitmap, []picsetgo.AnimationFrame, error) {
	layout, err := p.planarLayout()
	if err != nil {
		return nil, nil, nil, err
	}
	source, err := newScanlineBitmap(p, layout.rowBytes, layout.stride)
	if err != nil {
		return nil, nil, nil, err
	}
	active := activeColorRanges(p.colorRanges, source.registers)
	var delays []int
	if len(active) > 0 {
		delays = cycleFrameDelays(active)
	}
	w, h := int(p.head.W), int(p.head.H)
	retained := int64(layout.size) + 4*int64(w)*int64(h)*int64(1+len(delays))
	if err := p.limits.CheckBytes(retained); err != nil {
		return nil, nil, nil, err
	}
	for _, chunk := range p.lineChunks {
		retained += int64(len(chunk.Data))
	}
	if retained > imagelimit.MaxBytes {
		return nil, nil, nil, errors.New("IFF scanline palette frames exceed decoded byte limit")
	}
	for _, chunk := range p.lineChunks {
		source.display.lineChunks = append(source.display.lineChunks, planar.Chunk{ID: chunk.ID, Data: bytes.Clone(chunk.Data)})
	}
	source.body = make([]byte, layout.size)
	for _, chunk := range p.cycleChunks {
		source.display.cycleChunks = append(source.display.cycleChunks, planar.Chunk{ID: chunk.ID, Data: bytes.Clone(chunk.Data)})
	}
	for y := range h {
		row, err := readRow(y)
		if err != nil {
			return nil, nil, nil, err
		}
		dst := source.body[y*layout.stride:][:layout.stride]
		if inputRowBytes == layout.rowBytes {
			copy(dst, row)
			continue
		}
		// Some ByteRun1 writers omit the word-alignment byte of each plane row.
		for plane := range layout.planes + layout.maskPlanes {
			copy(dst[plane*layout.rowBytes:], row[plane*inputRowBytes:][:inputRowBytes])
		}
	}
	base := source.snapshot(active, 0)
	var frames []picsetgo.AnimationFrame
	t := 0
	for _, delay := range delays {
		frames = append(frames, picsetgo.AnimationFrame{Image: source.snapshot(active, t), Delay: delay})
		t += delay
	}
	return base, source, frames, nil
}

func newScanlineBitmap(p *parsed, rowBytes, stride int) (*scanlineBitmap, error) {
	planes := int(p.head.NPlanes)
	count := 1 << planes
	switch {
	case isHAM(p.camg):
		if planes != 6 && planes != 8 {
			return nil, fmt.Errorf("unsupported HAM bitplane count %d", planes)
		}
		count >>= 2
	case p.extraHalfBrite():
		count = 32
	}
	return &scanlineBitmap{
		display:  parsed{head: p.head, camg: p.camg, cmap: p.cmap, lineColors: p.lineColors},
		rowBytes: rowBytes, stride: stride, registers: count,
	}, nil
}

func (s *scanlineBitmap) snapshot(active []colorRange, t int) *image.NRGBA {
	h := s.display.head
	out := image.NewNRGBA(image.Rect(0, 0, int(h.W), int(h.H)))
	s.pixels(active, t, out.SetNRGBA)
	return out
}

func (s *scanlineBitmap) scanlinePalettes(active []colorRange, t int, visit func(int, color.Palette) bool) {
	p := &s.display
	// CMAP initializes the display registers at the start of each refresh.
	// Copper writes then override individual registers from their scanline on.
	registers := cyclePaletteAt(hamRegisters(p.cmap, s.registers), active, t)
	lines := p.lineColors.Lines
	lineStep := 1
	if p.lineColors.SlicedHAM && p.camg&camgInterlace != 0 {
		lineStep = 2
	}
	for y := range int(p.head.H) {
		for len(lines) > 0 && lines[0].Line*lineStep <= y {
			for _, change := range lines[0].Changes {
				if int(change.Register) < len(registers) {
					registers[change.Register] = change.Color
				}
			}
			lines = lines[1:]
		}
		if !visit(y, registers) {
			return
		}
	}
}

func scanlineColor(registers color.Palette, planes, code int, ham, ehb bool, held color.NRGBA) color.NRGBA {
	switch {
	case ham:
		return hamColor(registers, byte(code), planes-2, held)
	case ehb && code >= 32:
		c := nrgbaAt(registers, code-32)
		c.R >>= 1
		c.G >>= 1
		c.B >>= 1
		return c
	default:
		return nrgbaAt(registers, code)
	}
}

func (s *scanlineBitmap) pixels(active []colorRange, t int, visit func(int, int, color.NRGBA)) {
	p := &s.display
	planes := int(p.head.NPlanes)
	ham, ehb := isHAM(p.camg), p.extraHalfBrite()
	s.scanlinePalettes(active, t, func(y int, registers color.Palette) bool {
		row := s.body[y*s.stride:][:s.stride]
		held := nrgbaAt(registers, 0)
		for x := range int(p.head.W) {
			code := pixelBits(row, 0, s.rowBytes, planes, x)
			held = scanlineColor(registers, planes, code, ham, ehb, held)
			c := held
			if alphaForPixel(p, row, 0, planes*s.rowBytes, s.rowBytes, x, code) == 0 {
				c.A = 0
			}
			visit(x, y, c)
		}
		return true
	})
}

// Remap edited pixels against the registers active on that line. Keeping the
// original commands where possible also preserves duplicate register choices.
func (s *scanlineBitmap) editedBody(img image.Image) ([]byte, error) {
	p := &s.display
	b := img.Bounds()
	planes := int(p.head.NPlanes)
	ham, ehb := isHAM(p.camg), p.extraHalfBrite()
	body := s.body
	copied := false
	var mismatch error
	s.scanlinePalettes(nil, 0, func(y int, registers color.Palette) bool {
		row := s.body[y*s.stride:][:s.stride]
		held := nrgbaAt(registers, 0)
		for x := range b.Dx() {
			edited := img.At(b.Min.X+x, b.Min.Y+y)
			want, exact := edited.(color.NRGBA)
			if !exact {
				src := color.NRGBA64Model.Convert(edited).(color.NRGBA64)
				if src.R%257 != 0 || src.G%257 != 0 || src.B%257 != 0 || src.A%257 != 0 {
					mismatch = nativeexport.Invalid("color-precision", "scanline palettes require exact 8-bit RGBA", x, y, 1, 1)
					return false
				}
				want = color.NRGBA{R: byte(src.R >> 8), G: byte(src.G >> 8), B: byte(src.B >> 8), A: byte(src.A >> 8)}
			}
			original := pixelBits(row, 0, s.rowBytes, planes, x)
			pixel := func(code int) (unmasked, displayed color.NRGBA) {
				unmasked = scanlineColor(registers, planes, code, ham, ehb, held)
				displayed = unmasked
				if alphaForPixel(p, row, 0, planes*s.rowBytes, s.rowBytes, x, code) == 0 {
					displayed.A = 0
				}
				return
			}
			next, displayed := pixel(original)
			if displayed == want {
				held = next
				continue
			}
			replacement := 0
			for ; replacement < 1<<planes; replacement++ {
				next, displayed = pixel(replacement)
				if displayed == want {
					break
				}
			}
			if replacement == 1<<planes {
				mismatch = nativeexport.Invalid("palette-change", "edited pixel cannot be represented exactly with the source scanline palette", x, y, 1, 1)
				return false
			}
			if !copied {
				body = bytes.Clone(s.body)
				copied = true
			}
			bit := byte(0x80 >> (x % 8))
			for plane := range planes {
				at := y*s.stride + plane*s.rowBytes + x/8
				body[at] &^= bit
				if replacement&(1<<plane) != 0 {
					body[at] |= bit
				}
			}
			held = next
		}
		return true
	})
	return body, mismatch
}

func (s *scanlineBitmap) encode(w io.Writer, img image.Image, opts picsetgo.ILBMEncodeOptions, meta bitmapExportMetadata) error {
	if opts.ModeID != "" || opts.Interlaced || opts.Planes != 0 || opts.Palette != nil || opts.Hardware != "" || opts.VideoStandard != "" {
		return nativeexport.InvalidOptions("retaining scanline palettes requires the original display profile")
	}
	if opts.Compression != "" && opts.Compression != "none" && opts.Compression != "byterun1" {
		return nativeexport.InvalidOptions("ILBM compression must be none or byterun1")
	}
	h := s.display.head
	b := img.Bounds()
	if b.Dx() != int(h.W) || b.Dy() != int(h.H) {
		return nativeexport.InvalidOptions("scanline palette source dimensions differ from the image")
	}
	body, err := s.editedBody(img)
	if err != nil {
		return err
	}
	h.Compression = 0
	if opts.Compression == "byterun1" {
		h.Compression = 1
	}
	h.XAspect, h.YAspect = meta.aspect(h.XAspect, h.YAspect)
	header, err := binary.Append(nil, binary.BigEndian, h)
	if err != nil {
		return err
	}
	cmap := make([]byte, 3*len(s.display.cmap))
	for i := range s.display.cmap {
		c := nrgbaAt(s.display.cmap, i)
		cmap[3*i], cmap[3*i+1], cmap[3*i+2] = c.R, c.G, c.B
	}
	chunks := append([]planar.Chunk(nil), s.display.lineChunks...)
	chunks = append(chunks, s.display.cycleChunks...)
	chunks = append(chunks, meta.chunks...)
	return writeBitmap(w, header, cmap, binary.BigEndian.AppendUint32(nil, s.display.camg), func(visit func([]byte) error) error {
		var packed []byte
		for pos := 0; pos < len(body); pos += s.rowBytes {
			row := body[pos:][:s.rowBytes]
			if h.Compression != 0 {
				packed = appendByteRunRow(packed[:0], row)
				row = packed
			}
			if err := visit(row); err != nil {
				return err
			}
		}
		return nil
	}, chunks...)
}
