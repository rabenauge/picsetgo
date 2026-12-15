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
	blockIndex int // Associated PNG text block for XMP.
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

// New shared fields use PNG text. A packet-only field stays in its
// original packet. Synchronize existing copies from the visible values so
// Add cannot accidentally discard the first value or perpetuate a conflict.
func (d *document) splitPatch(ctx context.Context, p metadata.Patch) (regular, photo metadata.Patch, sources []packet.DescriptiveSource, err error) {
	text := metadata.Fields{}
	for _, b := range d.blocks {
		if b.field != "" {
			text[b.field] = append(text[b.field], b.value)
		}
	}
	comments := false
	for _, c := range p {
		if c.Field == metadata.Comments {
			comments = true
			break
		}
	}
	sources = make([]packet.DescriptiveSource, len(d.packets))
	for i, pkt := range d.packets {
		if err = ctx.Err(); err != nil {
			return
		}
		sources[i] = pkt.source()
		if comments && sources[i].Opaque {
			err = fmt.Errorf("%w: cannot synchronize PNG comments with opaque %s", metadata.ErrUnsupported, pkt.standard)
			return
		}
	}
	embedded := metadata.Fields{}
	for _, standard := range []string{"XMP", "EXIF"} {
		for _, s := range sources {
			if s.Standard != standard {
				continue
			}
			for f, v := range s.Fields {
				if len(embedded[f]) == 0 {
					embedded[f] = v
				}
			}
		}
	}
	var shared metadata.Patch
	for _, c := range p {
		// Mirror the scalar rights URL in PNG text and XMP. Removal clears
		// both representations, including repeated unlocalized keywords.
		if c.Field == metadata.LicenseURL {
			regular = append(regular, c)
		}
		if metadata.ExtendedField(c.Field) {
			photo = append(photo, c)
			continue
		}
		if _, ok := embedded[c.Field]; ok {
			shared = append(shared, c)
			if len(text[c.Field]) == 0 {
				continue
			}
			embedded[c.Field] = text[c.Field]
		}
		regular = append(regular, c)
	}
	if len(shared) > 0 {
		final, e := (Adapter{}).Capabilities().Apply(embedded, shared)
		if e != nil {
			err = e
			return
		}
		for _, c := range shared {
			if _, ok := embedded[c.Field]; !ok {
				continue
			}
			delete(embedded, c.Field)
			c.Values = final[c.Field]
			c.Op = metadata.Set
			if len(c.Values) == 0 {
				c.Op = metadata.Remove
			}
			photo = append(photo, c)
		}
	}
	return
}

func (d *document) rewritePhotos(ctx context.Context, data []byte, p metadata.Patch, sources []packet.DescriptiveSource) ([]byte, error) {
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
