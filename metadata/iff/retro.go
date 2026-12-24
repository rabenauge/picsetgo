package iff

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"

	"github.com/rabenauge/picsetgo/internal/iffdata"
	"github.com/rabenauge/picsetgo/metadata"
)

// Keep the raster's location without including its bytes in Native or JSON.
func recordComponent(m *metadata.Metadata, c chunk, frame *int) {
	id := c.id()
	component := metadata.NativeComponent{Name: id, Frame: frame, Offset: new(int64(c.offset)), Size: new(int64(len(c.data())))}
	switch id {
	case "BODY", "ABIT", "DLTA", "DBOD":
	case "DGBL", "DPEL", "DLOC", "TVDC", "DCHG", "BMHD", "CAMG", "CMAP", "GRAB", "CRNG", "CCRT", "DRNG", "PCHG", "SHAM", "CTBL", "ANHD", "DPAN":
		component.NativeIndex = new(len(m.Native))
		m.Native = append(m.Native, metadata.NativeBlock{Standard: "IFF", Name: id, Data: bytes.Clone(c.data()), Frame: frame})
	default:
		return
	}
	if m.Retro == nil {
		m.Retro = &metadata.RetroMetadata{}
	}
	m.Retro.NativeComponents = append(m.Retro.NativeComponents, component)
}

// Use the initial bitmap for display properties. Later frame declarations
// remain indexed in Native. Resolve CAMG before interpreting scanline tables
// even when the file places CAMG after them.
func readRetro(ctx context.Context, m *metadata.Metadata) error {
	r := m.Retro
	if r == nil {
		return nil
	}
	if m.Variant != "PBM" {
		r.Platform = "Amiga"
	}
	var header, cmap []byte
	be := binary.BigEndian
	for i, b := range m.Native {
		if err := ctx.Err(); err != nil {
			return err
		}
		if b.Frame != nil && *b.Frame != 0 {
			continue
		}
		if b.Name == "DPAN" {
			if len(b.Data) < 8 {
				m.Warnings = append(m.Warnings, "IFF: truncated DPAN")
			} else {
				r.DPAN = &metadata.DPaintAnimation{Version: be.Uint16(b.Data), FrameCount: be.Uint16(b.Data[2:]), Flags: be.Uint32(b.Data[4:]), NativeIndex: i}
			}
			continue
		}
		if m.Variant == "ANIM" && b.Frame == nil {
			if b.Name == "CMAP" && cmap == nil {
				cmap = b.Data
			}
			continue
		}
		switch b.Name {
		case "BMHD":
			header = b.Data
		case "CMAP":
			cmap = b.Data
		case "CAMG", "GRAB":
			if len(b.Data) < 4 {
				m.Warnings = append(m.Warnings, "IFF: truncated "+b.Name)
				continue
			}
			if b.Name == "CAMG" {
				r.ModeID = new(be.Uint32(b.Data))
			} else {
				r.Hotspot = &metadata.FrameOffset{X: int(int16(be.Uint16(b.Data))), Y: int(int16(be.Uint16(b.Data[2:])))}
			}
		}
	}
	if header != nil && m.Variant != "DEEP" {
		readBitmapHeader(m, header)
	}
	readDisplayMode(m)
	readPalette(m, cmap)

	// Bound expansion of compressed tables and sparse color wheels across
	// the entire file. Oversized optional data remains accessible in Native.
	remaining := 1 << 20
	for i, b := range m.Native {
		if err := ctx.Err(); err != nil {
			return err
		}
		if b.Frame != nil && *b.Frame != 0 {
			continue
		}
		var err error
		switch b.Name {
		case "CCRT", "CRNG", "DRNG":
			err = readCycle(r, b, i, &remaining)
		case "PCHG", "SHAM", "CTBL":
			err = readScanlines(ctx, r, b, i, &remaining)
		}
		if err != nil {
			m.Warnings = append(m.Warnings, fmt.Sprintf("IFF %s: %v", b.Name, err))
		}
	}
	return ctx.Err()
}

