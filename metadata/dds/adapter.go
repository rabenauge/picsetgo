// Package dds reads and edits DirectDraw Surface headers under the registry
// key "dds". [Adapter] reports the texture layout, mipmaps, GPU compression
// and alpha interpretation for legacy and DX10 headers.
//
// [AlphaMode] changes the DX10 alpha declaration or switches between matching
// legacy DXT2/DXT3 and DXT4/DXT5 codes. Only DX10 supports removing the
// alpha declaration. [SRGB] requires a matching pair of linear and sRGB
// DXGI formats. Edits preserve the texture bytes, so changing a declaration
// can affect rendering. DDS has no privacy cleanup operation.
package dds

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"math/bits"
	"strconv"
	"strings"

	"github.com/rabenauge/picsetgo/internal/ddsfile"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/internal/streamio"
	"github.com/rabenauge/picsetgo/metadata/internal/textureinfo"
)

const (
	// AlphaMode describes how to interpret stored alpha. It does not change samples.
	AlphaMode metadata.Field = "alphaMode"
	// SRGB chooses between matching DXGI UNORM and UNORM_SRGB declarations.
	SRGB metadata.Field = "sRGB"
)

// Adapter reads headers without consuming texture data. Actual write support
// depends on the header variant and format of the supplied file.
type Adapter struct{}

func (Adapter) Capabilities() metadata.Capabilities {
	return metadata.Capabilities{Format: "dds", SupportedStandards: []string{"DDS"}, SupportsRawMetadata: true, SupportsUnicode: false, CanRead: true, CanRewriteLosslessly: true,
		Fields: map[metadata.Field]metadata.FieldCapabilities{
			AlphaMode: {Read: true, Set: true, Remove: true},
			SRGB:      {Read: true, Set: true},
		}}.Describe()
}

func (Adapter) Read(ctx context.Context, src io.Reader) (*metadata.Metadata, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if src == nil {
		return nil, errors.New("DDS: missing input stream")
	}
	h, data, err := ddsfile.ReadHeader(streamio.WithContext(ctx, src))
	if err != nil {
		return nil, err
	}
	m, err := inspectTexture(h)
	if err != nil {
		return nil, err
	}
	t := m.Texture
	if h.FourCC == "" && h.PixelFlags&0x40 != 0 {
		depths := []int{}
		for _, mask := range h.Masks {
			if mask != 0 {
				depths = append(depths, bits.OnesCount32(mask))
			}
		}
		alpha := h.Masks[3] != 0
		tech := &metadata.TechnicalMetadata{ColorModel: "RGB", HasAlpha: new(alpha), Compression: "None", Lossless: new(true)}
		if alpha {
			tech.ColorModel = "RGBA"
		}
		tech.SetChannelDepths(depths...)
		m.Technical = tech
	}
	m.Fields = metadata.Fields{}
	if t.AlphaMode != "" {
		m.Fields[AlphaMode] = []string{t.AlphaMode}
	}
	if h.DX10 != nil {
		if _, _, ok := ddsfile.SRGBPair(h.DX10.Format); ok {
			m.Fields[SRGB] = []string{strconv.FormatBool(t.SRGB)}
		}
	}
	m.Native = []metadata.NativeBlock{{Standard: "DDS", Name: "DDS_HEADER", Data: data[4:ddsfile.HeaderSize:ddsfile.HeaderSize]}}
	if h.DX10 != nil {
		m.Variant = "DX10"
		m.Native = append(m.Native, metadata.NativeBlock{Standard: "DDS", Name: "DDS_HEADER_DXT10", Data: data[ddsfile.HeaderSize:]})
	}
	i := len(m.Native) - 1
	m.FieldSources.RecordBlock(i, m.Native[i], m.Fields)
	m.DecoderFields, err = json.Marshal(headerDetails(h))
	if err != nil {
		return nil, err
	}
	return m.WithDetails(), ctx.Err()
}

