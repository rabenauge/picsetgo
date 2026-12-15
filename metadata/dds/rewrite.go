package dds

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/rabenauge/picsetgo/internal/ddsfile"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/internal/streamio"
)

func alphaCode(value string) (uint32, bool) {
	for code := uint32(0); code <= 4; code++ {
		if strings.EqualFold(value, ddsfile.AlphaMode(code)) {
			return code, true
		}
	}
	return 0, false
}

// ValidatePatch checks the operation and value syntax. Rewrite also checks
// whether the specific DDS can represent each requested declaration.
func (a Adapter) ValidatePatch(p metadata.Patch) error {
	if err := a.Capabilities().Validate(p); err != nil {
		return err
	}
	for _, c := range p {
		if c.Op == metadata.Remove {
			continue
		}
		v := c.Values[0]
		switch c.Field {
		case AlphaMode:
			if _, ok := alphaCode(v); !ok {
				return fmt.Errorf("%w: DDS alphaMode must be Unknown, Straight, Premultiplied, Opaque or Custom", metadata.ErrInvalidPatch)
			}
		case SRGB:
			if v != "true" && v != "false" {
				return fmt.Errorf("%w: DDS sRGB must be true or false", metadata.ErrInvalidPatch)
			}
		}
	}
	return nil
}

// Some DXT5 headers use a private FourCC in the bit count to select a
// channel swizzle. Retagging those blocks as DXT4 would lose that meaning.
func legacyAlphaPair(h ddsfile.Header) (straight, premultiplied string) {
	switch h.FourCC {
	case "DXT2", "DXT3":
		return "DXT3", "DXT2"
	case "DXT4", "DXT5":
		secondary := string(binary.LittleEndian.AppendUint32(nil, h.BitsPerPixel))
		if _, swizzled := ddsfile.DXT5Swizzle(secondary); !swizzled {
			return "DXT5", "DXT4"
		}
	}
	return "", ""
}

func editHeader(h ddsfile.Header, raw []byte, p metadata.Patch) error {
	for _, c := range p {
		switch c.Field {
		case AlphaMode:
			var mode uint32 // Remove clears the DX10 declaration to Unknown.
			if c.Op == metadata.Set {
				mode, _ = alphaCode(c.Values[0])
			}
			if h.DX10 != nil {
				raw[144] = raw[144]&^7 | byte(mode)
				continue
			}
			straight, premultiplied := legacyAlphaPair(h)
			if straight == "" || (mode != 1 && mode != 2) {
				return fmt.Errorf("%w: legacy DDS only supports Straight or Premultiplied on standard DXT2–DXT5 textures", metadata.ErrUnsupported)
			}
			if mode == 1 {
				copy(raw[84:88], straight)
			} else {
				copy(raw[84:88], premultiplied)
			}
		case SRGB:
			if h.DX10 == nil {
				return fmt.Errorf("%w: DDS sRGB requires a DX10 header", metadata.ErrUnsupported)
			}
			linear, srgb, ok := ddsfile.SRGBPair(h.DX10.Format)
			if !ok {
				return fmt.Errorf("%w: DXGI format %d has no matching sRGB pair", metadata.ErrUnsupported, h.DX10.Format)
			}
			format := linear
			if c.Values[0] == "true" {
				format = srgb
			}
			binary.LittleEndian.PutUint32(raw[128:132], format)
		}
	}
	return nil
}

