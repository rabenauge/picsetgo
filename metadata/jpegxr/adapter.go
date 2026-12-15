// Package jpegxr reads and edits JPEG XR, Windows Media Photo and HD Photo
// metadata under the registry key "jpegxr". [Adapter] selects one page,
// starting at zero. It handles native UTF-8 directory tags, EXIF and XMP
// while preserving the encoded image and any separate alpha stream.
package jpegxr

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/rabenauge/picsetgo/internal/jpegxrfile"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/internal/packet"
	"github.com/rabenauge/picsetgo/metadata/internal/streamio"
)

const (
	maxMetadata       = 16 << 20
	maxChanges        = 16 << 10
	maxMetadataBlocks = 1 << 14

	tagTitle       = 0x010d
	tagDescription = 0x010e
	tagMake        = 0x010f
	tagModel       = 0x0110
	tagPageName    = 0x011d
	tagSoftware    = 0x0131
	tagDate        = 0x0132
	tagAuthors     = 0x013b
	tagHost        = 0x013c
	tagXMP         = 0x02bc
	tagCopyright   = 0x8298
	tagIPTC        = 0x83bb
	tagEXIF        = 0x8769
	tagICC         = 0x8773
	tagGPS         = 0x8825
)

// Adapter operates on one zero-based main-chain page. XMP takes precedence
// on reads and edits update existing copies. Set NewFieldStandard to "JXR"
// to store supported new fields in the directory's native UTF-8 tags.
type Adapter struct {
	Page             int
	NewFieldStandard string
}

func (Adapter) Capabilities() metadata.Capabilities {
	return metadata.Capabilities{Format: "jpegxr", SupportedStandards: []string{"JXR", "EXIF", "XMP", "IPTC", "ICC"}, SupportsRawMetadata: true, SupportsUnicode: true, CanRead: true, CanWriteICC: true, CanRewriteLosslessly: true, CanSanitize: true, Fields: packet.XMPFields()}.Describe()
}

func (a Adapter) ValidatePatch(p metadata.Patch) error {
	if a.Page < 0 {
		return fmt.Errorf("%w: negative JPEG XR page index", metadata.ErrInvalidPatch)
	}
	switch a.NewFieldStandard {
	case "", "JXR", "XMP":
	default:
		return fmt.Errorf("%w: JPEG XR metadata standard %q", metadata.ErrUnsupported, a.NewFieldStandard)
	}
	return packet.ValidateTextPatch(a.Capabilities(), p, maxChanges, maxMetadata)
}

var nativeTags = map[metadata.Field]uint16{
	metadata.Title: tagTitle, metadata.Description: tagDescription, metadata.Authors: tagAuthors,
	metadata.CameraMake: tagMake, metadata.CameraModel: tagModel, metadata.ModifiedAt: tagDate,
	metadata.Software: tagSoftware, metadata.Copyright: tagCopyright,
}

var textTags = map[uint16]struct {
	name  string
	field metadata.Field
}{
	tagTitle: {"DocumentName", metadata.Title}, tagDescription: {"ImageDescription", metadata.Description},
	tagSoftware: {"Software", metadata.Software}, tagAuthors: {"Artist", metadata.Authors},
	tagCopyright: {"Copyright", metadata.Copyright},
	tagMake:      {"EquipmentMake", metadata.CameraMake}, tagModel: {"EquipmentModel", metadata.CameraModel}, tagPageName: {"PageName", ""},
	tagDate: {"DateTime", metadata.ModifiedAt}, tagHost: {"HostComputer", ""},
}

type inspection struct {
	photo     packet.PhotoDirectory
	capture   metadata.Fields
	native    []metadata.NativeBlock
	ifdFields metadata.Fields
	xmpFields metadata.Fields
	xmp       []byte
	xmpError  error
	camera    metadata.CameraMetadata
	warnings  []string
	size      int
	exifSeen  map[uint32]bool
}

