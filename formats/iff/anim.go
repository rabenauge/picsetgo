package iff

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

type animHeader struct {
	operation  uint8
	relTime    uint32
	interleave uint8
	bits       uint32
}

type animFrameData struct {
	header       *animHeader
	delta        []byte
	body         []byte
	bitmapHeader []byte
	camg         []byte
	lineChunks   scanlineChunks
	cmap         []byte
}

type animFramePlan struct {
	*animFrameData
	source int
}

func (d ANIMDecoder) Decode(data []byte) (*picsetgo.Image, error) {
	return d.DecodeLimited(data, picsetgo.DecodeLimits{})
}

func (d ANIMDecoder) DecodeLimited(data []byte, limits picsetgo.DecodeLimits) (*picsetgo.Image, error) {
	return d.decode(data, limits, -1)
}

func (d ANIMDecoder) Preview(_ context.Context, data []byte, o picsetgo.PreviewOptions) (*picsetgo.Image, error) {
	return d.decode(data, o.Limits(), 0)
}

func (d ANIMDecoder) decode(data []byte, limits picsetgo.DecodeLimits, target int) (*picsetgo.Image, error) {
	still := target == 0
	if !d.Match(data) {
		return nil, errors.New("not an IFF ANIM FORM")
	}
	forms, err := animILBMForms(data)
	if err != nil {
		return nil, err
	}
	if len(forms) == 0 {
		return nil, errors.New("IFF ANIM contains no ILBM frames")
	}

	base, err := parseBitmap(forms[0], true, true)
	if err != nil {
		return nil, fmt.Errorf("decode initial ANIM frame: %w", err)
	}
	if base.head.NPlanes > 8 {
		return nil, fmt.Errorf("unsupported ANIM bitplane count %d; ANIM supports up to 8 bitplanes", base.head.NPlanes)
	}
	pixels, err := imagelimit.PixelCount(int(base.head.W), int(base.head.H))
	if err != nil {
		return nil, err
	}
	if target >= 0 {
		forms = forms[:target+1]
	}
	base.limits, base.still = limits, still
	if err := limits.CheckBytes(int64(pixels) * 4 * int64(len(forms))); err != nil {
		return nil, err
	}
	frameBytes, err := imagelimit.Bytes(pixels, len(forms), 4)
	if err != nil {
		return nil, fmt.Errorf("ANIM decoded frames too large: %w", err)
	}

	firstInfo, err := parseANIMFrame(forms[0])
	if err != nil {
		return nil, fmt.Errorf("parse initial ANIM frame: %w", err)
	}
	body, rowBytes, rowStride, planes, err := prepareInitialANIMBody(base, firstInfo)
	if err != nil {
		return nil, fmt.Errorf("decode initial ANIM frame: %w", err)
	}
	// The first still also owns its scanline planes, HAM commands or masked indices.
	var stillBytes int64
	switch {
	case base.lineColors != nil:
		stillBytes = int64(rowStride) * int64(base.head.H)
		for _, chunk := range base.lineChunks {
			stillBytes += int64(len(chunk.Data))
		}
	case !still && (isHAM(base.camg) || hasAlpha(base)):
		stillBytes = int64(pixels)
	}
	if err := limits.CheckBytes(int64(frameBytes) + stillBytes); err != nil {
		return nil, fmt.Errorf("ANIM decoded frames and source bitmap exceed byte limit: %w", err)
	}
	// ANHD drives playback. Render the initial ILBM once with its native
	// still-image data before subsequent deltas can reuse its plane buffer.
	base.colorRanges, base.cycleChunks = nil, nil
	var first *picsetgo.Image
	if target <= 0 {
		first, err = renderPlanar(base, "ilbm", body, rowBytes, rowStride, planes)
		if err != nil {
			return nil, fmt.Errorf("render initial ANIM frame: %w", err)
		}

		if still {
			first.Format = d.Format()
			return first, nil
		}
	}
	var clock animDecodeClock
	var frames []picsetgo.AnimationFrame
	if target < 0 {
		delay, err := clock.advance(firstInfo.header)
		if err != nil {
			return nil, fmt.Errorf("initial ANIM frame: %w", err)
		}
		frames = make([]picsetgo.AnimationFrame, 0, len(forms))
		frames = append(frames, picsetgo.AnimationFrame{
			Image: first.Image,
			Delay: delay,
		})
	}
	plans, remainingUses, planErr := planANIMFrames(forms[1:])
	bodies := make([][]byte, len(plans)+1)
	bodies[0] = body[:rowStride*int(base.head.H)]
	var spare []byte
	display := *base
	masterPalette := base.cmap
	operation := uint8(0)
	if base.bitmapChunkID == "DLTA" {
		operation = firstInfo.header.operation
	}

	for i, plan := range plans {
		frameNumber := i + 1
		operation = plan.header.operation
		var frameBody []byte
		if operation == 0 {
			frameBody, err = unpackANIMKeyframe(&display, plan.animFrameData)
		} else {
			source := plan.source
			frameBody = bodies[source]
			remainingUses[source]--
			lastUse := remainingUses[source] == 0
			if lastUse {
				bodies[source] = nil
			}
			// Only an uncompressed initial BODY can still alias the caller's input.
			borrowed := source == 0 && base.bitmapChunkID != "DLTA" && base.head.Compression == 0
			if !lastUse || borrowed {
				if spare == nil {
					spare = make([]byte, len(frameBody))
				}
				copy(spare, frameBody)
				frameBody, spare = spare, nil
			}
			err = applyANIMDelta(frameBody, plan.animFrameData, rowBytes, rowStride, planes, int(base.head.H))
		}
		if err != nil {
			return nil, fmt.Errorf("decode ANIM frame %d: %w", frameNumber, err)
		}
		if len(plan.cmap) > 0 {
			masterPalette = paletteFromCMAP(plan.cmap)
		}
		if len(plan.lineChunks) > 0 {
			display.lineColors, err = plan.lineChunks.decode(int(display.head.H))
			if err != nil {
				return nil, fmt.Errorf("decode ANIM frame %d: %w", frameNumber, err)
			}
		}
		if plan.camg != nil {
			display.camg = binary.BigEndian.Uint32(plan.camg)
		}
		if target < 0 || frameNumber == target {
			frame, err := renderANIMFrame(&display, frameBody, rowBytes, rowStride, planes, masterPalette)
			if err != nil {
				return nil, fmt.Errorf("render ANIM frame %d: %w", frameNumber, err)
			}
			if frameNumber == target {
				return &picsetgo.Image{Image: frame, Format: d.Format(), Warnings: display.warnings}, nil
			}
			delay, err := clock.advance(plan.header)
			if err != nil {
				return nil, fmt.Errorf("ANIM frame %d: %w", frameNumber, err)
			}
			frames = append(frames, picsetgo.AnimationFrame{
				Image: frame,
				Delay: delay,
			})
		}
		if remainingUses[frameNumber] == 0 {
			spare = frameBody
		} else {
			bodies[frameNumber] = frameBody
		}
	}
	if planErr != nil {
		return nil, planErr
	}

	if first == nil {
		return nil, picsetgo.ErrEntryIndex
	}
	first.Warnings = display.warnings
	if isHAM(base.camg) {
		first.Hardware = retainHAMAnimation(first, forms, frames, int64(frameBytes)+stillBytes, base.head, firstInfo)
	}
	first.Format = d.Format()
	first.Frames = frames
	// Preserve the native 60 Hz clock for targets with finer timing than GIF.
	timing := make([]picsetgo.FrameTiming, len(frames))
	for i := range timing {
		h := firstInfo.header
		if i > 0 {
			h = plans[i-1].header
		}
		ticks := uint32(6)
		if h != nil && h.relTime != 0 {
			ticks = h.relTime
		}
		timing[i] = picsetgo.FrameTiming{Ticks: ticks, TimeBase: 60}
	}
	first.Meta["frameTiming"] = timing
	first.Meta["frameCount"] = len(frames)
	first.Meta["animationOperation"] = int(operation)
	return first, nil
}

