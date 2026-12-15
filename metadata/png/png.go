// Package png reads and edits PNG metadata under the registry key "png".
// [Adapter] preserves compressed image data and reads sample depth, color
// type, transparency and interlacing from the container. APNG edits support
// frame delays and loop counts without decoding IDAT or fdAT data.
//
// Each mapped, unlocalized text chunk supplies one value. New text uses
// uncompressed UTF-8 iTXt. Localized text and unmapped keywords are available
// as native blocks. The pHYs chunk stores either a pixel aspect ratio or a
// pixel density in pixels per meter.
//
// Extended fields such as rating, capture settings, GPS and rights come
// from XMP in iTXt and EXIF in eXIf. For shared fields, unlocalized PNG
// text takes priority, followed by XMP and EXIF. Edits update recognized
// copies and store new extended fields in XMP. LicenseURL is a single
// rights statement mirrored in unlocalized PNG text and XMP.
package png

import (
	"bytes"
	"compress/zlib"
	"context"
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"io"
	"math"
	"strings"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/internal/dimensions"
	"github.com/rabenauge/picsetgo/metadata/internal/packet"
	"github.com/rabenauge/picsetgo/metadata/internal/streamio"
)

const (
	maxTextBytes  = 16 << 20 // applies separately to stored and inflated text payloads
	maxTextChunks = 16 << 10
)

var mappings = [...]struct {
	field   metadata.Field
	keyword string
}{
	{metadata.Title, "Title"},
	{metadata.Authors, "Author"},
	{metadata.Comments, "Comment"},
	{metadata.LicenseURL, "LicenseURL"},
	{metadata.Copyright, "Copyright"},
	{metadata.Description, "Description"},
	{metadata.Software, "Software"},
	{metadata.Keywords, "Keywords"}, // Custom keyword. Every chunk is one literal value.
}

// Adapter edits PNG text, gAMA, pHYs, XMP and eXIf without re-encoding pixels.
type Adapter struct{}

func (Adapter) Capabilities() metadata.Capabilities {
	fields := make(map[metadata.Field]metadata.FieldCapabilities, len(mappings))
	for _, m := range mappings {
		fields[m.field] = metadata.FieldCapabilities{Read: true, Set: true, Add: true, Remove: true, Multiple: true}
	}
	for f, c := range packet.XMPFields() {
		if metadata.ExtendedField(f) {
			fields[f] = c
		}
	}
	for _, f := range []metadata.Field{metadata.PixelAspectRatio, metadata.PixelsPerMeter, metadata.Gamma} {
		fields[f] = metadata.FieldCapabilities{Read: true, Set: true, Remove: true}
	}
	fields[metadata.FrameDuration] = metadata.FieldCapabilities{Read: true, Set: true}
	fields[metadata.LoopCount] = metadata.FieldCapabilities{Read: true, Set: true}
	return metadata.Capabilities{Format: "png", SupportsFrameMetadata: true, SupportedStandards: []string{"PNG", "APNG", "EXIF", "XMP", "ICC"}, SupportsRawMetadata: true, SupportsUnicode: true, CanRead: true, CanWriteICC: true, CanRewriteLosslessly: true, CanSanitize: true, Fields: fields}.Describe()
}

