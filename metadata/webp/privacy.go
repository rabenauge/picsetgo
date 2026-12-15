package webp

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"io"

	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/internal/packet"
	"github.com/rabenauge/picsetgo/metadata/internal/streamio"
	"github.com/rabenauge/picsetgo/metadata/tiff"
)

// Sanitize filters all top-level EXIF and XMP copies, including shadowed ones.
func (Adapter) Sanitize(ctx context.Context, src io.Reader, dst io.Writer, p metadata.Privacy) error {
	if err := p.Validate(); err != nil {
		return err
	}
	data, err := streamio.ReadAll(ctx, src)
	if err != nil {
		return err
	}
	d, err := parseContainer(ctx, data)
	if err != nil {
		return err
	}
	var flags byte
	size, total := 4, 0
	for i, ch := range d.chunks {
		if err := ctx.Err(); err != nil {
			return err
		}
		var value []byte
		switch ch.kind {
		case exifKind, xmpKind:
			total += len(ch.data)
			if total > maxMetadata {
				return fmt.Errorf("%w: WebP metadata limit", metadata.ErrUnsupported)
			}
			if ch.kind == exifKind {
				raw := bytes.TrimPrefix(ch.data, []byte(exifPrefix))
				value, err = tiff.SanitizeEXIF(ctx, raw, p)
				if len(value) > 0 {
					flags |= 8
					if len(raw) != len(ch.data) {
						value = append([]byte(exifPrefix), value...)
					}
				}
			} else {
				value, err = packet.SanitizeXMP(ch.data, p, maxMetadata)
				if len(value) > 0 {
					flags |= 4
				}
			}
			if err != nil {
				return err
			}
			if len(value) == 0 {
				d.chunks[i].raw = nil
			} else {
				d.chunks[i].raw = encodeChunk(ch.kind, value)
			}
		case "ICCP", "VP8X", "ANIM", "ANMF", "ALPH", "VP8 ", "VP8L":
		default:
			if p.Removes(metadata.StripMetadata) {
				d.chunks[i].raw = nil
			}
		}
		size += len(d.chunks[i].raw)
	}
	binary.LittleEndian.PutUint32(data[4:], uint32(size))
	if err := streamio.Write(ctx, dst, data[:12]); err != nil {
		return err
	}
	for _, ch := range d.chunks {
		if ch.kind == "VP8X" {
			ch.data[0] = ch.data[0]&^12 | flags
		}
		if err := streamio.Write(ctx, dst, ch.raw); err != nil {
			return err
		}
	}
	if p.Removes(metadata.StripMetadata) {
		return nil
	}
	return streamio.Write(ctx, dst, d.trailer)
}
