// Package tga reads and edits the author, comment lines and software ID in
// the Truevision TGA 2.0 Extension Area. Register Adapter{} under "tga".
// Raster data, palette entries and private developer data retain their offsets.
package tga

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"io"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/internal/streamio"
)

const standardExtensionSize = 495

// Adapter accepts original and version 2.0 TGA images.
type Adapter struct{}

func (Adapter) Capabilities() metadata.Capabilities  { return textCapabilities() }
func (Adapter) ValidatePatch(p metadata.Patch) error { return validateTextPatch(p) }

func open(ctx context.Context, src io.Reader) (*document, error) {
	b, err := streamio.ReadAll(ctx, src)
	if err != nil {
		return nil, err
	}
	return parseDocument(ctx, b)
}

func (Adapter) Read(ctx context.Context, src io.Reader) (*metadata.Metadata, error) {
	d, err := open(ctx, src)
	if err != nil {
		return nil, err
	}
	m := &metadata.Metadata{Format: "tga", Variant: "TGA 1.0", Width: d.width, Height: d.height}
	if d.hasFooter {
		m.Variant = "TGA 2.0"
	}
	if len(d.id) > 0 {
		m.Native = append(m.Native, metadata.NativeBlock{Standard: "TGA", Name: "ImageID", Data: bytes.Clone(d.id)})
	}
	if d.extension != nil {
		m.Native = append(m.Native, metadata.NativeBlock{Standard: "TGA", Name: "ExtensionArea", Data: bytes.Clone(d.extension)})
		if len(d.extension) != standardExtensionSize {
			m.Warnings = append(m.Warnings, fmt.Sprintf("TGA: %d-byte extension area is available as native data", len(d.extension)))
		} else {
			m.Fields, m.Warnings = readFields(d.extension)
		}
	}
	return m, ctx.Err()
}

func (Adapter) Rewrite(ctx context.Context, src io.Reader, dst io.Writer, p metadata.Patch) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := validateTextPatch(p); err != nil {
		return err
	}
	d, err := open(ctx, src)
	if err != nil {
		return err
	}
	if len(p) == 0 {
		return streamio.Write(ctx, dst, d.data)
	}
	if d.extension != nil && len(d.extension) != standardExtensionSize {
		return fmt.Errorf("%w: cannot edit a %d-byte TGA extension area", metadata.ErrUnsupported, len(d.extension))
	}
	next, err := editFields(d.extension, p)
	if err != nil {
		return err
	}
	if next == nil {
		return streamio.Write(ctx, dst, d.data)
	}
	if d.extension != nil {
		// Fixed-width fields allow local replacement without relocating any other area.
		return writeParts(ctx, dst, d.data[:d.extOffset], next, d.data[d.extOffset+len(next):])
	}

	// Append the extension just before the footer. Its offset is the only
	// existing footer field that changes, including in files with developer tags.
	var footer [26]byte
	end := len(d.data)
	if d.hasFooter {
		end -= len(footer)
		copy(footer[:], d.data[end:])
	} else {
		// Original TGA used these bits for row interleaving. TGA 2.0
		// requires zero, and clearing them would change the raster layout.
		if d.data[17]&0xc0 != 0 {
			return fmt.Errorf("%w: cannot add a TGA 2.0 footer to an interleaved legacy image", metadata.ErrUnsupported)
		}
		if d.crossRowRun {
			return fmt.Errorf("%w: cannot promote a legacy TGA with an RLE repeat spanning scan lines", metadata.ErrUnsupported)
		}
		copy(footer[8:], "TRUEVISION-XFILE.\x00")
	}
	if end > imagelimit.MaxBytes-len(next)-len(footer) {
		return fmt.Errorf("%w: rewritten TGA exceeds file size limit", metadata.ErrUnsupported)
	}
	binary.LittleEndian.PutUint32(footer[:], uint32(end))
	next[494], err = d.newAttributesType(ctx)
	if err != nil {
		return err
	}
	return writeParts(ctx, dst, d.data[:end], next, footer[:])
}

func writeParts(ctx context.Context, dst io.Writer, parts ...[]byte) error {
	for _, part := range parts {
		if err := streamio.Write(ctx, dst, part); err != nil {
			return err
		}
	}
	return nil
}
