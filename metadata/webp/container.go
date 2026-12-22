package webp

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"github.com/rabenauge/picsetgo/metadata"
	"math"
)

// Bound the index as well as the input bytes. A RIFF chunk can be eight bytes.
const maxChunks = 1 << 17

type chunk struct {
	kind string
	raw  []byte // Includes the original header and padding.
	data []byte
}

type container struct {
	animation     []byte
	frames        [][]byte
	vp8, vp8l     bool
	width, height int
	alpha         bool
	chunks        []chunk
	trailer       []byte
	chunkCount    int // Includes ANMF children, which stay inside their original chunk.
}

func parseContainer(ctx context.Context, data []byte) (*container, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(data) < 12 || string(data[:4]) != "RIFF" || string(data[8:12]) != "WEBP" {
		return nil, errors.New("webp: invalid RIFF WEBP header")
	}
	size := int64(binary.LittleEndian.Uint32(data[4:8]))
	if size < 4 || size%2 != 0 || size > 1<<32-10 || size+8 > int64(len(data)) {
		return nil, errors.New("webp: invalid RIFF size")
	}
	doc := &container{trailer: data[size+8:]}
	var still frameImage
	var flags, metadataFlags byte
	var extended, anim, frames bool
	for remaining := data[12 : size+8]; len(remaining) != 0; {
		ch, err := doc.readChunk(ctx, remaining)
		if err != nil {
			return nil, err
		}
		switch ch.kind {
		case "VP8X":
			if extended || still.width != 0 || len(ch.data) < 10 {
				return nil, errors.New("webp: misplaced or incomplete VP8X")
			}
			extended, flags = true, ch.data[0]
			doc.alpha = flags&0x10 != 0
			doc.width = 1 + little24(ch.data[4:])
			doc.height = 1 + little24(ch.data[7:])
			if int64(doc.width)*int64(doc.height) > math.MaxUint32 {
				return nil, errors.New("webp: canvas area exceeds WebP limit")
			}
		case "ICCP":
			if !extended || anim || still.alphaData != nil || still.width != 0 {
				return nil, errors.New("webp: misplaced ICCP")
			}
			metadataFlags |= 0x20
		case "EXIF":
			metadataFlags |= 8
		case "XMP ":
			metadataFlags |= 4
		case "ANIM":
			// A reader must ignore ANIM if the animation flag is clear.
			if !extended {
				return nil, errors.New("webp: ANIM before VP8X")
			}
			if flags&2 != 0 {
				if anim || len(ch.data) != 6 {
					return nil, errors.New("webp: repeated or invalid ANIM")
				}
				anim = true
				doc.animation = ch.data
			}
		case "ANMF":
			if !anim {
				return nil, errors.New("webp: ANMF without preceding animation control")
			}
			if err := doc.readFrame(ctx, ch.data); err != nil {
				return nil, err
			}
			frames = true
			doc.frames = append(doc.frames, ch.data[:16])
		case "ALPH", "VP8 ", "VP8L":
			if flags&2 != 0 || (ch.kind == "ALPH" && !doc.alpha) {
				return nil, fmt.Errorf("webp: unexpected top-level %q", ch.kind)
			}
			if ch.kind == "VP8 " && doc.alpha && still.alphaData == nil {
				return nil, errors.New("webp: lossy still image lacks its declared alpha channel")
			}
			if err := still.read(ch); err != nil {
				return nil, err
			}
		}

		doc.chunks = append(doc.chunks, ch)
		remaining = remaining[len(ch.raw):]
	}
	if flags&0x2c != metadataFlags {
		return nil, errors.New("webp: metadata chunks disagree with VP8X flags")
	}
	switch {
	case flags&2 != 0:
		if !frames {
			return nil, errors.New("webp: missing animation frames")
		}
	case still.width == 0:
		return nil, errors.New("webp: missing image bitstream")
	case !extended:
		doc.width, doc.height, doc.alpha = still.width, still.height, still.losslessAlpha
	case still.width != doc.width || still.height != doc.height:
		return nil, errors.New("webp: image dimensions disagree with canvas")
	}
	return doc, nil
}

func (doc *container) readChunk(ctx context.Context, b []byte) (chunk, error) {
	if err := ctx.Err(); err != nil {
		return chunk{}, err
	}
	doc.chunkCount++
	if doc.chunkCount > maxChunks || len(b) < 8 {
		return chunk{}, errors.New("webp: chunk count limit or incomplete header")
	}
	size := int64(binary.LittleEndian.Uint32(b[4:8]))
	end := 8 + size + size%2
	if end > int64(len(b)) {
		return chunk{}, fmt.Errorf("webp: truncated %q chunk or padding", b[:4])
	}
	if size%2 != 0 && b[end-1] != 0 {
		return chunk{}, fmt.Errorf("webp: nonzero %q padding", b[:4])
	}
	switch string(b[:4]) {
	case "VP8 ":
		doc.vp8 = true
	case "VP8L":
		doc.vp8l = true
	}
	return chunk{kind: string(b[:4]), raw: b[:end:end], data: b[8 : 8+size : 8+size]}, nil
}