// The container scanner already checked the BMHD and CMAP lengths.
func readBitmapHeader(m *metadata.Metadata, data []byte) {
	be := binary.BigEndian
	r, t := m.Retro, m.Technical
	m.Width, m.Height = int(be.Uint16(data)), int(be.Uint16(data[2:]))
	r.NativeWidth, r.NativeHeight = m.Width, m.Height
	r.PageWidth = max(0, int(int16(be.Uint16(data[16:]))))
	r.PageHeight = max(0, int(int16(be.Uint16(data[18:]))))
	if m.Variant != "PBM" {
		r.Bitplanes = int(data[8])
	}
	r.Masking = new(data[9])
	if data[9] == 2 {
		r.TransparentIndex = new(be.Uint16(data[12:]))
	}
	t.BitsPerPixel = int(data[8])
	t.Compression = map[byte]string{0: "None", 1: "ByteRun1", 2: "Vertical RLE"}[data[10]]
	if t.Compression != "" {
		t.Lossless = new(true)
	}
	if data[9] <= 2 {
		t.HasAlpha = new(data[9] != 0)
	}
	if data[8] == 24 {
		t.SetChannels(3, 8)
		t.ColorModel = "RGB"
	}
	if data[8] >= 1 && data[8] <= 8 {
		t.SetChannels(1, int(data[8]))
		t.ColorModel = "Indexed"
	}
	if m.Variant == "RGB8" || m.Variant == "RGBN" {
		r.Bitplanes = 0
		depth := 8
		if m.Variant == "RGBN" {
			depth = 4
		}
		t.SetChannelDepths(depth, depth, depth, 1)
		t.ColorModel, t.AlphaMode, t.HasAlpha = "RGB", "genlock", new(true)
		if data[10] == 4 {
			t.Compression, t.Lossless = "RLE", new(true)
		}
	}
	readAspect(m, "BMHD", data[14], data[15])
}

func readAspect(m *metadata.Metadata, id string, x, y byte) {
	if x != 0 && y != 0 {
		m.Fields[metadata.PixelAspectRatio] = []string{fmt.Sprintf("%d:%d", x, y)}
		m.FieldSources.Record("IFF", id, metadata.Fields{metadata.PixelAspectRatio: m.Fields[metadata.PixelAspectRatio]})
	}
}

func readDisplayMode(m *metadata.Metadata) {
	r, t := m.Retro, m.Technical
	if r.ModeID == nil {
		return
	}
	mode := *r.ModeID
	t.Interlaced = new(mode&4 != 0)
	if m.Variant == "PBM" {
		return
	}
	switch mode & 0xffff1000 {
	case 0x11000:
		r.VideoStandard = "NTSC"
	case 0x21000:
		r.VideoStandard = "PAL"
	}
	switch {
	case mode&0x20 != 0:
		r.DisplayMode = "SuperHires"
	case mode&0x8000 != 0:
		r.DisplayMode = "Hires"
	default:
		r.DisplayMode = "Lowres"
	}
	switch {
	case mode&0x800 != 0 && (r.Bitplanes == 6 || r.Bitplanes == 8):
		t.ColorModel = fmt.Sprintf("HAM%d", r.Bitplanes)
		if r.Bitplanes == 8 {
			r.Chipset = "AGA"
		}
	case mode&0x80 != 0 && r.Bitplanes == 6:
		t.ColorModel = "EHB"
	}
}

func readPalette(m *metadata.Metadata, data []byte) {
	n := len(data) / 3
	m.Technical.PaletteSize = n
	if n == 0 {
		return
	}
	if n > 1<<16 {
		m.Warnings = append(m.Warnings, "IFF CMAP exceeds the 16-bit register index range")
		return
	}
	r := m.Retro
	r.Palette = make([]string, n)
	r.ColorRegisters = make([]metadata.ColorRegister, n)
	for i := range n {
		v := data[3*i:][:3]
		r.Palette[i] = fmt.Sprintf("#%xff", v)
		r.ColorRegisters[i] = metadata.ColorRegister{Index: uint16(i), Value: uint32(v[0])<<16 | uint32(v[1])<<8 | uint32(v[2])}
	}
}

