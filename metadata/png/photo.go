package png

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"hash/crc32"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/internal/packet"
)

type photoPacket struct {
	start, end int
	standard   string
	data       []byte
}

func (p photoPacket) source() packet.DescriptiveSource {
	parse := packet.ParseXMP
	if p.standard == "EXIF" {
		parse = packet.ParseEXIF
	}
	fields, err := parse(p.data, maxTextBytes)
	return packet.DescriptiveSource{Standard: p.standard, Fields: fields, Opaque: err != nil}
}

func (d *document) rewritePhotos(ctx context.Context, data []byte, p metadata.Patch) ([]byte, error) {
	sources := make([]packet.DescriptiveSource, len(d.packets))
	for i, pkt := range d.packets {
		sources[i] = pkt.source()
	}
	edits, err := packet.PlanDescriptiveEdits("PNG", "XMP", sources, p, maxTextChunks)
	if err != nil || len(edits) == 0 {
		return data, err
	}
	var out bytes.Buffer
	start := 0
	total := 0
	for _, edit := range edits {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		// New XMP is inserted just before IEND, after all existing packets.
		pkt := photoPacket{start: len(data) - 12, end: len(data) - 12}
		if edit.Index >= 0 {
			pkt = d.packets[edit.Index]
		}
		out.Write(data[start:pkt.start])
		start = pkt.end
		var b []byte
		kind := "iTXt"
		if edit.Standard == "EXIF" {
			kind = "eXIf"
			b, err = packet.RewriteEXIF(pkt.data, edit.Changes, maxTextBytes)
		} else {
			b, err = packet.RewriteXMP(pkt.data, edit.Changes, maxTextBytes)
			if len(b) > 0 {
				b = append([]byte("XML:com.adobe.xmp\x00\x00\x00\x00\x00"), b...)
			}
		}
		if err != nil {
			return nil, err
		}
		if len(b) == 0 {
			continue
		}
		total += len(b)
		if total > 2*maxTextBytes || out.Len()+len(b)+12 > imagelimit.MaxBytes {
			return nil, fmt.Errorf("%w: PNG metadata size limit", metadata.ErrUnsupported)
		}
		out.Write(binary.BigEndian.AppendUint32(nil, uint32(len(b))))
		pos := out.Len()
		out.WriteString(kind)
		out.Write(b)
		out.Write(binary.BigEndian.AppendUint32(nil, crc32.ChecksumIEEE(out.Bytes()[pos:])))
	}
	if len(data)-start > imagelimit.MaxBytes-out.Len() {
		return nil, fmt.Errorf("%w: PNG size limit", metadata.ErrUnsupported)
	}
	out.Write(data[start:])
	return out.Bytes(), nil
}