func prepareInitialANIMBody(base *parsed, first *animFrameData) ([]byte, int, int, int, error) {
	if base.bitmapChunkID != "DLTA" {
		return preparePlanarBody(base)
	}
	if first.header == nil || (first.header.operation != 7 && first.header.operation != 8) {
		return nil, 0, 0, 0, errors.New("initial DLTA requires an ANIM-7 or ANIM-8 header")
	}
	layout, err := base.planarLayout()
	if err != nil {
		return nil, 0, 0, 0, err
	}
	body := make([]byte, layout.size)
	err = applyANIMDelta(body, first, layout.rowBytes, layout.stride, layout.planes, int(base.head.H))
	return body, layout.rowBytes, layout.stride, layout.planes, err
}

// A replacement BODY changes this frame's reference bitmap. The other
// interleaved reference remains available to later delta frames.
func unpackANIMKeyframe(key *parsed, frame *animFrameData) ([]byte, error) {
	key.body, key.bitmapChunkID = frame.body, "BODY"
	if h := frame.bitmapHeader; h != nil {
		if binary.BigEndian.Uint16(h) != key.head.W || binary.BigEndian.Uint16(h[2:]) != key.head.H ||
			h[8] != key.head.NPlanes || (h[9] == maskHasMask) != (key.head.Masking == maskHasMask) {
			return nil, errors.New("incompatible ANIM keyframe bitmap dimensions, depth or masking")
		}
		key.head.Masking, key.head.Compression = h[9], h[10]
		key.head.Transparent = binary.BigEndian.Uint16(h[12:])
	}
	body, _, stride, _, err := preparePlanarBody(key)
	if err != nil {
		return nil, err
	}
	body = body[:stride*int(key.head.H)]
	if key.head.Compression == 0 {
		body = bytes.Clone(body)
	}
	return body, nil
}

