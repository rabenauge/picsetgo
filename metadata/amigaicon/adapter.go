// Package amigaicon inspects Amiga Workbench icons and updates fixed-size
// DiskObject fields without moving imagery, ToolTypes or extensions.
package amigaicon

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"strconv"

	"github.com/rabenauge/picsetgo/internal/workbench"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/internal/streamio"
	"golang.org/x/text/encoding/charmap"
)

// DiskObject fields. NewIcon raster records are excluded from ToolTypes.
const (
	IconType    metadata.Field = "iconType"
	DefaultTool metadata.Field = "defaultTool"
	ToolWindow  metadata.Field = "toolWindow"
	ToolTypes   metadata.Field = "toolTypes"
	PositionX   metadata.Field = "positionX"
	PositionY   metadata.Field = "positionY"
	StackSize   metadata.Field = "stackSize"

	noPosition = 0x80000000
	maxText    = 16 << 20
)

var be = binary.BigEndian

// Match recognizes version 1 DiskObjects and Workbench PNG streams.
// PNG recognition needs a complete stream.
func Match(b []byte) bool {
	return len(b) >= 78 && string(b[:4]) == "\xe3\x10\x00\x01" || workbench.MatchPNG(b)
}

// Adapter can edit positions and stack size on serialized DiskObjects.
// PNG icon metadata and all tool strings are read-only.
type Adapter struct{}

func (Adapter) Capabilities() metadata.Capabilities {
	position := metadata.FieldCapabilities{Read: true, Set: true, Remove: true}
	coord := metadata.FieldConstraints{Type: "integer", Unit: "pixels", Syntax: "-2147483647..2147483647"}
	text := metadata.FieldConstraints{Type: "text", Encoding: "ISO-8859-1"}
	return metadata.Capabilities{Format: "amigaicon", CanRead: true, CanRewriteLosslessly: true, SupportsRawMetadata: true,
		SupportedStandards: []string{"DiskObject", "NewIcon", "FORM ICON", "PNG"},
		Fields: map[metadata.Field]metadata.FieldCapabilities{
			IconType: {Read: true}, DefaultTool: {Read: true}, ToolWindow: {Read: true}, ToolTypes: {Read: true, Multiple: true},
			PositionX: position, PositionY: position, StackSize: {Read: true, Set: true},
		},
		FieldConstraints: map[metadata.Field]metadata.FieldConstraints{
			IconType: {Type: "integer"}, DefaultTool: text, ToolWindow: text, ToolTypes: text, PositionX: coord, PositionY: coord,
			StackSize: {Type: "integer", Unit: "bytes", Syntax: "0..4294967295"},
		},
	}.Describe()
}

func (Adapter) Read(ctx context.Context, src io.Reader) (*metadata.Metadata, error) {
	b, err := streamio.ReadAll(ctx, src)
	if err != nil {
		return nil, err
	}
	m, err := inspect(ctx, b, false)
	if err != nil {
		return nil, err
	}
	m.Technical.FileSize, m.Technical.MIMEType, m.Technical.ByteOrder = int64(len(b)), "image/x-amiga-icon", "big"
	m.Retro.NativeWidth, m.Retro.NativeHeight = m.Width, m.Height
	m.Retro.DisplayMode = m.Variant
	return m.WithDetails(), ctx.Err()
}