func (a Adapter) ValidatePatch(p metadata.Patch) error {
	if len(p) > maxTextChunks {
		return fmt.Errorf("%w: too many PNG edits", metadata.ErrInvalidPatch)
	}
	count, size := 0, 0
	for _, c := range p {
		if c.Field == metadata.Gamma {
			for _, s := range c.Values {
				if _, ok := gammaValue(s); !ok {
					return fmt.Errorf("%w: PNG gamma must fit a positive 31-bit value scaled by 100000", metadata.ErrInvalidPatch)
				}
			}
			continue
		}
		if physical(c.Field) {
			for _, value := range c.Values {
				if _, _, ok := dimensions.Parse(value, 32); !ok {
					return fmt.Errorf("%w: PNG %s requires two positive 32-bit integers X:Y", metadata.ErrInvalidPatch, c.Field)
				}
			}
			continue
		}
		if len(c.Values) > maxTextChunks-count {
			return fmt.Errorf("%w: too many PNG text values", metadata.ErrInvalidPatch)
		}
		count += len(c.Values)
		// Five bytes follow the keyword in an unlocalized iTXt header.
		overhead := 5
		for _, m := range mappings {
			if m.field == c.Field {
				overhead += len(m.keyword)
				break
			}
		}
		for _, v := range c.Values {
			if metadata.ExtendedField(c.Field) {
				if err := packet.ValidateXMPText(v); err != nil {
					return err
				}
			}
			if len(v) > maxTextBytes-size-overhead {
				return fmt.Errorf("%w: PNG text exceeds %d bytes", metadata.ErrInvalidPatch, maxTextBytes)
			}
			if strings.IndexByte(v, 0) >= 0 {
				return fmt.Errorf("%w: PNG text contains NUL", metadata.ErrInvalidPatch)
			}
			size += len(v) + overhead
		}
	}
	return a.Capabilities().Validate(p)
}

func (Adapter) Read(ctx context.Context, src io.Reader) (*metadata.Metadata, error) {
	data, err := streamio.ReadAll(ctx, src)
	if err != nil {
		return nil, err
	}
	doc, err := parse(ctx, data, true)
	if err != nil {
		return nil, err
	}
	result := &metadata.Metadata{Format: "png", HDR: new(doc.hdr), Technical: new(doc.tech), Width: doc.width, Height: doc.height, Fields: make(metadata.Fields)}
	if doc.profile || doc.srgb || doc.colors.WhitePoint != nil {
		result.Color = new(doc.colors)
	}
	for i, t := range doc.blocks {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		result.Native = append(result.Native, metadata.NativeBlock{
			Standard: "PNG",
			Name:     string(data[t.start+4 : t.start+8]),
			Data:     bytes.Clone(data[t.start+8 : t.end-4]),
		})
		if t.field == "" {
			continue
		}
		switch t.field {
		case metadata.PixelAspectRatio, metadata.PixelsPerMeter, metadata.Gamma:
			result.FieldSources.RecordBlock(i, result.Native[i], metadata.Fields{t.field: {t.value}})
		case metadata.LicenseURL:
			block := result.Native[i]
			block.Source = "LicenseURL"
			result.FieldSources.RecordBlock(i, block, metadata.Fields{t.field: {t.value}})
			if old := result.Fields[t.field]; len(old) != 0 {
				if old[0] != t.value {
					result.Warnings = append(result.Warnings, "PNG: conflicting LicenseURL keywords, using first value")
				}
				continue
			}
		}
		result.Fields[t.field] = append(result.Fields[t.field], t.value)
	}
	for _, mapping := range mappings {
		if mapping.field != metadata.LicenseURL {
			result.FieldSources.Record("PNG", mapping.keyword, metadata.Fields{mapping.field: result.Fields[mapping.field]})
		}
	}
	for _, standard := range []string{"XMP", "EXIF"} {
		for _, pkt := range doc.packets {
			if pkt.standard != standard {
				continue
			}
			if standard == "EXIF" {
				result.Native = append(result.Native, metadata.NativeBlock{Standard: "EXIF", Name: "eXIf", Data: bytes.Clone(pkt.data)})
			}
			src := pkt.source()
			if src.Opaque {
				result.Warnings = append(result.Warnings, "PNG: opaque "+standard+" packet")
				continue
			}
			if standard == "XMP" {
				block := result.Native[pkt.blockIndex]
				block.Standard, block.Source = "XMP", "XML:com.adobe.xmp"
				result.FieldSources.RecordBlock(pkt.blockIndex, block, src.Fields)
			} else {
				i := len(result.Native) - 1
				result.FieldSources.RecordBlock(i, result.Native[i], src.Fields)
			}
			for _, f := range packet.FillMissing(result.Fields, src.Fields) {
				result.Warnings = append(result.Warnings, fmt.Sprintf("PNG: conflicting %s in %s, using first value", f, standard))
			}
		}
	}
	doc.playback(result)
	return result.WithDetails(), nil
}

