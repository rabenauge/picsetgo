package psd

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/photoshopresource"
	"github.com/rabenauge/picsetgo/metadata/internal/streamio"
)

// Empty resource blocks are only 12 bytes, so cap the index independently.
const maxResourceBlocks = 65536

type resource struct {
	sig    string
	id     uint16
	offset int // Payload start within the document.
	data   []byte
	raw    []byte // Includes Pascal name, size and original padding.
}

type document struct {
	compression   string
	variant       string
	width, height int
	resources     []resource
	layerMask     []byte
	before, after []byte // Original bytes surrounding the length-prefixed resource section.
}

func parseDocument(ctx context.Context, data []byte) (*document, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(data) > imagelimit.MaxBytes {
		return nil, imagelimit.ErrInputTooLarge
	}
	if len(data) < 26 || string(data[:4]) != "8BPS" {
		return nil, errors.New("psd: invalid document header")
	}
	be := binary.BigEndian
	d := &document{variant: "PSD"}
	limit := uint32(30000)
	switch version := be.Uint16(data[4:]); version {
	case 1:
	case 2:
		d.variant, limit = "PSB", 300000
	default:
		return nil, fmt.Errorf("psd: unknown version %d", version)
	}
	width, height := be.Uint32(data[18:]), be.Uint32(data[14:])
	channels := int(be.Uint16(data[12:]))
	if be.Uint32(data[6:]) != 0 || be.Uint16(data[10:]) != 0 ||
		width == 0 || height == 0 || width > limit || height > limit || channels < 1 || channels > 56 {
		return nil, errors.New("psd: invalid reserved bytes, dimensions or channel count")
	}
	d.width, d.height = int(width), int(height)
	depth := int(be.Uint16(data[22:]))
	switch depth {
	case 1, 8, 16, 32:
	default:
		return nil, fmt.Errorf("psd: invalid depth %d", depth)
	}
	switch mode := be.Uint16(data[24:]); mode {
	case 0, 1, 2, 3, 4, 7, 8, 9:
	default:
		return nil, fmt.Errorf("psd: invalid color mode %d", mode)
	}

	_, remaining, err := section(data[26:], false)
	if err != nil {
		return nil, fmt.Errorf("psd: color mode data: %w", err)
	}
	d.before = data[:len(data)-len(remaining)]
	blocks, after, err := section(remaining, false)
	if err != nil {
		return nil, fmt.Errorf("psd: image resources: %w", err)
	}
	d.after = after
	hasComposite := true
	for len(blocks) > 0 {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if len(d.resources) == maxResourceBlocks {
			return nil, errors.New("psd: too many image resources")
		}
		r := bytes.NewReader(blocks)
		sig, id, n, err := photoshopresource.Header(r)
		if err != nil {
			return nil, fmt.Errorf("psd: image resource header: %w", err)
		}
		if n+n%2 > int64(r.Len()) {
			return nil, fmt.Errorf("psd: truncated image resource %d", id)
		}
		start := len(blocks) - r.Len()
		end := start + int(n)
		blockEnd := end + int(n%2)
		payload := blocks[start:end:end]
		if sig == "8BIM" && id == 1057 {
			hasComposite, err = versionInfoComposite(payload)
			if err != nil {
				return nil, err
			}
		}
		offset := len(data) - len(after) - len(blocks) + start
		d.resources = append(d.resources, resource{sig: sig, id: id, offset: offset, data: payload, raw: blocks[:blockEnd:blockEnd]})
		blocks = blocks[blockEnd:]
	}
	layerMask, composite, err := section(after, d.variant == "PSB")
	if err != nil {
		return nil, fmt.Errorf("psd: layer and mask data: %w", err)
	}
	d.layerMask = layerMask
	if hasComposite {
		if len(composite) >= 2 {
			d.compression = map[uint16]string{0: "None", 1: "RLE", 2: "ZIP", 3: "ZIP prediction"}[be.Uint16(composite)]
		}
		if err := d.checkComposite(ctx, composite, channels, depth); err != nil {
			return nil, err
		}
	}
	return d, nil
}

// VersionInfo v1 can explicitly omit the merged image. Validate the entire
// declaration before accepting an empty or application-specific placeholder.
func versionInfoComposite(data []byte) (bool, error) {
	if len(data) < 4 {
		return false, errors.New("psd: truncated VersionInfo version")
	}
	if binary.BigEndian.Uint32(data) != 1 {
		return true, nil
	}
	if len(data) < 5 || data[4] > 1 {
		return false, errors.New("psd: invalid VersionInfo composite flag")
	}
	hasComposite := data[4] == 1
	data = data[5:]
	for range 2 { // Writer and reader names are length-prefixed UTF-16.
		if len(data) < 4 {
			return false, errors.New("psd: truncated VersionInfo name length")
		}
		n := 2 * uint64(binary.BigEndian.Uint32(data))
		data = data[4:]
		if n > uint64(len(data)) {
			return false, errors.New("psd: truncated VersionInfo name")
		}
		data = data[n:]
	}
	if len(data) < 4 {
		return false, errors.New("psd: truncated VersionInfo file version")
	}
	return hasComposite, nil
}

