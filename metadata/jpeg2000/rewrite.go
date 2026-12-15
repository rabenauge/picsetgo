package jpeg2000

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/internal/packet"
	"github.com/rabenauge/picsetgo/metadata/internal/streamio"
	"github.com/rabenauge/picsetgo/metadata/tiff"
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

func (a Adapter) edit(ctx context.Context, out *inspection, patch metadata.Patch) (map[int][]byte, [][]byte, error) {
	sources := make([]packet.DescriptiveSource, 0, len(out.text))
	for _, p := range out.text {
		sources = append(sources, packet.DescriptiveSource{Standard: p.standard, Fields: p.fields, Opaque: p.opaque})
	}
	plan, err := packet.PlanDescriptiveEdits("JP2", a.NewFieldStandard, sources, patch, 4*maxChanges)
	if err != nil {
		return nil, nil, err
	}

	size := out.size
	edits := make(map[int][]byte)
	var added [][]byte
	for _, edit := range plan {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		p := textPacket{index: -1, standard: edit.Standard, id: xmpUUID}
		if edit.Index >= 0 {
			p = out.text[edit.Index]
		} else if edit.Standard == "EXIF" {
			p.id = exifUUID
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
		data, err := rewritePacket(p, changes, maxMetadata-size+len(p.data))
		if err != nil {
			return nil, nil, fmt.Errorf("JP2 %s edit: %w", p.standard, err)
		}
		if bytes.Equal(p.data, data) {
			continue
		}
		size += len(data) - len(p.data)
		if size > maxMetadata {
			return nil, nil, metadataLimit()
		}
		encoded := encodeUUID(p.id, data)
		if p.index < 0 {
			added = append(added, encoded)
		} else {
			edits[p.index] = encoded
		}
	}
	if len(out.info.Native)+len(added) > maxMetadataBoxes {
		return nil, nil, fmt.Errorf("%w: too many JP2 metadata boxes after rewrite", metadata.ErrUnsupported)
	}
	return edits, added, nil
}

func rewritePacket(p textPacket, changes metadata.Patch, limit int) ([]byte, error) {
	if p.standard == "XMP" {
		return packet.RewriteXMP(p.data, changes, limit)
	}
	tiff := bytes.TrimPrefix(p.data, []byte(exifPrefix))
	prefix := p.data[:len(p.data)-len(tiff)]
	data, err := packet.RewriteEXIF(tiff, changes, limit-len(prefix))
	if err != nil {
		return nil, err
	}
	return append(bytes.Clone(prefix), data...), nil
}

// Sanitize preserves the JP2 image header and original codestream boxes.
func (Adapter) Sanitize(ctx context.Context, src io.Reader, dst io.Writer, p metadata.Privacy) error {
	if err := p.Validate(); err != nil {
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
	info, err := d.inspect(ctx)
	if err != nil {
		return err
	}
	edits := map[int][]byte{}
	for i, b := range d.boxes {
		if b.kind == "ftyp" || b.kind == "jp2h" || b.kind == "jp2c" {
			continue
		}
		if p.Removes(metadata.StripMetadata) {
			edits[i] = nil
		}
		raw := b.payload
		var next []byte
		switch b.kind {
		case "xml ":
			next, err = packet.SanitizeXMP(raw, p, maxMetadata)
			if errors.Is(err, packet.ErrNotXMP) {
				continue
			}
		case "uuid":
			id := string(raw[:16])
			raw = raw[16:]
			switch id {
			case exifUUID, adobeEXIFUUID:
				bare := bytes.TrimPrefix(raw, []byte(exifPrefix))
				next, err = tiff.SanitizeEXIF(ctx, bare, p)
				if len(next) > 0 && len(bare) != len(raw) {
					next = append([]byte(exifPrefix), next...)
				}
			case xmpUUID:
				next, err = packet.SanitizeXMP(raw, p, maxMetadata)
			case iptcUUID, adobeIPTCUUID:
				next, err = packet.SanitizeIIM(raw, p, maxMetadata)
			case geoJP2UUID:
				if p.Removes(metadata.RemoveGPS) {
					edits[i] = nil
				}
				continue
			default:
				continue
			}
		default:
			continue
		}
		if err != nil {
			return err
		}
		info.size += len(next) - len(raw)
		if info.size > maxMetadata {
			return metadataLimit()
		}
		if len(next) == 0 {
			edits[i] = nil
		} else if b.kind == "uuid" {
			edits[i] = encodeUUID(string(b.payload[:16]), next)
		} else {
			edits[i] = append(append(be.AppendUint32(nil, uint32(len(next)+8)), "xml "...), next...)
		}
	}
	return d.write(ctx, dst, edits, nil)
}
