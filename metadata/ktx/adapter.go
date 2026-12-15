// Package ktx inspects texture layouts and rewrites key/value metadata
// without decoding mipmap levels. Register the zero-value [Adapter] for
// "ktx1" and a second adapter with Version set to [Version2] for "ktx2".
//
// Both versions support [Orientation]. KTX2 also supports [Swizzle] and
// the software field. Use [Adapter.WithTextKeys] and [Key] for named vendor
// text fields or [Adapter.RewriteKeys] for arbitrary vendor bytes.
package ktx

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/internal/packet"
	"github.com/rabenauge/picsetgo/metadata/internal/streamio"
)

// Version selects the container layout and registry key for an [Adapter].
type Version uint8

const (
	Version1 Version = 1
	Version2 Version = 2
)

const (
	// Orientation describes the logical axes in the version's native syntax.
	Orientation metadata.Field = "orientation"
	// Swizzle describes the four output channels in a KTX2 texture.
	Swizzle metadata.Field = "swizzle"
)

const keyPrefix = "ktx:"

// Key identifies a vendor key registered as text with WithTextKeys.
func Key(name string) metadata.Field { return metadata.Field(keyPrefix + name) }

// Adapter is a KTX metadata reader and writer. The zero value handles KTX1.
type Adapter struct {
	Version  Version
	textKeys []string
}

// WithTextKeys returns an adapter that exposes the specified vendor keys as
// independent text fields. Use RewriteKeys to work with arbitrary vendor bytes.
func (a Adapter) WithTextKeys(keys ...string) (Adapter, error) {
	if len(keys) > maxKeys || len(a.textKeys) > maxKeys-len(keys) {
		return Adapter{}, fmt.Errorf("%w: too many KTX text keys", metadata.ErrInvalidPatch)
	}
	size := 0
	for _, key := range a.textKeys {
		size += len(key)
	}
	for _, key := range keys {
		if len(key) > maxMetadataBytes-size || !vendorKey(key) {
			return Adapter{}, fmt.Errorf("%w: invalid, oversized or reserved KTX text key", metadata.ErrInvalidPatch)
		}
		size += len(key)
	}
	a.textKeys = append(slices.Clone(a.textKeys), keys...)
	return a, nil
}

func (a Adapter) version() Version {
	if a.Version == 0 {
		return Version1
	}
	return a.Version
}

func (a Adapter) Capabilities() metadata.Capabilities {
	version := a.version()
	if version != Version1 && version != Version2 {
		return metadata.Capabilities{}
	}
	c := metadata.Capabilities{
		Format: fmt.Sprintf("ktx%d", version), SupportedStandards: []string{fmt.Sprintf("KTX%d", version)}, SupportsRawMetadata: true, SupportsCustomFields: true, SupportsUnicode: true, CanRead: true, CanRewriteLosslessly: true, CanSanitize: true,
		Fields: make(map[metadata.Field]metadata.FieldCapabilities),
	}
	edit := metadata.FieldCapabilities{Read: true, Set: true, Remove: true}
	c.Fields[Orientation] = edit
	if version == Version2 {
		c.Fields[Swizzle], c.Fields[metadata.Software] = edit, edit
	}
	for _, key := range a.textKeys {
		c.Fields[Key(key)] = edit
	}
	return c.Describe()
}

func fieldKey(f metadata.Field) string {
	switch f {
	case Orientation:
		return orientationKey
	case Swizzle:
		return swizzleKey
	case metadata.Software:
		return writerKey
	default:
		return strings.TrimPrefix(string(f), keyPrefix)
	}
}