func applyANIMDelta(dst []byte, frame *animFrameData, rowBytes, rowStride, planes, height int) error {
	if frame.header.operation == 5 {
		return applyANIM5Delta(dst, frame.delta, frame.header, rowBytes, rowStride, planes, height)
	}
	return applyANIMWordDelta(dst, frame.delta, frame.header, rowBytes, rowStride, planes, height)
}

// Planning counts only references in the usable prefix, so decoding can still
// report an earlier malformed delta before a later malformed frame header.
func planANIMFrames(forms [][]byte) ([]animFramePlan, []int, error) {
	plans := make([]animFramePlan, 0, len(forms))
	uses := make([]int, len(forms)+1)
	for i, form := range forms {
		frameNumber := i + 1
		frame, err := parseANIMFrame(form)
		if err != nil {
			return plans, uses, fmt.Errorf("parse ANIM frame %d: %w", frameNumber, err)
		}
		if frame.header == nil {
			return plans, uses, fmt.Errorf("ANIM frame %d is missing ANHD", frameNumber)
		}
		switch frame.header.operation {
		case 0:
			if len(frame.body) == 0 {
				return plans, uses, fmt.Errorf("ANIM frame %d is missing BODY", frameNumber)
			}
			plans = append(plans, animFramePlan{animFrameData: frame, source: -1})
			continue
		case 5, 7, 8:
			if len(frame.delta) == 0 {
				return plans, uses, fmt.Errorf("ANIM frame %d is missing DLTA", frameNumber)
			}
		default:
			return plans, uses, fmt.Errorf("unsupported ANIM operation %d in frame %d", frame.header.operation, frameNumber)
		}
		interleave := int(frame.header.interleave)
		if interleave == 0 {
			interleave = 2
		}
		source := max(0, frameNumber-interleave)
		uses[source]++
		plans = append(plans, animFramePlan{animFrameData: frame, source: source})
	}
	return plans, uses, nil
}

