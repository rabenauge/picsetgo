// Package webp reads and edits timing, global EXIF and XMP in still and animated
// WebP containers under the registry key "webp". [Adapter] inspects VP8
// and VP8L image properties and exposes native ICC profiles. Metadata edits
// preserve the encoded image, alpha and animation frame payloads.
package webp

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/internal/animation"
	"github.com/rabenauge/picsetgo/metadata/internal/packet"
	"github.com/rabenauge/picsetgo/metadata/internal/streamio"
)

const (
	xmpKind     = "XMP "
	exifKind    = "EXIF"
	exifPrefix  = "Exif\x00\x00"
	maxMetadata = 16 << 20 // Aggregate ICC, EXIF and XMP payloads.
	maxChanges  = 16 << 10
)

// Adapter updates existing copies of a field. NewFieldStandard defaults
// to "XMP". Set it to "EXIF" for new fields representable in EXIF.
type Adapter struct {
	NewFieldStandard string
}

func (Adapter) Capabilities() metadata.Capabilities {
	fields := packet.XMPFields()
	fields[metadata.FrameDuration] = metadata.FieldCapabilities{Read: true, Set: true}
	fields[metadata.LoopCount] = metadata.FieldCapabilities{Read: true, Set: true}
	return metadata.Capabilities{Format: "webp", SupportsFrameMetadata: true, SupportedStandards: []string{"WebP", "EXIF", "XMP", "ICC"}, SupportsRawMetadata: true, SupportsUnicode: true, CanRead: true, CanWriteICC: true, CanRewriteLosslessly: true, CanSanitize: true, Fields: fields}.Describe()
}

func (a Adapter) ValidatePatch(p metadata.Patch) error {
	switch a.NewFieldStandard {
	case "", "XMP", "EXIF":
	default:
		return fmt.Errorf("%w: WebP metadata standard %q", metadata.ErrUnsupported, a.NewFieldStandard)
	}
	return packet.ValidateTextPatch(a.Capabilities(), p, maxChanges, maxMetadata)
}

type textPacket struct {
	data        []byte
	fields      metadata.Fields
	duplicate   bool
	unsupported error
}

type packets struct {
	byKind map[string]*textPacket
	size   int
}

func decodePacket(kind string, data []byte) (fields metadata.Fields, err error) {
	switch kind {
	case exifKind:
		fields, err = packet.ParseEXIF(bytes.TrimPrefix(data, []byte(exifPrefix)), maxMetadata)
	case xmpKind:
		if packet.WideXMP(data) {
			err = fmt.Errorf("%w: WebP UTF-16/32 XMP is available as native data", metadata.ErrUnsupported)
		} else {
			fields, err = packet.ParseXMP(data, maxMetadata)
		}
	}
	return fields, err
}

// RIFF permits readers to use the first EXIF/XMP chunk of each kind. Keep
// later occurrences available as native data without merging shadowed fields.
func readPackets(ctx context.Context, d *container) (packets, error) {
	ps := packets{byKind: make(map[string]*textPacket)}
	for _, ch := range d.chunks {
		if err := ctx.Err(); err != nil {
			return ps, err
		}
		switch ch.kind {
		case exifKind, xmpKind, "ICCP":
		default:
			continue
		}
		if len(ch.data) > maxMetadata-ps.size {
			return ps, fmt.Errorf("%w: WebP metadata exceeds 16 MiB", metadata.ErrUnsupported)
		}
		ps.size += len(ch.data)
		if ch.kind == "ICCP" {
			continue
		}
		if first := ps.byKind[ch.kind]; first != nil {
			first.duplicate = true
			continue
		}
		fields, err := decodePacket(ch.kind, ch.data)
		if err != nil && !errors.Is(err, metadata.ErrUnsupported) {
			return ps, fmt.Errorf("WebP %s: %w", ch.kind, err)
		}
		ps.byKind[ch.kind] = &textPacket{data: ch.data, fields: fields, unsupported: err}
	}
	return ps, nil
}