func (a Adapter) ValidatePatch(p metadata.Patch) error {
	if len(p) > maxKeys {
		return fmt.Errorf("%w: too many KTX field operations", metadata.ErrInvalidPatch)
	}
	if err := a.Capabilities().Validate(p); err != nil {
		return err
	}
	size := 0
	for _, change := range p {
		if change.Op == metadata.Remove {
			continue
		}
		value := change.Values[0]
		key := fieldKey(change.Field)
		if len(key)+2 > maxMetadataBytes-size || len(value) > maxMetadataBytes-size-len(key)-2 || !validText(value) {
			return fmt.Errorf("%w: KTX text exceeds limit or includes a BOM or NUL", metadata.ErrInvalidPatch)
		}
		size += len(key) + len(value) + 2
		switch change.Field {
		case Orientation:
			if !validOrientation(a.version(), value, 0, false) {
				return fmt.Errorf("%w: invalid KTX orientation", metadata.ErrInvalidPatch)
			}
		case Swizzle:
			if !validSwizzle(value) {
				return fmt.Errorf("%w: invalid KTX swizzle", metadata.ErrInvalidPatch)
			}
		case metadata.Software:
			if strings.TrimSpace(value) == "" {
				return fmt.Errorf("%w: KTXwriter requires a tool name", metadata.ErrInvalidPatch)
			}
		}
	}
	return nil
}

func (a Adapter) Read(ctx context.Context, src io.Reader) (*metadata.Metadata, error) {
	d, err := readDocument(ctx, src, a.version())
	if err != nil {
		return nil, err
	}
	caps := a.Capabilities()
	fieldKeys := make(map[string]metadata.Field, len(caps.Fields))
	for f := range caps.Fields {
		fieldKeys[fieldKey(f)] = f
	}
	standard := fmt.Sprintf("KTX%d", d.version)
	m := &metadata.Metadata{
		Format: caps.Format, Variant: standard, Width: d.width, Height: d.height,
		HDR: d.samples(), Technical: d.technical(), Texture: &d.texture, Fields: make(metadata.Fields),
	}
	d.describeFormat()
	if d.version == Version2 {
		// KHR_DF primaries and transfer numbers differ from CICP.
		b := d.prefix[d.dfdStart:]
		prim := map[byte]uint16{1: 1, 4: 9, 10: 12}[b[13]]
		transfer := map[byte]uint16{1: 8, 2: 13, 3: 1, 8: 18, 9: 18, 10: 16, 11: 16, 12: 17, 19: 18, 20: 18}[b[14]]
		if prim != 0 || transfer != 0 {
			m.Color = &metadata.ColorMetadata{}
			m.Color.SetEncoding(prim, transfer)
		}
	}
	seen := make(map[string]bool)
	for _, key := range d.keys {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		m.Native = append(m.Native, metadata.NativeBlock{Standard: standard, Name: key.name, Data: bytes.Clone(key.value)})
		value, ok := textValue(key.value)
		if ok {
			if d.texture.KeyValueMetadata == nil {
				d.texture.KeyValueMetadata = make(map[string][]string)
			}
			values := d.texture.KeyValueMetadata
			values[key.name] = append(values[key.name], value)
		}
		f, known := fieldKeys[key.name]
		if known && ok {
			i := len(m.Native) - 1
			m.FieldSources.RecordBlock(i, m.Native[i], metadata.Fields{f: {value}})
		}
		if known && !seen[key.name] {
			if ok {
				m.Fields[f] = []string{value}
			} else {
				m.Warnings = append(m.Warnings, fmt.Sprintf("KTX %q is available as raw bytes", key.name))
			}
		} else if known {
			delete(m.Fields, f)
			m.Warnings = append(m.Warnings, fmt.Sprintf("duplicate KTX1 key %q is available as raw bytes", key.name))
		}
		seen[key.name] = true
	}
	if d.version == Version2 {
		m.Native = append(m.Native, metadata.NativeBlock{
			Standard: "Khronos Data Format Descriptor", Name: "DFD", Data: bytes.Clone(d.prefix[d.dfdStart:]),
		})
	}
	if swizzle := d.texture.KeyValueMetadata["KTXswizzle"]; len(swizzle) == 1 && validSwizzle(swizzle[0]) {
		d.texture.Swizzle = swizzle[0]
	}
	return m.WithDetails(), ctx.Err()
}

func (a Adapter) Rewrite(ctx context.Context, src io.Reader, dst io.Writer, p metadata.Patch) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := a.ValidatePatch(p); err != nil {
		return err
	}
	edits := make([]keyEdit, 0, len(p))
	for _, change := range p {
		e := keyEdit{
			key: fieldKey(change.Field), remove: change.Op == metadata.Remove,
			text: strings.HasPrefix(string(change.Field), keyPrefix),
		}
		if !e.remove {
			e.value = append([]byte(change.Values[0]), 0)
		}
		edits = append(edits, e)
	}
	return a.rewrite(ctx, src, dst, edits)
}