func inspect(ctx context.Context, b []byte, editing bool) (*metadata.Metadata, error) {
	if !Match(b) {
		return nil, errors.New("invalid Workbench icon")
	}
	m := &metadata.Metadata{Format: "amigaicon", Fields: metadata.Fields{}, Retro: &metadata.RetroMetadata{Platform: "Amiga", Hardware: "Workbench"}}
	if b[0] == 0x89 {
		return m, inspectPNG(m, b)
	}
	tail, err := workbench.ReadTail(b)
	if err != nil {
		return nil, err
	}
	if tail.End-tail.ImageEnd > maxText {
		return nil, fmt.Errorf("%w: Workbench text exceeds 16 MiB", metadata.ErrUnsupported)
	}
	m.Native = append(m.Native, metadata.NativeBlock{Standard: "DiskObject", Name: "DiskObject", Data: bytes.Clone(b[:78])})
	m.Fields[IconType] = []string{strconv.Itoa(int(b[48]))}
	m.Fields[StackSize] = []string{strconv.FormatUint(uint64(be.Uint32(b[74:])), 10)}
	for f, off := range map[metadata.Field]int{PositionX: 58, PositionY: 62} {
		if v := be.Uint32(b[off:]); v != noPosition {
			m.Fields[f] = []string{strconv.FormatInt(int64(int32(v)), 10)}
		}
	}
	m.FieldSources.RecordBlock(0, m.Native[0], m.Fields)
	m.Retro.PageWidth, m.Retro.PageHeight = int(be.Uint16(b[12:])), int(be.Uint16(b[14:]))
	for i, img := range tail.Images {
		// Some producers use file offsets in place of memory addresses.
		// Avoid editing words a legacy reader could interpret as image data.
		if editing && img.Size != 0 {
			render := be.Uint32(b[22+4*i:])
			data := be.Uint32(b[img.Offset+10:])
			if (render > 0 && render < 78) || (data > 0 && data < 78) {
				return nil, fmt.Errorf("%w: ambiguous Workbench image pointer into header", metadata.ErrUnsupported)
			}
		}
		if img.Size == 0 || img.Depth == 0 {
			continue
		}
		t := &metadata.TechnicalMetadata{Lossless: new(true), ColorModel: "Indexed", HasAlpha: new(false), Compression: "None"}
		t.SetChannels(1, img.Depth)
		add(m, "classic", i, img.Width, img.Height, img.Offset, img.Size, t)
	}
	if tail.End > tail.ImageEnd {
		m.Native = append(m.Native, metadata.NativeBlock{Standard: "DiskObject", Name: "Tool data", Data: bytes.Clone(b[tail.ImageEnd:tail.End])})
	}
	text := func(f metadata.Field, raw []byte) {
		if raw == nil {
			return
		}
		if bytes.IndexByte(raw, 0) >= 0 {
			return
		}
		s, _ := charmap.ISO8859_1.NewDecoder().Bytes(raw)
		m.Fields[f] = append(m.Fields[f], string(s))
	}
	text(DefaultTool, tail.DefaultTool)
	text(ToolWindow, tail.ToolWindow)
	var headers [2][]byte
	for _, line := range tail.ToolTypes {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if bytes.HasPrefix(line, []byte("IM1=")) || bytes.HasPrefix(line, []byte("IM2=")) {
			state := line[2] - '1'
			if headers[state] == nil {
				headers[state] = line[4:]
			}
			continue
		}
		text(ToolTypes, line)
	}
	if len(m.Native) > 1 {
		m.FieldSources.RecordBlock(1, m.Native[1], metadata.Fields{DefaultTool: m.Fields[DefaultTool], ToolWindow: m.Fields[ToolWindow], ToolTypes: m.Fields[ToolTypes]})
	}
	for i, header := range headers {
		if header != nil && !newIcon(m, i, header) {
			m.Warnings = append(m.Warnings, "invalid NewIcon header")
		}
	}
	if bytes.HasPrefix(b[tail.End:], []byte("FORM")) {
		if err := inspectForm(m, b, tail.End); err != nil {
			m.Warnings = append(m.Warnings, err.Error())
		}
	}
	if len(m.Previews) == 0 {
		return nil, errors.New("no supported Workbench image header")
	}
	m.Technical.FormatVersion = "1"
	if m.Variant == "classic" {
		m.Retro.Bitplanes = m.Technical.BitDepth
	}
	return m, nil
}

func (a Adapter) ValidatePatch(p metadata.Patch) error {
	if err := a.Capabilities().Validate(p); err != nil {
		return err
	}
	for _, c := range p {
		if c.Op == metadata.Remove {
			continue
		}
		var err error
		if c.Field == StackSize {
			_, err = strconv.ParseUint(c.Values[0], 10, 32)
		} else {
			var n int64
			n, err = strconv.ParseInt(c.Values[0], 10, 32)
			if n == -noPosition {
				return fmt.Errorf("%w: reserved Workbench coordinate", metadata.ErrInvalidPatch)
			}
		}
		if err != nil {
			return fmt.Errorf("%w: invalid %s", metadata.ErrInvalidPatch, c.Field)
		}
	}
	return nil
}

func (a Adapter) Rewrite(ctx context.Context, src io.Reader, dst io.Writer, p metadata.Patch) error {
	if err := a.ValidatePatch(p); err != nil {
		return err
	}
	b, err := streamio.ReadAll(ctx, src)
	if err != nil {
		return err
	}
	if _, err := inspect(ctx, b, len(p) > 0); err != nil {
		return err
	}
	if len(p) == 0 {
		return streamio.Write(ctx, dst, b)
	}
	if b[0] == 0x89 {
		return fmt.Errorf("%w: PNG Workbench icon edits", metadata.ErrUnsupported)
	}
	for _, c := range p {
		if c.Field == StackSize {
			v, _ := strconv.ParseUint(c.Values[0], 10, 32)
			be.PutUint32(b[74:], uint32(v))
			continue
		}
		offset := 58
		if c.Field == PositionY {
			offset = 62
		}
		v := int64(-noPosition)
		if c.Op == metadata.Set {
			v, _ = strconv.ParseInt(c.Values[0], 10, 32)
		}
		be.PutUint32(b[offset:], uint32(v))
	}
	return streamio.Write(ctx, dst, b)
}