func animILBMForms(data []byte) ([][]byte, error) {
	if !matchFormType(data, "ANIM") {
		return nil, errors.New("not an IFF ANIM FORM")
	}
	declared := uint64(binary.BigEndian.Uint32(data[4:8]))
	if declared < 4 {
		return nil, errors.New("invalid IFF ANIM FORM size")
	}
	end64 := declared + 8
	if end64 > uint64(len(data)) {
		return nil, errors.New("IFF ANIM FORM is truncated")
	}
	end := int(end64)
	forms := make([][]byte, 0)
	pos := 12
	for pos+8 <= end {
		size := uint64(binary.BigEndian.Uint32(data[pos+4 : pos+8]))
		chunkEnd64 := uint64(pos) + 8 + size
		if chunkEnd64 > uint64(end) {
			return nil, fmt.Errorf("ANIM chunk %q is truncated", string(data[pos:pos+4]))
		}
		chunkEnd := int(chunkEnd64)
		if string(data[pos:pos+4]) == "FORM" && size >= 4 && string(data[pos+8:pos+12]) == "ILBM" {
			if len(forms) == picsetgo.MaxCollectionEntries {
				return nil, picsetgo.ErrDecodeLimit
			}
			forms = append(forms, data[pos:chunkEnd])
		}
		pos = chunkEnd + int(size&1)
	}
	if pos < end {
		return nil, fmt.Errorf("incomplete ANIM chunk header: %d trailing bytes", end-pos)
	}
	return forms, nil
}

func parseANIMFrame(form []byte) (*animFrameData, error) {
	if !matchFormType(form, "ILBM") {
		return nil, errors.New("ANIM frame is not an ILBM FORM")
	}
	declared := uint64(binary.BigEndian.Uint32(form[4:8]))
	if declared < 4 {
		return nil, errors.New("invalid ANIM ILBM FORM size")
	}
	end64 := declared + 8
	if end64 > uint64(len(form)) {
		return nil, errors.New("ANIM ILBM frame is truncated")
	}
	out := &animFrameData{}
	end := int(end64)
	pos := 12
	for pos+8 <= end {
		id := string(form[pos : pos+4])
		size := uint64(binary.BigEndian.Uint32(form[pos+4 : pos+8]))
		payloadStart := pos + 8
		payloadEnd64 := uint64(payloadStart) + size
		if payloadEnd64 > uint64(end) {
			return nil, fmt.Errorf("ANIM frame chunk %q is truncated", id)
		}
		payloadEnd := int(payloadEnd64)
		chunk := form[payloadStart:payloadEnd]
		switch id {
		case "ANHD":
			if len(chunk) < 24 {
				return nil, errors.New("ANHD too short")
			}
			out.header = &animHeader{
				operation:  chunk[0],
				relTime:    binary.BigEndian.Uint32(chunk[14:18]),
				interleave: chunk[18],
				bits:       binary.BigEndian.Uint32(chunk[20:24]),
			}
		case "BMHD":
			if len(chunk) < 20 {
				return nil, errors.New("BMHD too short")
			}
			out.bitmapHeader = chunk
		case "CAMG":
			if len(chunk) >= 4 {
				out.camg = chunk
			}
		case "BODY":
			out.body = chunk
		case "DLTA":
			out.delta = chunk
		case "PCHG", "SHAM", "CTBL":
			if err := out.lineChunks.add(id, chunk); err != nil {
				return nil, err
			}
		case "CMAP":
			if len(chunk)%3 != 0 {
				return nil, errors.New("CMAP size is not divisible by 3")
			}
			out.cmap = chunk
		}
		pos = payloadEnd + int(size&1)
	}
	if pos < end {
		return nil, fmt.Errorf("incomplete ANIM frame chunk header: %d trailing bytes", end-pos)
	}
	return out, nil
}

