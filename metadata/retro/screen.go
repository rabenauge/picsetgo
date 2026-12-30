package retro

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"

	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/internal/streamio"
)

// ScreenPatch edits stored C64 or ZX Spectrum screen components. A nil
// pointer leaves that field unchanged. Screen and Attributes replace complete
// bytes. ColorRAM, BorderColor and BackgroundColor change only the low nibble.
type ScreenPatch struct {
	LoadAddress     *uint16      `json:"loadAddress,omitempty"`
	BorderColor     *uint8       `json:"borderColor,omitempty"`
	BackgroundColor *uint8       `json:"backgroundColor,omitempty"`
	Screen          []ScreenCell `json:"screen,omitempty"`     // C64 screen memory.
	ColorRAM        []ScreenCell `json:"colorRAM,omitempty"`   // Koala only.
	Attributes      []ScreenCell `json:"attributes,omitempty"` // ZX Spectrum only.
}

// ScreenCell addresses a zero-based cell in row-major order. C64 screens
// have 40 columns and 25 rows. ZX Spectrum screens have 32 columns and 24 rows.
type ScreenCell struct {
	Index uint16 `json:"index"`
	Value uint8  `json:"value"`
}

// UnmarshalJSON requires both numbers, including an explicit zero for the
// first cell or a black color code.
func (c *ScreenCell) UnmarshalJSON(data []byte) error {
	var v struct {
		Index *uint16 `json:"index"`
		Value *uint8  `json:"value"`
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if err := d.Decode(&v); err != nil {
		return err
	}
	if v.Index == nil || v.Value == nil {
		return fmt.Errorf("%w: screen cell needs index and value", metadata.ErrInvalidPatch)
	}
	*c = ScreenCell{Index: *v.Index, Value: *v.Value}
	return nil
}

// RewriteScreen edits an artstudio, doodle, koala or zxspectrum-scr screen.
// The input must already contain every requested component. The writer
// checks both layouts before writing, preserving bitmap bytes and padding.
func RewriteScreen(ctx context.Context, format string, src io.Reader, dst io.Writer, patch ScreenPatch) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	switch format {
	case "artstudio", "doodle", "koala", "zxspectrum-scr":
	default:
		return fmt.Errorf("%w: screen components for %q", metadata.ErrUnsupported, format)
	}
	if src == nil || dst == nil {
		return fmt.Errorf("%w: missing screen input or output", metadata.ErrInvalidPatch)
	}
	if patch.LoadAddress == nil && patch.BorderColor == nil && patch.BackgroundColor == nil && len(patch.Screen) == 0 && len(patch.ColorRAM) == 0 && len(patch.Attributes) == 0 {
		return fmt.Errorf("%w: empty screen patch", metadata.ErrInvalidPatch)
	}
	// A Koala file with a load address is the largest supported screen.
	data, err := io.ReadAll(io.LimitReader(streamio.WithContext(ctx, src), 10003+1))
	if err != nil {
		return err
	}
	key, err := Detect(bytes.NewReader(data), int64(len(data)), data)
	if err != nil {
		return err
	}
	if key != format {
		return fmt.Errorf("%w: invalid %s screen", metadata.ErrUnsupported, format)
	}

	var native metadata.RetroMetadata
	var screen, colors, attributes []byte
	if format == "zxspectrum-scr" {
		attributes = data[6144:]
	} else {
		// Share the reader's distinctions between optional load addresses,
		// border bytes and opaque trailers, including Doodle's reversed layout.
		commodore(&native, format, data)
		for _, c := range native.NativeComponents {
			switch c.Name {
			case "screen":
				screen = data[*c.Offset : *c.Offset+*c.Size]
			case "colorRAM":
				colors = data[*c.Offset : *c.Offset+*c.Size]
			}
		}
	}
	if patch.LoadAddress != nil {
		if native.LoadAddress == nil {
			return fmt.Errorf("%w: no stored load address", metadata.ErrInvalidPatch)
		}
		binary.LittleEndian.PutUint16(data, *patch.LoadAddress)
	}
	if patch.BorderColor != nil {
		if native.BorderColor == nil || *patch.BorderColor > 15 {
			return fmt.Errorf("%w: missing or invalid border color", metadata.ErrInvalidPatch)
		}
		data[len(data)-1] = data[len(data)-1]&0xf0 | *patch.BorderColor
	}
	if patch.BackgroundColor != nil {
		if native.BackgroundColor == nil || *patch.BackgroundColor > 15 {
			return fmt.Errorf("%w: missing or invalid background color", metadata.ErrInvalidPatch)
		}
		data[len(data)-1] = data[len(data)-1]&0xf0 | *patch.BackgroundColor
	}
	if err := editCells("screen", screen, patch.Screen, 0xff); err != nil {
		return err
	}
	if err := editCells("colorRAM", colors, patch.ColorRAM, 0x0f); err != nil {
		return err
	}
	if err := editCells("attributes", attributes, patch.Attributes, 0xff); err != nil {
		return err
	}

	// Doodle and 9009-byte Art Studio files require specific load addresses.
	// An edit to a raw screen must also avoid creating another signature.
	key, err = Detect(bytes.NewReader(data), int64(len(data)), data)
	if err != nil {
		return err
	}
	if key != format {
		return fmt.Errorf("%w: edit would change %s identification", metadata.ErrInvalidPatch, format)
	}
	return streamio.Write(ctx, dst, data)
}

func editCells(name string, data []byte, changes []ScreenCell, mask byte) error {
	if len(changes) > len(data) {
		return fmt.Errorf("%w: %s has only %d cells", metadata.ErrInvalidPatch, name, len(data))
	}
	var seen [1000]bool
	for _, c := range changes {
		if int(c.Index) >= len(data) || seen[c.Index] || c.Value > mask {
			return fmt.Errorf("%w: invalid or repeated %s cell %d with value %d", metadata.ErrInvalidPatch, name, c.Index, c.Value)
		}
		seen[c.Index] = true
		data[c.Index] = data[c.Index]&^mask | c.Value
	}
	return nil
}