func (a Adapter) Rewrite(ctx context.Context, src io.Reader, dst io.Writer, p metadata.Patch) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := a.ValidatePatch(p); err != nil {
		return err
	}
	data, err := streamio.ReadAll(ctx, src)
	if err != nil {
		return err
	}
	doc, err := parse(ctx, data, len(p) > 0)
	if err != nil {
		return err
	}
	if len(p) == 0 {
		return streamio.Write(ctx, dst, data)
	}
	p, err = doc.editPlayback(p)
	if err != nil {
		return err
	}
	if len(p) == 0 {
		return streamio.Write(ctx, dst, data)
	}
	if doc.srgb {
		for _, c := range p {
			if c.Field == metadata.ColorSpace && c.Op == metadata.Set && c.Values[0] != "1" {
				return fmt.Errorf("%w: PNG colorSpace conflicts with sRGB", metadata.ErrUnsupported)
			}
		}
	}
	regular, photo, sources, err := doc.splitPatch(ctx, p)
	if err != nil {
		return err
	}
	p = regular
	if len(photo) > 0 {
		data, err = doc.rewritePhotos(ctx, data, photo, sources)
		if err != nil {
			return err
		}
		doc, err = parse(ctx, data, false)
		if err != nil {
			return err
		}
	}

	// Add keeps existing chunks in place, including their encoding. Only Set
	// and Remove discard old chunks. Later operations see earlier patch values.
	discard := map[metadata.Field]bool{}
	additions := metadata.Fields{}
	for _, c := range p {
		// Both representations share a single pHYs chunk.
		if physical(c.Field) && c.Op == metadata.Set {
			for _, f := range []metadata.Field{metadata.PixelAspectRatio, metadata.PixelsPerMeter} {
				discard[f] = true
				delete(additions, f)
			}
		}
		if c.Op != metadata.Add {
			discard[c.Field] = true
			delete(additions, c.Field)
		}
		additions[c.Field] = append(additions[c.Field], c.Values...)
	}
	phys := physicalChunk(additions)
	if v := additions[metadata.Gamma]; len(v) > 0 {
		n, _ := gammaValue(v[0])
		if doc.profile || doc.srgb && n != 45455 {
			return fmt.Errorf("%w: PNG gamma conflicts with an existing color declaration", metadata.ErrUnsupported)
		}
		gamma := binary.BigEndian.AppendUint32(nil, 4)
		gamma = append(gamma, "gAMA"...)
		gamma = binary.BigEndian.AppendUint32(gamma, n)
		gamma = binary.BigEndian.AppendUint32(gamma, crc32.ChecksumIEEE(gamma[4:]))
		phys = append(gamma, phys...)
	}
	totalSize := len(data) + len(phys)
	var stored, inflated, count int
	for _, t := range doc.blocks {
		if discard[t.field] {
			totalSize -= t.end - t.start
			continue
		}
		if physical(t.field) || t.field == metadata.Gamma {
			continue
		}
		stored += t.end - t.start - 12
		inflated += t.inflated
		count++
	}
	for _, m := range mappings {
		for _, v := range additions[m.field] {
			size := len(m.keyword) + 5 + len(v)
			stored += size
			inflated += size
			totalSize += 12 + size
			count++
		}
	}
	if count > maxTextChunks || stored > maxTextBytes || inflated > maxTextBytes || totalSize > imagelimit.MaxBytes {
		return fmt.Errorf("%w: rewritten PNG exceeds size or text limits", metadata.ErrInvalidPatch)
	}

	// Validate the entire source and result size before touching dst.
	start := 0
	if len(phys) > 0 {
		start = 8 + 12 + 13 // Signature and IHDR. pHYs must precede IDAT.
		if err := streamio.Write(ctx, dst, data[:start]); err != nil {
			return err
		}
		if err := streamio.Write(ctx, dst, phys); err != nil {
			return err
		}
	}
	for _, t := range doc.blocks {
		if discard[t.field] {
			if err := streamio.Write(ctx, dst, data[start:t.start]); err != nil {
				return err
			}
			start = t.end
		}
	}
	end := len(data) - 12 // IEND has an empty payload.
	if err := streamio.Write(ctx, dst, data[start:end]); err != nil {
		return err
	}
	for _, m := range mappings {
		for _, v := range additions[m.field] {
			if err := ctx.Err(); err != nil {
				return err
			}
			size := len(m.keyword) + 5 + len(v)
			b := make([]byte, 0, 12+size)
			b = binary.BigEndian.AppendUint32(b, uint32(size))
			b = append(b, "iTXt"...)
			b = append(b, m.keyword...)
			b = append(b, 0, 0, 0, 0, 0)
			b = append(b, v...)
			b = binary.BigEndian.AppendUint32(b, crc32.ChecksumIEEE(b[4:]))
			if err := streamio.Write(ctx, dst, b); err != nil {
				return err
			}
		}
	}
	return streamio.Write(ctx, dst, data[end:])
}