func inspectTexture(h ddsfile.Header) (*metadata.Metadata, error) {
	m := &metadata.Metadata{Format: "dds", Variant: "legacy", Texture: &metadata.TextureMetadata{
		Type: "2D", ByteOrder: "little", FaceCount: 1,
	}}
	height, err := inspectLayout(h, m)
	if err != nil {
		return nil, err
	}
	if h.Width == 0 || h.Width > math.MaxInt32 || height == 0 || height > math.MaxInt32 {
		return nil, errors.New("invalid DDS texture dimensions")
	}
	t := m.Texture
	if t.Type == "cubemap" && h.Width != height {
		return nil, errors.New("invalid DDS cubemap dimensions")
	}
	t.MipmapCount = max(1, h.MipmapCount)
	if t.MipmapCount > uint32(bits.Len32(max(h.Width, height, t.Depth))) {
		return nil, errors.New("invalid DDS mipmap count for texture dimensions")
	}
	t.MipmapLevels = textureinfo.Levels(h.Width, height, t.Depth, t.MipmapCount)
	m.Width, m.Height = int(h.Width), int(height)
	inspectFormat(h, m)
	t.TextureCount, t.IsArray = 1, t.ArraySize > 1
	textureinfo.Storage(t)
	return m, nil
}

var faceNames = [...]string{"+X", "-X", "+Y", "-Y", "+Z", "-Z"}

func inspectLayout(h ddsfile.Header, m *metadata.Metadata) (uint32, error) {
	t := m.Texture
	volume := h.Flags&ddsfile.DepthFlag != 0 || h.Caps2&ddsfile.VolumeFlag != 0
	legacyCube := h.Caps2&(ddsfile.CubeFlag|ddsfile.CubeFaces) != 0
	if dx := h.DX10; dx != nil {
		if dx.ArraySize == 0 {
			return 0, errors.New("invalid DDS DX10 array size")
		}
		t.ArraySize = dx.ArraySize
		cube := dx.MiscFlag&ddsfile.DX10Cube != 0
		if cube && dx.Dimension != ddsfile.Dimension2D {
			return 0, errors.New("DDS DX10 cubemap requires a 2D resource dimension")
		}
		if legacyCube && !cube {
			m.Warnings = append(m.Warnings, "DDS DX10 resource contradicts legacy cubemap flags")
		}
		if volume && dx.Dimension != ddsfile.Dimension3D {
			m.Warnings = append(m.Warnings, "DDS DX10 resource contradicts legacy volume flags")
		}
		switch dx.Dimension {
		case ddsfile.Dimension1D:
			if h.Flags&ddsfile.HeightFlag != 0 && h.Height != 1 {
				return 0, errors.New("invalid DDS DX10 height for a 1D texture")
			}
			t.Type = "1D"
			return 1, nil
		case ddsfile.Dimension2D:
			if cube {
				t.Type, t.FaceCount = "cubemap", 6
				t.CubeFaces = append([]string(nil), faceNames[:]...)
			}
		case ddsfile.Dimension3D:
			if h.Depth == 0 || dx.ArraySize != 1 {
				return 0, errors.New("invalid DDS DX10 volume depth or array size")
			}
			if h.Flags&ddsfile.DepthFlag == 0 {
				m.Warnings = append(m.Warnings, "DDS DX10 volume is missing the depth flag")
			}
			t.Type, t.Depth = "3D", h.Depth
		default:
			return 0, errors.New("invalid DDS DX10 resource dimension")
		}
		return h.Height, nil
	}

	if legacyCube && volume {
		return 0, errors.New("conflicting DDS volume and cubemap flags")
	}
	if legacyCube {
		t.Type = "cubemap"
		for i, name := range faceNames {
			if h.Caps2&(0x400<<i) != 0 {
				t.CubeFaces = append(t.CubeFaces, name)
			}
		}
		t.FaceCount = uint32(len(t.CubeFaces))
		if t.FaceCount == 0 {
			m.Warnings = append(m.Warnings, "DDS legacy cubemap omits its face flags")
		}
	} else if volume {
		if h.Depth == 0 {
			return 0, errors.New("invalid DDS legacy volume depth")
		}
		t.Type, t.Depth = "3D", h.Depth
	} else if h.Depth > 1 {
		m.Warnings = append(m.Warnings, "DDS legacy depth is present without volume flags")
	}
	return h.Height, nil
}