func readCycle(r *metadata.RetroMetadata, b metadata.NativeBlock, i int, remaining *int) error {
	v, ok := iffdata.ParseCycle(b.Name, b.Data)
	if !ok {
		return fmt.Errorf("truncated color cycle")
	}
	c := metadata.ColorCycle{Source: b.Name, NativeIndex: new(i), Low: uint16(v.Low), High: uint16(v.High), Active: v.Active, Reverse: v.Reverse}
	c.Ticks, c.TimeBase = v.Interval()
	if d := v.DRNG; d != nil {
		n := len(d.Colors) + len(d.Registers)
		if n > *remaining {
			return fmt.Errorf("color cell limit exceeded")
		}
		*remaining -= n
		c.Cells = make([]metadata.ColorCycleCell, 0, n)
		for _, v := range d.Colors {
			c.Cells = append(c.Cells, metadata.ColorCycleCell{Cell: uint16(v.Cell), Color: fmt.Sprintf("#%02x%02x%02xff", v.RGB.R, v.RGB.G, v.RGB.B)})
		}
		for _, v := range d.Registers {
			c.Cells = append(c.Cells, metadata.ColorCycleCell{Cell: uint16(v.Cell), Register: new(uint16(v.Index))})
		}
	}
	r.ColorCycling = append(r.ColorCycling, c)
	return nil
}

func readScanlines(ctx context.Context, r *metadata.RetroMetadata, b metadata.NativeBlock, i int, remaining *int) error {
	var table *iffdata.PaletteChanges
	var err error
	// Check counts before the shared parser allocates any expanded data.
	if b.Name == "PCHG" {
		if len(b.Data) >= 20 {
			n := int64(binary.BigEndian.Uint32(b.Data[16:])) + int64(binary.BigEndian.Uint16(b.Data[8:]))
			if n > int64(*remaining) {
				return fmt.Errorf("palette change limit exceeded")
			}
			*remaining -= int(n)
		}
		table, err = iffdata.ParsePCHG(ctx, b.Data)
	} else {
		rows := len(b.Data) / 32
		if rows > *remaining/17 {
			return fmt.Errorf("palette table limit exceeded")
		}
		*remaining -= rows * 17
		table, err = iffdata.ParseScanlineTable(b.Name, b.Data, rows)
	}
	if err != nil {
		return err
	}
	step := 1
	if table.SlicedHAM && r.ModeID != nil && *r.ModeID&4 != 0 {
		step = 2
	}
	p := metadata.ScanlinePalette{Source: b.Name, NativeIndex: i, Lines: make([]metadata.PaletteLine, len(table.Lines))}
	for j, line := range table.Lines {
		if err := ctx.Err(); err != nil {
			return err
		}
		changes := make([]metadata.PaletteChange, len(line.Changes))
		for k, change := range line.Changes {
			c := change.Color
			changes[k] = metadata.PaletteChange{Index: change.Register, Color: fmt.Sprintf("#%02x%02x%02x%02x", c.R, c.G, c.B, c.A)}
		}
		p.Lines[j] = metadata.PaletteLine{Line: line.Line * step, Changes: changes}
	}
	r.ScanlinePalettes = append(r.ScanlinePalettes, p)
	return nil
}

// DGBL and DLOC describe the first DBOD. Subsequent declarations remain
// available in Native even when this reader does not render their layout.
func readDeep(ctx context.Context, m *metadata.Metadata, g *group) error {
	var h iffdata.Deep
	for _, c := range g.chunks {
		if err := ctx.Err(); err != nil {
			return err
		}
		if c.id() == "DBOD" {
			break
		}
		if err := h.Header(c.id(), c.data()); err != nil {
			return err
		}
	}
	m.Width, m.Height = h.Width, h.Height
	t := m.Technical
	if m.Retro != nil {
		m.Retro.NativeWidth, m.Retro.NativeHeight = h.Width, h.Height
		m.Retro.PageWidth, m.Retro.PageHeight = h.PageWidth, h.PageHeight
	}
	if h.PageWidth > 0 {
		readAspect(m, "DGBL", h.XAspect, h.YAspect)
		t.Compression = map[int]string{0: "None", 1: "RLE", 2: "Huffman", 3: "Dynamic Huffman", 4: "JPEG", 5: "TVDC"}[h.Compression]
		if t.Compression != "" {
			t.Lossless = new(h.Compression != 4)
		}
	}
	if len(h.Elements) > 0 {
		var channels [4]bool
		depths := make([]int, len(h.Elements))
		for i, e := range h.Elements {
			depths[i] = e.Bits
			if ch := e.Channel(); ch >= 0 {
				channels[ch] = true
			}
		}
		if channels[0] && channels[1] && channels[2] {
			t.ColorModel = "RGB"
		}
		t.HasAlpha = new(channels[3])
		if h.Premultiplied() {
			t.AlphaMode = "premultiplied"
		}
		t.SetChannelDepths(depths...)
	}
	return nil
}
