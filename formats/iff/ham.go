package iff

import (
	"errors"
	"fmt"
	"image"
	"image/color"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

// The BODY stores a register selection or channel modification per pixel.
// Standalone bitmaps retain the commands for native export and cycle playback.
type hamRaster struct {
	commands []byte
	cmap     color.Palette // source CMAP in file order, including unused entries
}

func renderHAM(p *parsed, rowBytes, planes int, readRow bitmapRows, retainCommands bool) (image.Image, *hamRaster, []picsetgo.AnimationFrame, error) {
	if planes != 6 && planes != 8 {
		return nil, nil, nil, fmt.Errorf("unsupported HAM bitplane count %d; supports HAM6 and HAM8", planes)
	}
	dataBits := planes - 2
	count := 1 << dataBits
	registers := hamRegisters(p.cmap, count)
	bounds := image.Rect(0, 0, int(p.head.W), int(p.head.H))
	var source *hamRaster
	var active []colorRange
	var delays []int
	if retainCommands {
		active = activeColorRanges(p.colorRanges, count)
		if len(active) > 0 {
			delays = cycleFrameDelays(active)
		}
		pixels := int64(bounds.Dx()) * int64(bounds.Dy())
		// Include the retained CMAP, the command map, the still and the editable frames.
		frameBytes := 4*pixels + 24*int64(count)
		if err := p.limits.CheckBytes(pixels + 4*pixels*int64(1+len(delays))); err != nil {
			return nil, nil, nil, err
		}
		if 24*int64(len(p.cmap))+pixels+frameBytes*int64(1+len(delays)) > imagelimit.MaxBytes {
			return nil, nil, nil, errors.New("IFF HAM raster and frames exceed decoded byte limit")
		}
		source = &hamRaster{commands: make([]byte, int(pixels)), cmap: p.cmap}
	}
	base := image.NewNRGBA(bounds)
	for y := range bounds.Dy() {
		row, err := readRow(y)
		if err != nil {
			return nil, nil, nil, err
		}
		held := nrgbaAt(registers, 0)
		for x := range bounds.Dx() {
			code := pixelBits(row, 0, rowBytes, planes, x)
			if source != nil {
				source.commands[y*bounds.Dx()+x] = byte(code)
			}
			held = hamColor(registers, byte(code), dataBits, held)
			held.A = alphaForPixel(p, row, 0, planes*rowBytes, rowBytes, x, code)
			base.SetNRGBA(x, y, held)
		}
	}
	var frames []picsetgo.AnimationFrame
	if len(delays) > 0 {
		frames = source.cycleFrames(base, registers, dataBits, active, delays)
	}
	if !hasAlpha(p) {
		// With fully opaque pixels the bytes also represent the original RGBA model.
		return &image.RGBA{Pix: base.Pix, Stride: base.Stride, Rect: base.Rect}, source, frames, nil
	}
	return base, source, frames, nil
}

func (source *hamRaster) cycleFrames(base *image.NRGBA, baseRegisters color.Palette, dataBits int, active []colorRange, delays []int) []picsetgo.AnimationFrame {
	var frames []picsetgo.AnimationFrame
	t := 0
	for _, delay := range delays {
		frame := image.NewNRGBA(base.Rect)
		if t == 0 {
			copy(frame.Pix, base.Pix)
		} else {
			registers := cyclePaletteAt(baseRegisters, active, t)
			for y := range base.Rect.Dy() {
				held := nrgbaAt(registers, 0)
				for x := range base.Rect.Dx() {
					pos := y*base.Rect.Dx() + x
					held = hamColor(registers, source.commands[pos], dataBits, held)
					held.A = base.Pix[4*pos+3]
					frame.SetNRGBA(x, y, held)
				}
			}
		}
		frames = append(frames, picsetgo.AnimationFrame{Image: frame, Delay: delay})
		t += delay
	}
	return frames
}

func hamRegisters(cmap color.Palette, count int) color.Palette {
	if len(cmap) >= count {
		return cmap[:count]
	}
	registers := defaultPalette(count)
	copy(registers, cmap)
	return registers
}

func hamColor(registers color.Palette, code byte, dataBits int, held color.NRGBA) color.NRGBA {
	data := int(code) & ((1 << dataBits) - 1)
	switch int(code) >> dataBits {
	case 0:
		return nrgbaAt(registers, data)
	case 1:
		held.B = hamComponent(data, dataBits)
	case 2:
		held.R = hamComponent(data, dataBits)
	case 3:
		held.G = hamComponent(data, dataBits)
	}
	return held
}

// A transition either starts from the held color or loads a base register.
// After the last register load, each RGB component needs at most one command.
func hamTransition(dst *[4]byte, registers color.Palette, bits int, held, target color.NRGBA, limit int) int {
	if n := hamChannelChanges(dst[:], bits, held, target); n > 0 && n <= limit {
		return n
	}
	for i := range registers {
		if c := nrgbaAt(registers, i); c == target {
			dst[0] = byte(i)
			return 1
		}
	}
	if limit > 1 {
		for i := range registers {
			n := hamChannelChanges(dst[1:], bits, nrgbaAt(registers, i), target)
			if n > 0 && n < limit {
				dst[0] = byte(i)
				return n + 1
			}
		}
	}
	return 0
}

func hamChannelChanges(dst []byte, bits int, held, target color.NRGBA) int {
	before := [3]uint8{held.B, held.R, held.G}
	after := [3]uint8{target.B, target.R, target.G}
	maxValue := (1 << bits) - 1
	n := 0
	for i, value := range after {
		if value == before[i] {
			continue
		}
		code := (int(value)*maxValue + 127) / 255
		if hamComponent(code, bits) != value {
			return 0
		}
		dst[n] = byte((i+1)<<bits | code)
		n++
	}
	if n == 0 {
		// An exact component write can hold the current color for one pixel.
		for i, value := range after {
			code := (int(value)*maxValue + 127) / 255
			if hamComponent(code, bits) == value {
				dst[0] = byte((i+1)<<bits | code)
				return 1
			}
		}
	}
	return n
}