func (Adapter) Read(ctx context.Context, src io.Reader) (*metadata.Metadata, error) {
	data, err := streamio.ReadAll(ctx, src)
	if err != nil {
		return nil, err
	}
	d, err := parseContainer(ctx, data)
	if err != nil {
		return nil, err
	}
	ps, err := readPackets(ctx, d)
	if err != nil {
		return nil, err
	}
	tech := &metadata.TechnicalMetadata{FileSize: int64(len(data)), ByteOrder: "little", Lossless: new(!d.vp8), HasAlpha: new(d.alpha), ColorModel: "RGB", Compression: "VP8L"}
	if d.vp8 {
		tech.Compression = "VP8"
		tech.ColorModel = "YCbCr"
		if d.vp8l {
			tech.Compression = "VP8/VP8L"
			tech.ColorModel = ""
		}
	}
	channels := 3
	if d.alpha {
		channels++
		if tech.ColorModel != "" {
			tech.ColorModel += "A"
		}
	}
	tech.SetChannels(channels, 8)
	m := &metadata.Metadata{Technical: tech, Format: "webp", Width: d.width, Height: d.height, Fields: metadata.Fields{}}
	for _, ch := range d.chunks {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		var standard string
		switch ch.kind {
		case "VP8X", "VP8L", "VP8 ":
			if m.Variant == "" || ch.kind == "VP8X" {
				m.Variant = strings.TrimSpace(ch.kind)
			}
			continue
		case exifKind:
			standard = "EXIF"
		case xmpKind:
			standard = "XMP"
		case "ICCP":
			standard = "ICC"
		default:
			continue
		}
		m.Native = append(m.Native, metadata.NativeBlock{Standard: standard, Name: ch.kind, Data: bytes.Clone(ch.data)})
	}
	for _, kind := range []string{xmpKind, exifKind} {
		s := ps.byKind[kind]
		if s == nil {
			continue
		}
		if s.duplicate {
			m.Warnings = append(m.Warnings, fmt.Sprintf("WebP: repeated %q chunks; using the first", kind))
		}
		if s.unsupported != nil {
			m.Warnings = append(m.Warnings, s.unsupported.Error())
			continue
		}
		i := slices.IndexFunc(m.Native, func(b metadata.NativeBlock) bool { return b.Name == kind })
		m.FieldSources.RecordBlock(i, m.Native[i], s.fields)
		for _, field := range packet.FillMissing(m.Fields, s.fields) {
			m.Warnings = append(m.Warnings, fmt.Sprintf("WebP: conflicting %s in XMP and EXIF; using XMP", field))
		}
	}
	// Later chunks can explain a discrepancy but never supply missing fields.
	seen := map[string]bool{}
	for i, b := range m.Native {
		if seen[b.Name] {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			if fields, err := decodePacket(b.Name, b.Data); err == nil {
				m.FieldSources.RecordBlock(i, b, fields)
			}
		}
		seen[b.Name] = true
	}
	if b := d.animation; b != nil {
		a := &metadata.AnimationMetadata{LoopCount: new(uint32(binary.LittleEndian.Uint16(b[4:]))), BackgroundColor: fmt.Sprintf("#%02x%02x%02x%02x", b[2], b[1], b[0], b[3])}
		for _, h := range d.frames {
			a.FrameMetadata = append(a.FrameMetadata, metadata.AnimationFrameMetadata{Width: 1 + little24(h[6:]), Height: 1 + little24(h[9:]), Ticks: uint32(little24(h[12:])), TimeBase: 1000})
			a.FrameOffsets = append(a.FrameOffsets, metadata.FrameOffset{X: 2 * little24(h), Y: 2 * little24(h[3:])})
			a.DisposalMethods = append(a.DisposalMethods, []string{"none", "background"}[h[15]&1])
			a.BlendModes = append(a.BlendModes, []string{"over", "source"}[h[15]>>1&1])
		}
		animation.Finish(m, a)
	}
	return m.WithDetails(), nil
}

// Resolve destinations before applying any changes. A field created during
// the patch retains its destination for later operations in the same patch.
func (a Adapter) edit(ps packets, p metadata.Patch) (map[string][]byte, error) {
	preferred := xmpKind
	if a.NewFieldStandard == "EXIF" {
		preferred = exifKind
	}
	pending := map[string]metadata.Patch{}
	created := map[metadata.Field]bool{}
	for _, change := range p {
		found := false
		for _, kind := range []string{xmpKind, exifKind} {
			s := ps.byKind[kind]
			if s == nil || (kind == exifKind && !packet.SupportsEXIFField(change.Field)) {
				continue
			}
			if s.duplicate || s.unsupported != nil {
				return nil, fmt.Errorf("%w: ambiguous or unsupported WebP %q source for %s", metadata.ErrUnsupported, kind, change.Field)
			}
			if _, ok := s.fields[change.Field]; ok {
				pending[kind] = append(pending[kind], change)
				found = true
			}
		}
		if !found && (change.Op != metadata.Remove || created[change.Field]) {
			dest := preferred
			if metadata.ExtendedField(change.Field) && !packet.SupportsEXIFField(change.Field) {
				dest = xmpKind
			}
			pending[dest] = append(pending[dest], change)
			created[change.Field] = true
		}
	}
	edits := map[string][]byte{}
	size := ps.size
	for _, kind := range []string{exifKind, xmpKind} {
		changes := pending[kind]
		if len(changes) == 0 {
			continue
		}
		var original, next []byte
		if s := ps.byKind[kind]; s != nil {
			original = s.data
		} else {
			final, err := a.Capabilities().Apply(nil, changes)
			if err != nil {
				return nil, err
			}
			if len(final) == 0 {
				continue
			}
		}
		var err error
		switch kind {
		case exifKind:
			tiff := bytes.TrimPrefix(original, []byte(exifPrefix))
			next, err = packet.RewriteEXIF(tiff, changes, maxMetadata)
			if err == nil && len(tiff) != len(original) {
				next = append([]byte(exifPrefix), next...)
			}
		case xmpKind:
			next, err = packet.RewriteXMP(original, changes, maxMetadata)
		}
		if err != nil {
			return nil, fmt.Errorf("WebP %s edit: %w", kind, err)
		}
		if !bytes.Equal(original, next) {
			edits[kind] = next
			size += len(next) - len(original)
		}
	}
	if size > maxMetadata {
		return nil, fmt.Errorf("%w: rewritten WebP metadata exceeds 16 MiB", metadata.ErrUnsupported)
	}
	return edits, nil
}