func (doc *container) readFrame(ctx context.Context, data []byte) error {
	if len(data) < 16 {
		return errors.New("webp: truncated ANMF header")
	}
	x, y := 2*little24(data), 2*little24(data[3:])
	w, h := 1+little24(data[6:]), 1+little24(data[9:])
	if x+w > doc.width || y+h > doc.height {
		return errors.New("webp: frame outside canvas")
	}
	var frame frameImage
	for remaining := data[16:]; len(remaining) != 0; {
		ch, err := doc.readChunk(ctx, remaining)
		if err != nil {
			return err
		}
		switch ch.kind {
		case "ALPH", "VP8 ", "VP8L":
			if ch.kind == "ALPH" && !doc.alpha {
				return errors.New("webp: missing alpha flag for frame")
			}
			if err := frame.read(ch); err != nil {
				return err
			}
		case "VP8X", "ANIM", "ANMF", "ICCP", "EXIF", "XMP ":
			return fmt.Errorf("webp: unexpected %q inside ANMF", ch.kind)
		}
		remaining = remaining[len(ch.raw):]
	}
	if frame.width != w || frame.height != h {
		return errors.New("webp: missing frame image or dimensions disagree with ANMF")
	}
	return nil
}

// A still image and the image inside an ANMF share the same subchunk layout.
type frameImage struct {
	width, height int
	alphaData     []byte
	losslessAlpha bool
}

func (f *frameImage) read(ch chunk) error {
	if f.width != 0 {
		return fmt.Errorf("webp: unexpected %q after image bitstream", ch.kind)
	}
	p := ch.data
	switch ch.kind {
	case "ALPH":
		if f.alphaData != nil || len(p) < 2 || p[0]&3 > 1 {
			return errors.New("webp: repeated or invalid ALPH")
		}
		f.alphaData = p
	case "VP8 ":
		if len(p) < 10 || p[0]&1 != 0 || p[0]&0x0e > 6 || p[0]&0x10 == 0 || string(p[3:6]) != "\x9d\x01\x2a" {
			return errors.New("webp: invalid VP8 key frame header")
		}
		if little24(p)>>5 > len(p)-10 {
			return errors.New("webp: VP8 first partition exceeds bitstream")
		}
		f.width = int(binary.LittleEndian.Uint16(p[6:]) & 0x3fff)
		f.height = int(binary.LittleEndian.Uint16(p[8:]) & 0x3fff)
		if f.width == 0 || f.height == 0 {
			return errors.New("webp: empty VP8 dimensions")
		}
		if a := f.alphaData; a != nil && a[0]&3 == 0 && len(a)-1 != f.width*f.height {
			return errors.New("webp: invalid uncompressed ALPH size")
		}
	case "VP8L":
		if f.alphaData != nil || len(p) < 5 || p[0] != 0x2f || p[4]>>5 != 0 {
			return errors.New("webp: invalid VP8L header or separate alpha chunk")
		}
		bits := binary.LittleEndian.Uint32(p[1:5])
		f.width, f.height = 1+int(bits&0x3fff), 1+int((bits>>14)&0x3fff)
		// alpha_is_used is only a hint, so it needn't match the VP8X flag.
		f.losslessAlpha = p[4]&0x10 != 0
	}
	return nil
}

func little24(b []byte) int {
	return int(b[0]) | int(b[1])<<8 | int(b[2])<<16
}

// FrameIndex exposes the validated ANMF rectangles as standalone WebP files.
func FrameIndex(data []byte) (*metadata.AnimationMetadata, func(int) []byte, error) {
	if len(data) < 21 || string(data[12:16]) != "VP8X" || data[20]&2 == 0 {
		return nil, nil, nil
	}
	d, err := parseContainer(context.Background(), data)
	if err != nil {
		return nil, nil, err
	}
	m := &metadata.Metadata{Width: d.width, Height: d.height}
	d.playback(m)
	var frames [][]byte
	for _, ch := range d.chunks {
		if ch.kind == "ANMF" {
			frames = append(frames, ch.data)
		}
	}
	return m.Animation, func(i int) []byte {
		if i < 0 || i >= len(frames) {
			return nil
		}
		frame := frames[i]
		out := []byte("RIFF....WEBP")
		if string(frame[16:20]) == "ALPH" {
			out = append(out, encodeChunk("VP8X", append([]byte{16, 0, 0, 0}, frame[6:12]...))...)
		}
		out = append(out, frame[16:]...)
		binary.LittleEndian.PutUint32(out[4:], uint32(len(out)-8))
		return out
	}, nil
}
