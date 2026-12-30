package texture

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/pvrtc"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/internal/streamio"
)

const maxPVRBlocks = 16384

// PVRBlock is one PowerVR v3 native metadata record in file order.
// FourCC and Key are numeric identifiers in the file's byte order.
// Data contains the original value bytes, represented as base64 in JSON.
type PVRBlock struct {
	FourCC uint32 `json:"fourCC"`
	Key    uint32 `json:"key"`
	Data   []byte `json:"data"`
}

// PVRChange targets a FourCC and Key pair. Set replaces an existing block
// or appends a missing one. Add requires a new pair. Remove takes no data.
// Both Set and Add can store an empty value.
type PVRChange struct {
	Op     metadata.Operation `json:"op"`
	FourCC uint32             `json:"fourCC"`
	Key    uint32             `json:"key"`
	Data   []byte             `json:"data,omitempty"`
}

// UnmarshalJSON requires explicit numeric IDs, including zero, so a missing
// property cannot overwrite an unrelated block.
func (c *PVRChange) UnmarshalJSON(data []byte) error {
	var item struct {
		Op     metadata.Operation `json:"op"`
		FourCC *uint32            `json:"fourCC"`
		Key    *uint32            `json:"key"`
		Data   []byte             `json:"data"`
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if err := d.Decode(&item); err != nil {
		return err
	}
	if item.FourCC == nil || item.Key == nil {
		return fmt.Errorf("%w: PVR changes require fourCC and key", metadata.ErrInvalidPatch)
	}
	*c = PVRChange{Op: item.Op, FourCC: *item.FourCC, Key: *item.Key, Data: item.Data}
	return nil
}

func pvrDocument(ctx context.Context, src io.Reader) (*document, error) {
	d, err := (Adapter{Format: "pvr"}).inspect(ctx, src, 0)
	if err != nil {
		return nil, err
	}
	if d.m.Variant != "PVR v3" {
		return nil, fmt.Errorf("%w: native blocks require PowerVR v3", metadata.ErrUnsupported)
	}
	return d, nil
}

// ReadPVRBlocks lists all PowerVR v3 metadata, including repeated pairs,
// without reading the texels. Seekable inputs retain their position.
func ReadPVRBlocks(ctx context.Context, src io.Reader) ([]PVRBlock, error) {
	d, err := pvrDocument(ctx, src)
	if err != nil {
		return nil, err
	}
	if d.pvrBlocks == nil {
		return []PVRBlock{}, nil
	}
	return d.pvrBlocks, nil
}

// RewritePVRBlocks applies changes in order, preserving byte order, untouched
// blocks, texels and trailing bytes. It rejects ambiguous targets and checks
// that all declared texture levels fit before writing to a separate stream.
// Seekable inputs are copied in chunks. Forward-only inputs are buffered.
func RewritePVRBlocks(ctx context.Context, src io.Reader, dst io.Writer, changes []PVRChange) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if src == nil || dst == nil {
		return errors.New("PVR: missing input or output stream")
	}
	if len(changes) > maxPVRBlocks {
		return fmt.Errorf("%w: too many PVR changes", metadata.ErrInvalidPatch)
	}
	r, err := imagelimit.InputSection(src)
	if err != nil {
		return err
	}
	if r == nil {
		data, err := streamio.ReadAll(ctx, src)
		if err != nil {
			return err
		}
		r = io.NewSectionReader(bytes.NewReader(data), 0, int64(len(data)))
	}
	d, err := pvrDocument(ctx, r)
	if err != nil {
		return err
	}
	header, err := d.read(0, 52)
	if err != nil {
		return err
	}
	var order binary.ByteOrder = le
	if d.t.ByteOrder == "big" {
		order = be
	}
	start := 52 + int64(order.Uint32(header[48:]))
	size := r.Size() - start
	if err := checkPVRPayload(&d.t, size); err != nil {
		return err
	}
	blocks, err := editPVRBlocks(d.pvrBlocks, changes, order)
	if err != nil {
		return err
	}
	if size > imagelimit.MaxBytes-52-int64(len(blocks)) {
		return imagelimit.ErrInputTooLarge
	}
	order.PutUint32(header[48:], uint32(len(blocks)))
	if err := streamio.Write(ctx, dst, header); err != nil {
		return err
	}
	if err := streamio.Write(ctx, dst, blocks); err != nil {
		return err
	}
	_, err = io.CopyN(dst, streamio.WithContext(ctx, io.NewSectionReader(r, start, size)), size)
	if err != nil {
		return err
	}
	return ctx.Err()
}