// PNG stores file gamma in units of 1/100000.
func gammaValue(s string) (uint32, bool) {
	v, ok := metadata.Number(s)
	n := math.Round(v * 100000)
	if !ok || n < 1 || n > math.MaxInt32 {
		return 0, false
	}
	return uint32(n), true
}

func physical(f metadata.Field) bool {
	return f == metadata.PixelAspectRatio || f == metadata.PixelsPerMeter
}

func physicalChunk(values metadata.Fields) []byte {
	for _, field := range []metadata.Field{metadata.PixelAspectRatio, metadata.PixelsPerMeter} {
		if len(values[field]) == 0 {
			continue
		}
		x, y, _ := dimensions.Parse(values[field][0], 32)
		var b [21]byte
		b[3] = 9
		copy(b[4:], "pHYs")
		if field == metadata.PixelAspectRatio {
			x, y = y, x
		} else {
			b[16] = 1
		}
		binary.BigEndian.PutUint32(b[8:], x)
		binary.BigEndian.PutUint32(b[12:], y)
		binary.BigEndian.PutUint32(b[17:], crc32.ChecksumIEEE(b[4:17]))
		return b[:]
	}
	return nil
}

func (Adapter) RewriteICC(ctx context.Context, src io.Reader, dst io.Writer, profile []byte) error {
	data, err := streamio.ReadAll(ctx, src)
	if err != nil {
		return err
	}
	doc, err := parse(ctx, data, false)
	if err != nil {
		return err
	}
	var chunk []byte
	if profile != nil {
		if err := metadata.ValidateICCProfile(profile, doc.tech.ColorModel); err != nil {
			return err
		}
		if doc.srgb || doc.colors.CICP != nil {
			return fmt.Errorf("%w: PNG has an explicit sRGB or cICP declaration", metadata.ErrUnsupported)
		}
		var buf bytes.Buffer
		buf.WriteString("\x00\x00\x00\x00iCCPICC Profile\x00\x00")
		z := zlib.NewWriter(&buf)
		if _, err = z.Write(profile); err != nil {
			return err
		}
		if err = z.Close(); err != nil {
			return err
		}
		chunk = buf.Bytes()
		binary.BigEndian.PutUint32(chunk, uint32(len(chunk)-8))
		chunk = binary.BigEndian.AppendUint32(chunk, crc32.ChecksumIEEE(chunk[4:]))
	}
	start, end := doc.iccStart, doc.iccEnd
	if start == 0 {
		start, end = 33, 33
	} // Immediately after IHDR.
	if len(data)-(end-start)+len(chunk) > imagelimit.MaxBytes {
		return fmt.Errorf("%w: PNG size limit", metadata.ErrUnsupported)
	}
	for _, part := range [][]byte{data[:start], chunk, data[end:]} {
		if err := streamio.Write(ctx, dst, part); err != nil {
			return err
		}
	}
	return nil
}