// section splits a length-prefixed section without narrowing an unchecked PSB length.
func section(b []byte, wide bool) (payload, rest []byte, err error) {
	var size uint64
	if wide {
		if len(b) < 8 {
			return nil, nil, io.ErrUnexpectedEOF
		}
		size, b = binary.BigEndian.Uint64(b), b[8:]
	} else {
		if len(b) < 4 {
			return nil, nil, io.ErrUnexpectedEOF
		}
		size, b = uint64(binary.BigEndian.Uint32(b)), b[4:]
	}
	if size > uint64(len(b)) {
		return nil, nil, io.ErrUnexpectedEOF
	}
	return b[:size:size], b[size:], nil
}

// Only validate the composite envelope. Metadata operations never expand a raster.
func (d *document) checkComposite(ctx context.Context, data []byte, channels, depth int) error {
	if len(data) <= 2 {
		return errors.New("psd: missing composite data")
	}
	compression := binary.BigEndian.Uint16(data)
	data = data[2:]
	rows := d.height * channels
	switch compression {
	case 0:
		rowBytes := (d.width*depth + 7) / 8
		if int64(rowBytes)*int64(rows) != int64(len(data)) {
			return errors.New("psd: raw composite size disagrees with dimensions")
		}
	case 1:
		countSize := 2
		if d.variant == "PSB" {
			countSize = 4
		}
		tableSize := rows * countSize
		if tableSize > len(data) {
			return errors.New("psd: truncated RLE row count table")
		}
		var total int64
		for i := 0; i < tableSize; i += countSize {
			if i%(64<<10) == 0 {
				if err := ctx.Err(); err != nil {
					return err
				}
			}
			var n uint32
			if countSize == 4 {
				n = binary.BigEndian.Uint32(data[i:])
			} else {
				n = uint32(binary.BigEndian.Uint16(data[i:]))
			}
			if n == 0 {
				return errors.New("psd: empty RLE row")
			}
			total += int64(n)
		}
		if total != int64(len(data)-tableSize) {
			return errors.New("psd: RLE counts disagree with composite size")
		}
	case 2, 3: // Opaque ZIP data.
	default:
		return fmt.Errorf("psd: invalid composite compression %d", compression)
	}
	return nil
}

// rewrite sizes the result before touching dst. Payloads and the potentially
// large layer/composite sections are written directly from their source slices.
func (d *document) rewrite(ctx context.Context, dst io.Writer, changes map[uint16][]byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	missing := maps.Clone(changes)
	var parts [][]byte
	for _, r := range d.resources {
		if err := ctx.Err(); err != nil {
			return err
		}
		payload, edited := changes[r.id]
		if r.sig != "8BIM" || !edited {
			parts = append(parts, r.raw)
			continue
		}
		delete(missing, r.id)
		if (r.id != resolutionID && r.id != iccID) || payload != nil {
			parts = r.appendReplacement(parts, payload)
		}
	}
	if len(d.resources)+len(missing) > maxResourceBlocks {
		return errors.New("psd: too many rewritten image resources")
	}
	for _, id := range slices.Sorted(maps.Keys(missing)) {
		r := resource{id: id}
		parts = r.appendReplacement(parts, missing[id])
	}
	var resourceSize int
	budget := imagelimit.MaxBytes - len(d.before) - 4 - len(d.after)
	for _, b := range parts {
		if len(b) > budget-resourceSize {
			return errors.New("psd: rewritten document exceeds byte limit")
		}
		resourceSize += len(b)
	}
	if err := streamio.Write(ctx, dst, d.before); err != nil {
		return err
	}
	if err := streamio.Write(ctx, dst, binary.BigEndian.AppendUint32(nil, uint32(resourceSize))); err != nil {
		return err
	}
	for _, b := range parts {
		if err := streamio.Write(ctx, dst, b); err != nil {
			return err
		}
	}
	return streamio.Write(ctx, dst, d.after)
}

func (r resource) appendReplacement(parts [][]byte, data []byte) [][]byte {
	var header []byte
	pad := byte(0)
	if r.raw == nil {
		header = make([]byte, 12) // Empty Pascal name with one pad byte.
		copy(header, "8BIM")
		binary.BigEndian.PutUint16(header[4:], r.id)
	} else {
		n := len(r.data)
		header = bytes.Clone(r.raw[:len(r.raw)-n-n%2])
		if n%2 == 1 {
			pad = r.raw[len(r.raw)-1]
		}
	}
	binary.BigEndian.PutUint32(header[len(header)-4:], uint32(len(data)))
	parts = append(parts, header, data)
	if len(data)%2 == 1 {
		parts = append(parts, []byte{pad})
	}
	return parts
}