func applyANIM5Delta(dst, delta []byte, header *animHeader, rowBytes, rowStride, planes, height int) error {
	const offsetTableBytes = 16 * 4
	if len(delta) < offsetTableBytes {
		return errors.New("ANIM-5 DLTA offset table is truncated")
	}
	// The ANIM specification assigns XOR to bit 1. Dan Silva's ANIM.brush
	// specification uses bit 2 for DPaint III's byte-vertical brush deltas.
	const xorFlags = 0x2 | 0x4
	xor := header.bits&xorFlags != 0
	writeByte := func(offset int, value byte) {
		if xor {
			dst[offset] ^= value
		} else {
			dst[offset] = value
		}
	}
	for plane := 0; plane < planes; plane++ {
		offset := int(binary.BigEndian.Uint32(delta[plane*4 : plane*4+4]))
		if offset == 0 {
			continue
		}
		if offset < offsetTableBytes || offset >= len(delta) {
			return fmt.Errorf("invalid ANIM-5 plane %d offset %d", plane, offset)
		}
		pos := offset
		for column := 0; column < rowBytes; column++ {
			if pos >= len(delta) {
				return fmt.Errorf("ANIM-5 plane %d column %d is truncated", plane, column)
			}
			opCount := int(delta[pos])
			pos++
			row := 0
			for op := 0; op < opCount; op++ {
				if pos >= len(delta) {
					return fmt.Errorf("ANIM-5 plane %d column %d operation is truncated", plane, column)
				}
				code := delta[pos]
				pos++
				switch {
				case code == 0:
					if pos+2 > len(delta) {
						return fmt.Errorf("ANIM-5 plane %d column %d run is truncated", plane, column)
					}
					count := int(delta[pos])
					value := delta[pos+1]
					pos += 2
					if row+count > height {
						return fmt.Errorf("ANIM-5 plane %d column %d run exceeds image height", plane, column)
					}
					for n := 0; n < count; n++ {
						writeByte((row+n)*rowStride+plane*rowBytes+column, value)
					}
					row += count
				case code&0x80 != 0:
					count := int(code & 0x7f)
					if pos+count > len(delta) {
						return fmt.Errorf("ANIM-5 plane %d column %d literal is truncated", plane, column)
					}
					if row+count > height {
						return fmt.Errorf("ANIM-5 plane %d column %d literal exceeds image height", plane, column)
					}
					for n := 0; n < count; n++ {
						writeByte((row+n)*rowStride+plane*rowBytes+column, delta[pos+n])
					}
					pos += count
					row += count
				default:
					row += int(code)
					if row > height {
						return fmt.Errorf("ANIM-5 plane %d column %d skip exceeds image height", plane, column)
					}
				}
			}
		}
	}
	return nil
}

func renderANIMFrame(base *parsed, body []byte, rowBytes, rowStride, planes int, palette color.Palette) (image.Image, error) {
	frame := *base
	frame.cmap = append(color.Palette(nil), palette...)
	frame.colorRanges = nil
	frame.cycleChunks = nil
	if frame.lineColors != nil {
		source, err := newScanlineBitmap(&frame, rowBytes, rowStride)
		if err != nil {
			return nil, err
		}
		source.body = body
		return source.snapshot(nil, 0), nil
	}
	decoded, err := renderPlanar(&frame, "anim", body, rowBytes, rowStride, planes)
	if err != nil {
		return nil, err
	}
	return decoded.Image, nil
}

// A 60 Hz tick is five thirds of a centisecond. Carry the rounding error
// between frames so every frame boundary is within half a centisecond.
type animDecodeClock struct{ remainingThirds int64 }

func (c *animDecodeClock) advance(header *animHeader) (int, error) {
	if header == nil || header.relTime == 0 {
		return 10, nil
	}
	thirds := int64(header.relTime)*5 + c.remainingThirds
	delay := (thirds + 1) / 3
	if delay > math.MaxInt {
		return 0, fmt.Errorf("frame delay of %d centiseconds exceeds int range", delay)
	}
	c.remainingThirds = thirds - delay*3
	return int(delay), nil
}

// CollectionEntries indexes the ANHD timing words. Decoding replays
// reference bitplanes up to the requested frame and renders only that frame.
func (d ANIMDecoder) CollectionEntries(data []byte) ([]picsetgo.CollectionEntry, error) {
	forms, err := animILBMForms(data)
	if err != nil {
		return nil, err
	}
	cfg, err := d.ImageConfig(data)
	if err != nil {
		return nil, err
	}
	var clock animDecodeClock
	out := make([]picsetgo.CollectionEntry, len(forms))
	for i, form := range forms {
		f, err := parseANIMFrame(form)
		if err != nil {
			return nil, err
		}
		delay, err := clock.advance(f.header)
		if err != nil {
			return nil, err
		}
		info := picsetgo.EntryInfo{Kind: picsetgo.EntryFrame, SourceIndex: i, Width: cfg.Width, Height: cfg.Height, Delay: delay}
		if f.header != nil && f.header.relTime > 0 {
			info.Ticks = f.header.relTime
			info.TimeBase = 60
		}
		out[i] = picsetgo.CollectionEntry{Info: info, Decode: func(l picsetgo.DecodeLimits) (*picsetgo.Image, error) { return d.decode(data, l, i) }}
	}
	return out, nil
}