// Rewrite patches only the relevant header bytes. It verifies the minimum
// payload size before emitting output, then copies all levels and trailing
// bytes unchanged. Seekable inputs need no whole-file buffer.
func (a Adapter) Rewrite(ctx context.Context, src io.Reader, dst io.Writer, p metadata.Patch) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if src == nil || dst == nil {
		return errors.New("DDS: missing input or output stream")
	}
	if err := a.ValidatePatch(p); err != nil {
		return err
	}
	h, raw, err := ddsfile.ReadHeader(streamio.WithContext(ctx, src))
	if err != nil {
		return err
	}
	m, err := inspectTexture(h)
	if err != nil {
		return err
	}
	if err := editHeader(h, raw, p); err != nil {
		return err
	}
	section, err := imagelimit.InputSection(src)
	if err != nil {
		return err
	}
	var size int64
	if section != nil {
		// InputSection restored the stream position. Copy from src itself so
		// the caller sees the same consumption as on a forward-only stream.
		size = section.Size()
	} else {
		data, err := streamio.ReadAll(ctx, src)
		if err != nil {
			return err
		}
		src, size = bytes.NewReader(data), int64(len(data))
	}
	if size > imagelimit.MaxBytes-int64(len(raw)) {
		return imagelimit.ErrInputTooLarge
	}
	if err := checkPayload(h, m.Texture, uint64(size)); err != nil {
		return err
	}
	if err := streamio.Write(ctx, dst, raw); err != nil {
		return err
	}
	n, err := io.Copy(dst, streamio.WithContext(ctx, io.LimitReader(src, size)))
	if err != nil {
		return err
	}
	if n != size {
		return io.ErrUnexpectedEOF
	}
	return ctx.Err()
}

// checkPayload computes a lower bound. Extra row alignment and private data
// may follow the tightly packed levels. Divide the budget before multiplying
// dimensions so even hostile depth and array counts cannot wrap the total.
func checkPayload(h ddsfile.Header, t *metadata.TextureMetadata, size uint64) error {
	if t.FaceCount == 0 || (t.Type != "3D" && (h.Depth > 1 || h.Flags&ddsfile.DepthFlag != 0 || h.Caps2&ddsfile.VolumeFlag != 0)) ||
		(t.Type != "cubemap" && h.Caps2&(ddsfile.CubeFlag|ddsfile.CubeFaces) != 0) {
		return fmt.Errorf("%w: ambiguous DDS surface layout", metadata.ErrUnsupported)
	}
	remaining := size / uint64(t.FaceCount) / uint64(max(1, t.ArraySize))
	for i, level := range t.MipmapLevels {
		w, rows, depth := uint64(level.Width), uint64(level.Height), uint64(max(1, level.Depth))
		var stride uint64
		if t.BytesPerBlock != 0 {
			stride = (w + 3) / 4 * uint64(t.BytesPerBlock)
			rows = (rows + 3) / 4
		} else {
			bits := h.BitsPerPixel
			if h.DX10 != nil {
				bits = dxgiBits(h.DX10.Format)
			} else if h.FourCC != "" {
				bits = 0
			}
			if bits == 0 || bits > 128 {
				return fmt.Errorf("%w: unknown DDS storage layout", metadata.ErrUnsupported)
			}
			stride = (w*uint64(bits) + 7) / 8
			if i == 0 && h.Flags&ddsfile.PitchFlag != 0 {
				if uint64(h.PitchOrLinearSize) < stride {
					return errors.New("invalid DDS row pitch")
				}
				stride = uint64(h.PitchOrLinearSize)
			}
		}
		if stride > remaining/rows/depth {
			return fmt.Errorf("truncated DDS payload at mipmap %d: %w", i, io.ErrUnexpectedEOF)
		}
		remaining -= stride * rows * depth
	}
	return nil
}

// Fixed-size DXGI texels only. Block-compressed formats use DXGIBlock.
// Packed multi-pixel and planar video formats need different row rules.
func dxgiBits(format uint32) uint32 {
	switch {
	case format >= 1 && format <= 4:
		return 128
	case format >= 5 && format <= 8:
		return 96
	case format >= 9 && format <= 22:
		return 64
	case format >= 23 && format <= 47 || format == 67 || format >= 87 && format <= 93:
		return 32
	case format >= 48 && format <= 59 || format == 85 || format == 86 || format == 115:
		return 16
	case format >= 60 && format <= 65:
		return 8
	case format == 66:
		return 1
	default:
		return 0
	}
}
