package jpegxl

import (
	"bytes"
	"context"
	"fmt"
	"io"

	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/internal/packet"
	"github.com/rabenauge/picsetgo/metadata/internal/streamio"
)

func (a Adapter) Rewrite(ctx context.Context, src io.Reader, dst io.Writer, patch metadata.Patch) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := a.ValidatePatch(patch); err != nil {
		return err
	}
	data, err := streamio.ReadAll(ctx, src)
	if err != nil {
		return err
	}
	d, err := parseDocument(ctx, data)
	if err != nil {
		return err
	}
	out, err := d.inspect(ctx)
	if err != nil {
		return err
	}
	if len(patch) == 0 {
		return streamio.Write(ctx, dst, data)
	}
	edits, added, err := a.edit(ctx, out, patch)
	if err != nil {
		return err
	}
	if len(edits)+len(added) == 0 {
		return streamio.Write(ctx, dst, data)
	}
	return d.write(ctx, dst, edits, added)
}

func (a Adapter) edit(ctx context.Context, out *inspection, patch metadata.Patch) (map[int][]byte, []box, error) {
	sources := make([]packet.DescriptiveSource, 0, len(out.packets))
	for _, p := range out.packets {
		standard := "XMP"
		if p.kind == exifBox {
			standard = "EXIF"
		}
		sources = append(sources, packet.DescriptiveSource{Standard: standard, Fields: p.fields, Opaque: p.opaque})
	}
	plan, err := packet.PlanDescriptiveEdits("JPEG XL", a.NewFieldStandard, sources, patch, 4*maxChanges)
	if err != nil {
		return nil, nil, err
	}

	size := out.size
	edits := make(map[int][]byte)
	var added []box
	for _, edit := range plan {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		p := textPacket{index: -1, kind: xmlBox}
		if edit.Index >= 0 {
			p = out.packets[edit.Index]
		} else if edit.Standard == "EXIF" {
			p.kind = exifBox
		}
		changes := edit.Changes
		if p.index < 0 {
			final, err := a.Capabilities().Apply(nil, changes)
			if err != nil {
				return nil, nil, err
			}
			if len(final) == 0 {
				continue
			}
		}
		limit := maxMetadata - size + len(p.data)
		data, err := rewritePacket(p, changes, limit)
		if err != nil {
			return nil, nil, fmt.Errorf("JPEG XL %s edit: %w", p.kind, err)
		}
		if bytes.Equal(p.data, data) {
			continue
		}
		size += len(data) - len(p.data)
		if size > maxMetadata {
			return nil, nil, metadataLimit()
		}
		if p.index < 0 {
			added = append(added, box{kind: p.kind, payload: data})
		} else {
			edits[p.index] = append(boxHeader(p.kind, len(data)), data...)
		}
	}
	if len(out.info.Native)+len(added) > maxMetadataBoxes {
		return nil, nil, fmt.Errorf("%w: too many JPEG XL metadata boxes after rewrite", metadata.ErrUnsupported)
	}
	return edits, added, nil
}

func rewritePacket(p textPacket, changes metadata.Patch, limit int) ([]byte, error) {
	if p.kind == xmlBox {
		return packet.RewriteXMP(p.data, changes, limit)
	}
	header := p.data[:p.tiffStart]
	if p.index < 0 {
		header = make([]byte, 4)
	}
	if limit < len(header) {
		return nil, metadataLimit()
	}
	data, err := packet.RewriteEXIF(p.data[p.tiffStart:], changes, limit-len(header))
	if err != nil {
		return nil, err
	}
	return append(bytes.Clone(header), data...), nil
}
