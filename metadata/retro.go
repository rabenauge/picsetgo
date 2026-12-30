package metadata

import (
	"bytes"
	"encoding/json"
	"fmt"
)

// RetroMetadata describes a native graphics mode and its initial state.
// Platform identifies the system family, Hardware a model or variant and
// Chipset the graphics hardware. [Metadata.Hardware] retains decoder-specific
// fields separately. Pixel aspect ratio and interlace live in [TechnicalMetadata].
//
// Native dimensions count logical pixels before display scaling. Page dimensions
// describe the nominal screen or virtual canvas. Cell dimensions describe a
// group of native pixels sharing attributes. Unknown dimensions are zero.
// Optional pointers distinguish an absent declaration from zero or false.
type RetroMetadata struct {
	Platform         string            `json:"platform,omitempty"`
	Hardware         string            `json:"hardware,omitempty"`
	Chipset          string            `json:"chipset,omitempty"`
	VideoStandard    string            `json:"videoStandard,omitempty"`
	DisplayMode      string            `json:"displayMode,omitempty"`
	ModeID           *uint32           `json:"modeID,omitempty"` // Native mode word, including flags.
	NativeWidth      int               `json:"nativeWidth,omitempty"`
	NativeHeight     int               `json:"nativeHeight,omitempty"`
	PageWidth        int               `json:"pageWidth,omitempty"`
	PageHeight       int               `json:"pageHeight,omitempty"`
	CellWidth        int               `json:"cellWidth,omitempty"`
	CellHeight       int               `json:"cellHeight,omitempty"`
	Bitplanes        int               `json:"bitplanes,omitempty"`        // Color planes, excluding any mask.
	Masking          *uint8            `json:"masking,omitempty"`          // IFF BMHD masking code, including zero.
	TransparentIndex *uint16           `json:"transparentIndex,omitempty"` // Present for color-key masking.
	Overscan         *bool             `json:"overscan,omitempty"`
	LoadAddress      *uint32           `json:"loadAddress,omitempty"`     // Byte address in target memory.
	Hotspot          *FrameOffset      `json:"hotspot,omitempty"`         // Signed native pixels from the top left.
	BorderColor      *uint16           `json:"borderColor,omitempty"`     // Native color code.
	BackgroundColor  *uint16           `json:"backgroundColor,omitempty"` // Native color code.
	ColorRegisters   []ColorRegister   `json:"colorRegisters,omitempty"`
	Palette          []string          `json:"palette,omitempty"` // Straight #rrggbbaa in palette index order.
	ColorCycling     []ColorCycle      `json:"colorCycling,omitempty"`
	ScanlinePalettes []ScanlinePalette `json:"scanlinePalettes,omitempty"`
	DPAN             *DPaintAnimation  `json:"dpan,omitempty"`
	NativeComponents []NativeComponent `json:"nativeComponents,omitempty"`
}

// ColorRegister preserves a hardware register number and its original packed
// value. Registers can be sparse and need not correspond one-to-one to colors
// in the display palette.
type ColorRegister struct {
	Index uint16 `json:"index"`
	Value uint32 `json:"value"`
}

// UnmarshalJSON requires both numbers in native register patches. Neither
// an omitted index nor an omitted value should modify register zero.
func (r *ColorRegister) UnmarshalJSON(data []byte) error {
	var wire struct {
		Index *uint16 `json:"index"`
		Value *uint32 `json:"value"`
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if err := d.Decode(&wire); err != nil {
		return err
	}
	if wire.Index == nil || wire.Value == nil {
		return fmt.Errorf("%w: register requires index and value", ErrInvalidPatch)
	}
	*r = ColorRegister{Index: *wire.Index, Value: *wire.Value}
	return nil
}

// ColorCycle describes a rotation over the inclusive range Low through High.
// In forward rotation each color moves to the next higher index, wrapping to
// Low. Ticks / TimeBase is the exact step duration in seconds when both are
// positive. Ticks accommodates long intervals expressed in microseconds.
// Source names the declaration (e.g. CRNG). NativeIndex, when present, refers
// to the corresponding [Metadata.Native] entry, including its frame scope.
type ColorCycle struct {
	Source      string           `json:"source,omitempty"`
	NativeIndex *int             `json:"nativeIndex,omitempty"`
	Low         uint16           `json:"low"`
	High        uint16           `json:"high"`
	Active      bool             `json:"active"`
	Reverse     bool             `json:"reverse"`
	Ticks       uint64           `json:"ticks,omitempty"`
	TimeBase    uint32           `json:"timeBase,omitempty"`
	Cells       []ColorCycleCell `json:"cells,omitempty"`
}

// ColorCycleCell assigns a virtual cycle position to either a register or a
// literal #rrggbbaa color. Without Cells the range addresses palette indices
// directly. Sparse declarations retain only the explicitly assigned cells.
type ColorCycleCell struct {
	Cell     uint16  `json:"cell"`
	Register *uint16 `json:"register,omitempty"`
	Color    string  `json:"color,omitempty"`
}

// NativeComponent describes a stored graphics component such as a bitmap,
// screen RAM or an attribute map. Names may repeat in source order. Offset is
// relative to the start of the container and Size counts stored bytes.
// NativeIndex identifies the [Metadata.Native] entry if the bytes were retained.
// A descriptor alone does not require reading or copying pixel data.
type NativeComponent struct {
	Frame       *int   `json:"frame,omitempty"` // Zero-based frame, or nil for global data.
	Name        string `json:"name"`
	Offset      *int64 `json:"offset,omitempty"`
	Size        *int64 `json:"size,omitempty"`
	NativeIndex *int   `json:"nativeIndex,omitempty"`
}

// ScanlinePalette records a table of palette changes in source order.
// NativeIndex refers to the original table in Metadata.Native.
type ScanlinePalette struct {
	Source      string        `json:"source"`
	NativeIndex int           `json:"nativeIndex"`
	Lines       []PaletteLine `json:"lines"`
}

// PaletteLine applies from this zero-based raster line until superseded.
// Negative line numbers initialize registers before the visible image.
type PaletteLine struct {
	Line    int             `json:"line"`
	Changes []PaletteChange `json:"changes"`
}

// PaletteChange assigns a straight #rrggbbaa color to a register.
type PaletteChange struct {
	Index uint16 `json:"index"`
	Color string `json:"color"`
}

// DPaintAnimation holds the Deluxe Paint DPAN declaration. FrameCount may
// differ from the actual number of frames in [AnimationMetadata].
type DPaintAnimation struct {
	Version     uint16 `json:"version"`
	FrameCount  uint16 `json:"frameCount"`
	Flags       uint32 `json:"flags"`
	NativeIndex int    `json:"nativeIndex"`
}
