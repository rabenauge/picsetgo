// Package tga reads and edits Truevision TGA metadata under the registry
// key "tga". Specify this key explicitly for legacy files without a footer.
// [Adapter] can add a TGA 2.0 Extension Area for text, software version,
// pixel aspect ratio and gamma.
//
// The author and software ID each allow up to 40 printable ASCII characters.
// Comments allow four lines of up to 80 characters each. Raster data, palette
// entries and private developer data retain their offsets.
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
	b := d.data
	tech := &metadata.TechnicalMetadata{FileSize: int64(len(b)), ByteOrder: "little", Compression: "None", Lossless: new(true), BitsPerPixel: int(b[16]), Interlaced: new(b[17]>>6 != 0)}
	if b[2] >= 9 {
		tech.Compression = "RLE"
	}
	switch b[2] & 7 {
	case 1:
		tech.ColorModel = "Indexed"
		tech.PaletteSize = int(binary.LittleEndian.Uint16(b[5:]))
		tech.SetChannels(1, int(b[16]))
	case 2:
		tech.ColorModel = "RGB"
		tech.HasAlpha = new(b[17]&15 != 0)
		switch b[16] {
		case 24:
			tech.SetChannels(3, 8)
		case 32:
			if *tech.HasAlpha {
				tech.ColorModel = "RGBA"
				tech.SetChannels(4, 8)
			}
		}
	case 3:
		tech.ColorModel = "Gray"
		tech.HasAlpha = new(b[17]&15 != 0)
		if b[16] == 8 {
			tech.SetChannels(1, 8)
		}
	}
	m.Technical = tech
	tech.FormatVersion = "1.0"
	if d.hasFooter {
		tech.FormatVersion = "2.0"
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
			readNumbers(d.extension, m.Fields)
			i := len(m.Native) - 1
			m.FieldSources.RecordBlock(i, m.Native[i], m.Fields)
			switch d.extension[494] {
			case 3:
				tech.AlphaMode = "Straight"
				tech.HasAlpha = new(true)
			case 4:
				tech.AlphaMode = "Premultiplied"
				tech.HasAlpha = new(true)
			}
		}
	}
	return m.WithDetails(), ctx.Err()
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

// Sanitize clears entire fixed-width records including text after NULs.
// Stripping keeps the palette, raster, color correction and alpha mode.
func (Adapter) Sanitize(ctx context.Context, src io.Reader, dst io.Writer, p metadata.Privacy) error {
	if err := p.Validate(); err != nil {
		return err
	}
	d, err := open(ctx, src)
	if err != nil {
		return err
	}
	ext := d.extension
	if len(ext) != 0 && len(ext) != standardExtensionSize {
		return fmt.Errorf("%w: nonstandard TGA extension", metadata.ErrUnsupported)
	}
	if p.Removes(metadata.RemovePersonalData) {
		clear(d.id)
	}
	if len(ext) != 0 {
		if p.Removes(metadata.RemovePersonalData) {
			clear(ext[2:43])
		}
		if p.Removes(metadata.RemoveComments) {
			clear(ext[43:367])
		}
		if p.Removes(metadata.RemoveHistory) {
			clear(ext[367:426])
		}
		if p.Removes(metadata.RemoveThumbnails) {
			if off := int(binary.LittleEndian.Uint32(ext[486:])); off != 0 {
				if !p.Removes(metadata.StripMetadata) {
					size := 2 + int(d.data[off])*int(d.data[off+1])*((int(d.data[16])+7)/8)
					clear(d.data[off : off+size])
				}
				clear(ext[486:490])
			}
		}
	}
	if !p.Removes(metadata.StripMetadata) {
		return streamio.Write(ctx, dst, d.data)
	}
	header := d.data[:18]
	header[0] = 0
	if !d.hasFooter {
		return writeParts(ctx, dst, header, d.palette, d.raster)
	}
	foot := d.data[len(d.data)-26:]
	clear(foot[:8])
	var color []byte
	if len(ext) != 0 {
		clear(ext[426:470])
		clear(ext[490:494])
		pos := len(header) + len(d.palette) + len(d.raster)
		binary.LittleEndian.PutUint32(foot, uint32(pos))
		if off := int(binary.LittleEndian.Uint32(ext[482:])); off != 0 {
			color = d.data[off : off+2048]
			binary.LittleEndian.PutUint32(ext[482:], uint32(pos+len(ext)))
		}
	}
	return writeParts(ctx, dst, header, d.palette, d.raster, ext, color, foot)
}