func (a Adapter) open(ctx context.Context, src io.Reader) (*document, *inspection, error) {
	if a.Page < 0 {
		return nil, nil, fmt.Errorf("%w: negative JPEG XR page index", metadata.ErrInvalidPatch)
	}
	data, err := streamio.ReadAll(ctx, src)
	if err != nil {
		return nil, nil, err
	}
	d, err := parseDocument(ctx, data)
	if err != nil {
		return nil, nil, err
	}
	if a.Page >= len(d.pages) {
		return nil, nil, fmt.Errorf("%w: JPEG XR page index %d for %d pages", metadata.ErrUnsupported, a.Page, len(d.pages))
	}
	m, err := d.inspect(ctx, &d.pages[a.Page])
	return d, m, err
}

func (d *document) inspect(ctx context.Context, p *page) (*inspection, error) {
	out := &inspection{ifdFields: make(metadata.Fields), photo: packet.PhotoDirectory{Data: d.data, Order: le, NoChildNext: true}}
	for _, e := range p.entries {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if info, known := textTags[e.tag()]; known {
			if e.kind() != 2 {
				return nil, fmt.Errorf("JPEG XR: %s field requires UTF-8 type", info.name)
			}
			data, err := d.payload(e)
			if err != nil {
				return nil, err
			}
			if err := out.addNative("JXR", info.name, "IFD", data); err != nil {
				return nil, err
			}
			values, err := nativeStrings(data)
			if err != nil {
				return nil, fmt.Errorf("JPEG XR %s: %w", info.name, err)
			}
			if info.field != "" {
				out.ifdFields[info.field] = values
			}
			switch e.tag() {
			case tagMake:
				out.camera.Make = values[0]
			case tagModel:
				out.camera.Model = values[0]
			}
			continue
		}
		switch e.tag() {
		case jpegxrfile.PixelFormat:
			if err := out.addNative("JXR", "PixelFormat", "IFD", p.guid); err != nil {
				return nil, err
			}
		case tagICC, tagXMP, tagIPTC:
			if err := out.readPacket(d, e); err != nil {
				return nil, err
			}
		case tagEXIF, tagGPS:
			out.photo.Entries = append(out.photo.Entries, e[:])
			if err := out.readChildDirectory(ctx, d, e); err != nil {
				return nil, err
			}
		}
	}
	out.capture = out.photo.Read()
	return out, nil
}

func nativeStrings(data []byte) ([]string, error) {
	if len(data) == 0 || data[len(data)-1] != 0 || !utf8.Valid(data) ||
		bytes.Contains(data, []byte{0, 0}) {
		return nil, fmt.Errorf("invalid null-terminated UTF-8 text")
	}
	if bytes.Count(data, []byte{0}) > maxChanges {
		return nil, fmt.Errorf("%w: too many native text values", metadata.ErrUnsupported)
	}
	return strings.Split(string(data[:len(data)-1]), "\x00"), nil
}

func (out *inspection) addNative(standard, name, source string, data []byte) error {
	if len(data) > maxMetadata-out.size {
		return metadataLimit()
	}
	if len(out.native) == maxMetadataBlocks {
		return fmt.Errorf("%w: too many JPEG XR metadata blocks", metadata.ErrUnsupported)
	}
	out.size += len(data)
	out.native = append(out.native, metadata.NativeBlock{Standard: standard, Name: name, Source: source, Data: data})
	return nil
}

func metadataLimit() error {
	return fmt.Errorf("%w: JPEG XR metadata exceeds 16 MiB", metadata.ErrUnsupported)
}

func (out *inspection) readPacket(d *document, e entry) error {
	standard := "IPTC"
	switch e.tag() {
	case tagICC:
		standard = "ICC"
	case tagXMP:
		standard = "XMP"
	}
	data, err := d.payload(e)
	if err != nil {
		return err
	}
	if err := out.addNative(standard, standard, "IFD", data); err != nil {
		return err
	}
	if e.tag() != tagXMP {
		return nil
	}
	out.xmp = data
	if packet.WideXMP(data) {
		err = fmt.Errorf("%w: JPEG XR UTF-16/32 XMP is available as native data", metadata.ErrUnsupported)
	} else if e.kind() != 1 && e.kind() != 7 {
		err = fmt.Errorf("%w: JPEG XR XMP type %d", metadata.ErrUnsupported, e.kind())
	} else {
		// In the TIFF tag convention fixed-size XMP buffers can end in NULs.
		out.xmpFields, err = packet.ParseXMP(bytes.TrimRight(data, "\x00"), maxMetadata)
	}
	if err != nil {
		if !errors.Is(err, metadata.ErrUnsupported) {
			return fmt.Errorf("JPEG XR XMP: %w", err)
		}
		out.xmpError = err
		out.warnings = append(out.warnings, err.Error())
	}
	return nil
}