func inspectFormat(h ddsfile.Header, m *metadata.Metadata) {
	t := m.Texture
	t.NativeFlags = map[string]uint32{"headerFlags": h.Flags, "caps": h.Caps, "caps2": h.Caps2, "pixelFormatFlags": h.PixelFlags}
	code := strings.TrimRight(h.FourCC, "\x00")
	printable := len(code) >= 3 // A small numeric D3D format can start with one printable byte.
	for i := range len(code) {
		if code[i] < ' ' || code[i] > '~' {
			printable = false
			break
		}
	}
	if printable {
		t.FourCC = code
	}
	if dx := h.DX10; dx != nil {
		t.DXGIFormat = &dx.Format
		t.GPUCompression, t.BytesPerBlock = ddsfile.DXGIBlock(dx.Format)
		t.SRGB = ddsfile.DXGISRGB(dx.Format)
		t.NativeFlags["miscFlag"], t.NativeFlags["miscFlags2"] = dx.MiscFlag, dx.MiscFlags2
		t.TextureFormat, t.BitsPerPixel = textureinfo.DXGIName(dx.Format, t.GPUCompression)
		t.AlphaMode = ddsfile.AlphaMode(dx.MiscFlags2)
		if dx.Format == 0 {
			m.Warnings = append(m.Warnings, "DDS DX10 format is declared as DXGI_FORMAT_UNKNOWN")
		}
		if dx.MiscFlags2&^uint32(7) != 0 || t.AlphaMode == "" {
			m.Warnings = append(m.Warnings, "DDS DX10 alpha flags include reserved values")
		}
	} else if h.FourCC != "" {
		t.GPUCompression, t.BytesPerBlock = ddsfile.LegacyBlock(h.FourCC)
		t.TextureFormat = t.FourCC
		if t.TextureFormat == "" {
			t.TextureFormat = fmt.Sprintf("D3DFMT_%d", binary.LittleEndian.Uint32([]byte(h.FourCC)))
		}
		if channels, ok := ddsfile.DXT5Swizzle(h.FourCC); ok {
			for _, c := range channels {
				t.Swizzle += string("rgba0"[c])
			}
			t.Swizzle += "1"
		}
		if straight, premultiplied := legacyAlphaPair(h); straight != "" {
			if h.FourCC == premultiplied {
				t.AlphaMode = "Premultiplied"
			} else {
				t.AlphaMode = "Straight"
			}
		}
	} else {
		t.BitsPerPixel = h.BitsPerPixel
		switch {
		case h.PixelFlags&0x40 != 0:
			t.TextureFormat = "RGB"
			if h.Masks[3] != 0 {
				t.TextureFormat = "RGBA"
			}
		case h.PixelFlags&0x20000 != 0:
			t.TextureFormat = "Luminance"
		case h.PixelFlags&2 != 0:
			t.TextureFormat = "Alpha"
		}
	}
	if t.BytesPerBlock != 0 {
		t.BlockWidth, t.BlockHeight, t.BlockDepth = 4, 4, 1
	}
}

type details struct {
	Flags             uint32     `json:"headerFlags"`
	Caps              uint32     `json:"caps"`
	Caps2             uint32     `json:"caps2"`
	PixelFormatFlags  uint32     `json:"pixelFormatFlags"`
	DeclaredMipCount  uint32     `json:"declaredMipmapCount"`
	DeclaredDepth     uint32     `json:"declaredDepth,omitempty"`
	Pitch             uint32     `json:"pitch,omitempty"`
	LinearSize        uint32     `json:"linearSize,omitempty"`
	ChannelMasks      *[4]uint32 `json:"channelMasks,omitempty"`
	FourCCCode        *uint32    `json:"fourCCCode,omitempty"`
	ResourceDimension *uint32    `json:"resourceDimension,omitempty"`
	MiscFlag          *uint32    `json:"miscFlag,omitempty"`
	MiscFlags2        *uint32    `json:"miscFlags2,omitempty"`
}

func headerDetails(h ddsfile.Header) details {
	d := details{
		Flags: h.Flags, Caps: h.Caps, Caps2: h.Caps2, PixelFormatFlags: h.PixelFlags,
		DeclaredMipCount: h.MipmapCount, DeclaredDepth: h.Depth,
	}
	if h.Flags&ddsfile.PitchFlag != 0 {
		d.Pitch = h.PitchOrLinearSize
	} else if h.Flags&ddsfile.LinearFlag != 0 {
		d.LinearSize = h.PitchOrLinearSize
	}
	if h.FourCC != "" {
		code := binary.LittleEndian.Uint32([]byte(h.FourCC))
		d.FourCCCode = &code
	} else {
		d.ChannelMasks = &h.Masks
	}
	if dx := h.DX10; dx != nil {
		d.ResourceDimension, d.MiscFlag, d.MiscFlags2 = &dx.Dimension, &dx.MiscFlag, &dx.MiscFlags2
	}
	return d
}