// KeyChange sets an opaque value or removes a vendor key. An empty value with
// Set stores a present key with zero value bytes.
type KeyChange struct {
	Op    metadata.Operation
	Key   string
	Value []byte
}

// RewriteKeys edits arbitrary vendor key/value bytes. The reserved KTX
// namespace is available through the supported typed fields in Rewrite.
func (a Adapter) RewriteKeys(ctx context.Context, src io.Reader, dst io.Writer, p []KeyChange) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if len(p) > maxKeys {
		return fmt.Errorf("%w: too many KTX key operations", metadata.ErrInvalidPatch)
	}
	edits := make([]keyEdit, 0, len(p))
	size := 0
	for _, c := range p {
		if len(c.Key)+1 > maxMetadataBytes-size || len(c.Value) > maxMetadataBytes-size-len(c.Key)-1 || !vendorKey(c.Key) {
			return fmt.Errorf("%w: invalid, oversized or reserved KTX vendor key/value", metadata.ErrInvalidPatch)
		}
		if c.Op != metadata.Set && (c.Op != metadata.Remove || len(c.Value) != 0) {
			return fmt.Errorf("%w: KTX keys support Set and Remove", metadata.ErrInvalidPatch)
		}
		size += len(c.Key) + len(c.Value) + 1
		edits = append(edits, keyEdit{key: c.Key, value: c.Value, remove: c.Op == metadata.Remove})
	}
	return a.rewrite(ctx, src, dst, edits)
}

func (a Adapter) rewrite(ctx context.Context, src io.Reader, dst io.Writer, edits []keyEdit) error {
	data, d, err := validateSource(ctx, src, a.version())
	if err != nil {
		return err
	}
	keys, err := d.applyEdits(edits)
	if err != nil {
		return err
	}
	if keys == nil {
		return streamio.Write(ctx, dst, data)
	}
	return d.writeKeys(ctx, dst, data, keys)
}

func (d *document) writeKeys(ctx context.Context, dst io.Writer, data []byte, keys []keyValue) error {
	kvd, err := d.encodeKeys(keys)
	if err != nil {
		return err
	}
	prefix := bytes.Clone(d.prefix)
	var parts [][]byte
	if d.version == Version1 {
		d.order.PutUint32(prefix[60:], uint32(len(kvd)))
		parts = [][]byte{prefix, kvd, data[len(prefix)+d.keyBytes:]}
	} else {
		parts, err = d.rewrite2(data, prefix, kvd)
		if err != nil {
			return err
		}
	}
	total := 0
	for _, part := range parts {
		if len(part) > imagelimit.MaxBytes-total {
			return fmt.Errorf("%w: rewritten KTX exceeds file size limit", metadata.ErrUnsupported)
		}
		total += len(part)
	}
	for _, part := range parts {
		if err := streamio.Write(ctx, dst, part); err != nil {
			return err
		}
	}
	return nil
}

func (d *document) rewrite2(data, prefix, kvd []byte) ([][]byte, error) {
	if d.scheme > 3 || d.alignment == 0 {
		return nil, fmt.Errorf("%w: KTX2 layout cannot be realigned for writing", metadata.ErrUnsupported)
	}
	kvdOffset := 0
	if len(kvd) != 0 {
		kvdOffset = len(prefix)
	}
	little.PutUint32(prefix[56:], uint32(kvdOffset))
	little.PutUint32(prefix[60:], uint32(len(kvd)))
	parts := [][]byte{prefix, kvd}
	pos := len(prefix) + len(kvd)
	place := func(section span, alignment int) int {
		start := align(pos, alignment)
		if start != pos {
			parts = append(parts, make([]byte, start-pos))
		}
		parts = append(parts, data[section.offset:section.end()])
		pos = start + int(section.length)
		return start
	}
	if d.sgd.length != 0 {
		little.PutUint64(prefix[64:], uint64(place(d.sgd, 8)))
	}
	for i := len(d.levels) - 1; i >= 0; i-- {
		little.PutUint64(prefix[headerSize2+levelIndexSize*i:], uint64(place(d.levels[i], d.alignment)))
	}
	parts = append(parts, data[d.levels[0].end():])
	return parts, nil
}