func encodeChunk(kind string, data []byte) []byte {
	b := make([]byte, 8+len(data)+len(data)%2)
	copy(b, kind)
	binary.LittleEndian.PutUint32(b[4:8], uint32(len(data)))
	copy(b[8:], data)
	return b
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
	d, err := parseContainer(ctx, data)
	if err != nil {
		return err
	}
	ps, err := readPackets(ctx, d)
	if err != nil {
		return err
	}
	timing, err := animation.Split(p, "webp", len(d.frames))
	if err != nil {
		return err
	}
	if timing.Loop != nil {
		binary.LittleEndian.PutUint16(d.animation[4:], uint16(*timing.Loop))
	}
	for i, t := range timing.Frames {
		h := d.frames[i]
		h[12], h[13], h[14] = byte(t.Ticks), byte(t.Ticks>>8), byte(t.Ticks>>16)
	}
	edits, err := a.edit(ps, timing.Other)
	if err != nil {
		return err
	}
	if len(edits) == 0 {
		return streamio.Write(ctx, dst, data)
	}
	return d.write(ctx, dst, edits)
}

func (d *container) write(ctx context.Context, dst io.Writer, edits map[string][]byte) error {
	profile, changeICC := edits["ICCP"]
	var flags byte
	if profile != nil {
		flags = 32
	}
	removed := 0
	var parts [][]byte
	ext, insertAt := -1, 0
	for _, ch := range d.chunks {
		if ch.kind == "VP8X" {
			ext = len(parts)
		}
		if changeICC && ch.kind == "ICCP" {
			removed++
			continue
		}
		b := ch.raw
		if v, ok := edits[ch.kind]; ok {
			b = encodeChunk(ch.kind, v)
			delete(edits, ch.kind)
		}
		parts = append(parts, b)
		switch ch.kind {
		case "VP8X", "ICCP", "VP8 ", "VP8L", "ALPH", "ANIM", "ANMF", exifKind, xmpKind:
			insertAt = len(parts)
		}
	}
	var additions [][]byte
	for _, kind := range []string{exifKind, xmpKind} {
		if v, ok := edits[kind]; ok {
			additions = append(additions, encodeChunk(kind, v))
			if kind == exifKind {
				flags |= 8
			} else {
				flags |= 4
			}
		}
	}
	added := len(additions) - removed
	if changeICC && ext >= 0 && profile == nil {
		parts[ext] = bytes.Clone(parts[ext])
		parts[ext][8] &^= 32
	}
	if flags != 0 {
		if ext < 0 {
			if d.alpha {
				flags |= 16
			}
			w, h := d.width-1, d.height-1
			x := []byte{flags, 0, 0, 0, byte(w), byte(w >> 8), byte(w >> 16), byte(h), byte(h >> 8), byte(h >> 16)}
			parts = slices.Insert(parts, 0, encodeChunk("VP8X", x))
			ext = 0
			insertAt++
			added++
		} else {
			parts[ext] = bytes.Clone(parts[ext])
			parts[ext][8] |= flags
		}
		parts = slices.Insert(parts, insertAt, additions...)
		if profile != nil {
			parts = slices.Insert(parts, ext+1, encodeChunk("ICCP", profile))
			added++
		}
	}
	var size int64 = 4
	for _, b := range parts {
		size += int64(len(b))
	}
	if size+8+int64(len(d.trailer)) > imagelimit.MaxBytes || d.chunkCount+added > maxChunks {
		return fmt.Errorf("%w: rewritten WebP exceeds container limit", metadata.ErrUnsupported)
	}
	header := []byte("RIFF\x00\x00\x00\x00WEBP")
	binary.LittleEndian.PutUint32(header[4:8], uint32(size))
	if err := streamio.Write(ctx, dst, header); err != nil {
		return err
	}
	for _, b := range parts {
		if err := streamio.Write(ctx, dst, b); err != nil {
			return err
		}
	}
	return streamio.Write(ctx, dst, d.trailer)
}

func (Adapter) RewriteICC(ctx context.Context, src io.Reader, dst io.Writer, profile []byte) error {
	if profile != nil {
		if err := metadata.ValidateICCProfile(profile, "RGB"); err != nil {
			return err
		}
	}
	data, err := streamio.ReadAll(ctx, src)
	if err != nil {
		return err
	}
	d, err := parseContainer(ctx, data)
	if err != nil {
		return err
	}
	ps, err := readPackets(ctx, d)
	if err != nil {
		return err
	}
	for _, ch := range d.chunks {
		if ch.kind == "ICCP" {
			ps.size -= len(ch.data)
		}
	}
	if len(profile) > maxMetadata-ps.size {
		return fmt.Errorf("%w: WebP metadata exceeds 16 MiB", metadata.ErrUnsupported)
	}
	return d.write(ctx, dst, map[string][]byte{"ICCP": profile})
}