// Keep original ordering, even for duplicate identifiers, and avoid moving
// later blocks for each removal. Only edits to unique targets are safe.
func editPVRBlocks(blocks []PVRBlock, changes []PVRChange, order binary.ByteOrder) ([]byte, error) {
	type id struct{ fourCC, key uint32 }
	index := make(map[id]int, len(blocks))
	for i, b := range blocks {
		k := id{b.FourCC, b.Key}
		if _, ok := index[k]; ok {
			index[k] = -1
		} else {
			index[k] = i
		}
	}
	removed := make([]bool, len(blocks)+len(changes))
	for _, c := range changes {
		k := id{c.FourCC, c.Key}
		i, found := index[k]
		if i < 0 || found && c.Op == metadata.Add {
			return nil, fmt.Errorf("%w: duplicate PVR block %08x:%d", metadata.ErrInvalidPatch, c.FourCC, c.Key)
		}
		switch c.Op {
		case metadata.Set, metadata.Add:
			if c.FourCC == 0x03525650 && c.Key == 3 && len(c.Data) != 3 {
				return nil, fmt.Errorf("%w: PVR orientation needs three bytes", metadata.ErrInvalidPatch)
			}
			if found {
				blocks[i].Data = c.Data
			} else {
				index[k] = len(blocks)
				blocks = append(blocks, PVRBlock{c.FourCC, c.Key, c.Data})
			}
		case metadata.Remove:
			if len(c.Data) != 0 {
				return nil, fmt.Errorf("%w: PVR removal takes no data", metadata.ErrInvalidPatch)
			}
			if found {
				removed[i] = true
				delete(index, k)
			}
		default:
			return nil, fmt.Errorf("%w: invalid PVR operation %q", metadata.ErrInvalidPatch, c.Op)
		}
	}
	n, count := 0, 0
	for i, b := range blocks {
		if removed[i] {
			continue
		}
		count++
		if count > maxPVRBlocks || len(b.Data) > maxPrefix-52-n-12 {
			return nil, fmt.Errorf("%w: PVR metadata limit", metadata.ErrInvalidPatch)
		}
		n += 12 + len(b.Data)
	}
	data := make([]byte, n)
	at := 0
	for i, b := range blocks {
		if removed[i] {
			continue
		}
		order.PutUint32(data[at:], b.FourCC)
		order.PutUint32(data[at+4:], b.Key)
		order.PutUint32(data[at+8:], uint32(len(b.Data)))
		at += 12 + copy(data[at+12:], b.Data)
	}
	return data, nil
}

// Divide the remaining budget before each multiplication. Header counts
// can exceed the host integer width when combined, including on wasm.
func checkPVRPayload(t *metadata.TextureMetadata, size int64) error {
	remaining := size / int64(t.ArraySize) / int64(t.FaceCount)
	for _, level := range t.MipmapLevels {
		w, h, d := int64(level.Width), int64(level.Height), int64(level.Depth)
		var unit int64
		switch {
		case t.BytesPerBlock != 0:
			bw, bh, bd := int64(t.BlockWidth), int64(t.BlockHeight), int64(t.BlockDepth)
			if t.GPUCompression == "PVRTC1" {
				if !pvrtc.ValidDimensions(int(w), int(h)) {
					return errHeader
				}
				w, h = max(w, 2*bw), max(h, 2*bh)
			}
			w, h, d = (w+bw-1)/bw, (h+bh-1)/bh, (d+bd-1)/bd
			unit = int64(t.BytesPerBlock)
		case t.BitsPerPixel != 0 && t.BitsPerPixel%8 == 0:
			unit = int64(t.BitsPerPixel / 8)
		default:
			return fmt.Errorf("%w: unknown PVR storage layout", metadata.ErrUnsupported)
		}
		if w > remaining/unit/h/d {
			return io.ErrUnexpectedEOF
		}
		remaining -= w * h * d * unit
	}
	return nil
}