func (a Adapter) Read(ctx context.Context, src io.Reader) (*metadata.Metadata, error) {
	d, s, err := a.open(ctx, src)
	if err != nil {
		return nil, err
	}
	p := d.pages[a.Page]
	w, h := p.width, p.height
	if p.orientation >= 4 {
		w, h = h, w
	}
	details, err := json.Marshal(struct {
		Version     byte   `json:"version"`
		PixelFormat string `json:"pixelFormatGUID"`
		Orientation uint32 `json:"orientation"`
		CodedWidth  int    `json:"codedWidth"`
		CodedHeight int    `json:"codedHeight"`
		ImageOffset int    `json:"imageOffset"`
		ImageBytes  int    `json:"imageByteCount"`
		AlphaOffset int    `json:"alphaOffset,omitempty"`
		AlphaBytes  int    `json:"alphaByteCount,omitempty"`
	}{
		d.data[3], fmt.Sprintf("%08x-%04x-%04x-%x-%x", le.Uint32(p.guid), le.Uint16(p.guid[4:]), le.Uint16(p.guid[6:]), p.guid[8:10], p.guid[10:]),
		p.orientation, p.width, p.height, p.image.start, p.image.end - p.image.start, p.alpha.start, p.alpha.end - p.alpha.start,
	})
	if err != nil {
		return nil, err
	}
	m := &metadata.Metadata{
		Technical: &metadata.TechnicalMetadata{FileSize: int64(len(d.data)), Compression: "JPEG XR", ByteOrder: "little", FormatVersion: fmt.Sprint(d.data[3])}, Format: "jpegxr", Width: w, Height: h, PageIndex: &a.Page, PageCount: len(d.pages),
		Fields: make(metadata.Fields), Native: s.native, Warnings: s.warnings, DecoderFields: details,
	}
	if layout, ok := jpegxrfile.LookupPixelFormat([16]byte(p.guid)); ok {
		m.Technical.ColorModel = layout.ColorModel()
		m.HDR = &metadata.HDRMetadata{SampleType: metadata.SampleInteger}
		switch layout.Depth {
		case jpegxrfile.Depth16F:
			m.HDR.SampleType = metadata.SampleHalfFloat
		case jpegxrfile.Depth32F:
			m.HDR.SampleType = metadata.SampleFloat
		}
		if m.HDR.SampleType != metadata.SampleInteger {
			m.HDR.IsHDR = new(true)
			m.Color = &metadata.ColorMetadata{TransferFunction: "Linear"}
		}
	}
	if p.alpha.end > p.alpha.start {
		m.Technical.HasAlpha = new(true)
	}
	if s.camera.Make != "" || s.camera.Model != "" {
		m.Camera = &s.camera
	}
	for i := range m.Native {
		m.Native[i].Data = bytes.Clone(m.Native[i].Data)
	}
	for i, block := range m.Native {
		if block.Standard == "XMP" {
			m.FieldSources.RecordBlock(i, block, s.xmpFields)
		}
	}
	m.FieldSources.Record("EXIF", "IFD", s.capture)
	for f, values := range s.ifdFields {
		name := textTags[nativeTags[f]].name
		i := slices.IndexFunc(m.Native, func(b metadata.NativeBlock) bool { return b.Source == "IFD" && b.Name == name })
		if i >= 0 {
			m.FieldSources.RecordBlock(i, m.Native[i], metadata.Fields{f: values})
		}
	}
	for field := range packet.XMPFieldOrder() {
		x, n := s.xmpFields[field], s.ifdFields[field]
		if v := s.capture[field]; len(v) > 0 {
			n = v
		}
		switch {
		case len(x) != 0:
			m.Fields[field] = x
			if len(n) != 0 && !slices.Equal(x, n) {
				m.Warnings = append(m.Warnings, fmt.Sprintf("JPEG XR: conflicting %s in XMP and IFD; using XMP", field))
			}
		case len(n) != 0:
			m.Fields[field] = n
		}
	}
	return m.WithDetails(), nil
}