// Sanitize filters every matching key, including repeated vendor keys in KTX1.
func (a Adapter) Sanitize(ctx context.Context, src io.Reader, dst io.Writer, p metadata.Privacy) error {
	if err := p.Validate(); err != nil {
		return err
	}
	data, d, err := validateSource(ctx, src, a.version())
	if err != nil {
		return err
	}
	keys := slices.DeleteFunc(d.keys, func(k keyValue) bool {
		name := k.name[strings.LastIndexAny(k.name, ".:/")+1:]
		switch k.name {
		case orientationKey, swizzleKey, "KTXcubemapIncomplete", "KTXglFormat", "KTXdxgiFormat__", "KTXmetalPixelFormat", "KTXanimData":
			return false
		case writerParams:
			return p.Removes(metadata.RemoveHistory)
		}
		if strings.EqualFold(name, "copyright") && p&metadata.KeepCopyright != 0 {
			return false
		}
		return p.Removes(metadata.StripMetadata) || packet.PrivateName(name, p)
	})
	if len(keys) == len(d.keys) {
		return streamio.Write(ctx, dst, data)
	}
	return d.writeKeys(ctx, dst, data, keys)
}

// Interpret only declared, uncompressed sample layouts. Block-compressed
// textures keep their original identifiers and block sizes in Texture.
func (d *document) technical() *metadata.TechnicalMetadata {
	x := d.texture
	t := &metadata.TechnicalMetadata{FormatVersion: fmt.Sprint(d.version)}
	if d.version == Version1 {
		switch x.GLBaseInternalFormat {
		case 0x1907:
			t.ColorModel = "RGB"
			t.HasAlpha = new(false)
		case 0x1908:
			t.ColorModel = "RGBA"
			t.HasAlpha = new(true)
		}
		switch x.GLType {
		case 0x1400, 0x1401, 0x1402, 0x1403, 0x1404, 0x1405, 0x1406, 0x140b:
			if t.ColorModel != "" {
				t.SetChannels(len(t.ColorModel), int(x.TypeSize)*8)
			}
		}
		if x.GLType != 0 {
			t.Compression = "None"
			t.Lossless = new(true)
		}
	} else if x.BlockWidth == 1 && x.BlockHeight == 1 && x.BlockDepth == 1 && x.BytesPerBlock > 0 {
		t.BitsPerPixel = int(x.BytesPerBlock) * 8
		if d.rgbaChannels == 7 || d.rgbaChannels == 15 {
			t.ColorModel = "RGB"
			t.HasAlpha = new(d.rgbaChannels == 15)
			if *t.HasAlpha {
				t.ColorModel = "RGBA"
			}
			t.ChannelCount = len(t.ColorModel)
		}
	}
	return t
}

// Use the GL type or Vulkan format even when the pixel decoder has no
// implementation for the declared layout.
func (d *document) samples() *metadata.HDRMetadata {
	var h metadata.HDRMetadata
	if d.version == Version1 {
		switch d.texture.GLType {
		case 0x1400, 0x1401, 0x1402, 0x1403, 0x1404, 0x1405:
			h.SampleType = metadata.SampleInteger
		case 0x1406, 0x140A:
			h.SampleType = metadata.SampleFloat
		case 0x140B:
			h.SampleType = metadata.SampleHalfFloat
		}
	} else {
		id := *d.texture.VKFormat
		switch id {
		case 76, 83, 90, 97: // R16 through RGBA16 SFLOAT
			h.SampleType = metadata.SampleHalfFloat
		case 100, 103, 106, 109, 112, 115, 118, 121, 122, 126:
			h.SampleType = metadata.SampleFloat
		case 123: // E5B9G9R9_UFLOAT_PACK32
			h.SampleType = metadata.SampleSharedExponent
		case 130: // D32_SFLOAT_S8_UINT
			h.SampleType = metadata.SampleMixed
		default:
			if id > 0 && id < 130 {
				h.SampleType = metadata.SampleInteger
			}
		}
	}
	if h.SampleType == "" {
		return nil
	}
	return &h
}
