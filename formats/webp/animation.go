package webp

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"io"
	"math"

	webpenc "github.com/mayahiro/go-webp"
	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

func put24(b []byte, v int) {
	b[0], b[1], b[2] = byte(v), byte(v>>8), byte(v>>16)
}

func encodeAnimation(w io.Writer, img *picsetgo.Image, settings *webpenc.Options) error {
	p, err := img.Playback()
	if err != nil {
		return err
	}
	if p.Plays > math.MaxUint16 {
		return errors.New("WebP play count exceeds 65535")
	}
	le := binary.LittleEndian
	// RIFF needs the final size up front. Buffer compressed chunks only.
	out := []byte("RIFF....WEBPVP8X\x0a\x00\x00\x00")
	out = append(out, 2, 0, 0, 0, 0, 0, 0, 0, 0, 0)
	put24(out[24:], p.Size.X-1)
	put24(out[27:], p.Size.Y-1)
	out = append(out, "ANIM\x06\x00\x00\x00\x00\x00\x00\x00"...)
	out = le.AppendUint16(out, uint16(p.Plays))
	var frame bytes.Buffer
	var elapsed float64
	var end int64
	err = p.ForEach(func(i int, pixels image.Image) error {
		// Round cumulative times to avoid drift for rates such as 60 Hz.
		t := p.Timing[i]
		elapsed += float64(t.Ticks) * 1000 / float64(t.TimeBase)
		next := int64(math.Round(elapsed))
		if next-end > 0xffffff {
			return fmt.Errorf("frame %d exceeds WebP's 24-bit millisecond limit", i)
		}
		frame.Reset()
		if err := webpenc.Encode(&frame, pixels, settings); err != nil {
			return fmt.Errorf("frame %d: %w", i, err)
		}
		// Embed only the still encoder's ALPH and VP8/VP8L subchunks.
		chunks := frame.Bytes()[12:]
		if string(chunks[:4]) == "VP8X" {
			chunks = chunks[18:]
		}
		if string(chunks[:4]) == "ALPH" || string(chunks[:4]) == "VP8L" && chunks[12]&0x10 != 0 {
			out[20] |= 16
		}
		if _, err := imagelimit.Add(len(out), 24, len(chunks)); err != nil {
			return err
		}
		out = append(out, "ANMF"...)
		out = le.AppendUint32(out, uint32(16+len(chunks)))
		var ctl [16]byte
		copy(ctl[6:12], out[24:30])
		put24(ctl[12:], int(next-end))
		end = next
		ctl[15] = 2 // Replace the canvas, including transparent pixels.
		out = append(out, ctl[:]...)
		out = append(out, chunks...)
		return nil
	})
	if err != nil {
		return err
	}
	le.PutUint32(out[4:], uint32(len(out)-8))
	_, err = w.Write(out)
	return err
}
