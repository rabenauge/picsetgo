package ktx1

import (
	"fmt"
	"image"

	"github.com/rabenauge/picsetgo/internal/ddsbptc"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/pvrtc"
	"github.com/rabenauge/picsetgo/internal/rasterconvert"
	"github.com/rabenauge/picsetgo/internal/texturebc"
	"github.com/rabenauge/picsetgo/internal/texturemobile"
)

// FloatImage retains native BC6H RGB samples as IEEE 754 binary16 bits.
// At provides a tone-mapped SDR preview.
type FloatImage = texturebc.FloatImage

const (
	glUnsignedByte   = 0x1401
	glRed            = 0x1903
	glRG             = 0x8227
	glAlpha          = 0x1906
	glRGB            = 0x1907
	glRGBA           = 0x1908
	glBGR            = 0x80e0
	glBGRA           = 0x80e1
	glLuminance      = 0x1909
	glLuminanceAlpha = 0x190a
	glUShort565      = 0x8363
	glUShort4444     = 0x8033
	glUShort5551     = 0x8034
)

type pixelFormat struct {
	base     uint32
	bytes    int // bytes per texel or compressed block
	bc       string
	srgb     bool
	pvFormat pvrtc.Format
	mobile   texturemobile.Format
}

// Internal format determines the stored channels and transfer function.
// Uncompressed BGR and BGRA inputs use the RGB and RGBA internal formats.
var internalFormats = map[uint32]pixelFormat{
	glRed:            {base: glRed, bytes: 1},
	0x8229:           {base: glRed, bytes: 1}, // R8
	glRG:             {base: glRG, bytes: 2},
	0x822b:           {base: glRG, bytes: 2}, // RG8
	glAlpha:          {base: glAlpha, bytes: 1},
	0x803c:           {base: glAlpha, bytes: 1}, // ALPHA8
	glLuminance:      {base: glLuminance, bytes: 1},
	0x8040:           {base: glLuminance, bytes: 1}, // LUMINANCE8
	glLuminanceAlpha: {base: glLuminanceAlpha, bytes: 2},
	0x8045:           {base: glLuminanceAlpha, bytes: 2}, // LUMINANCE8_ALPHA8
	glRGB:            {base: glRGB, bytes: 3},
	0x8051:           {base: glRGB, bytes: 3}, // RGB8
	glRGBA:           {base: glRGBA, bytes: 4},
	0x8058:           {base: glRGBA, bytes: 4}, // RGBA8
	0x8c40:           {base: glRGB, bytes: 3, srgb: true},
	0x8c41:           {base: glRGB, bytes: 3, srgb: true}, // SRGB / SRGB8
	0x8c42:           {base: glRGBA, bytes: 4, srgb: true},
	0x8c43:           {base: glRGBA, bytes: 4, srgb: true}, // SRGB_ALPHA / SRGB8_ALPHA8
	0x83f0:           {base: glRGB, bytes: 8, bc: "DXT1"},
	0x8c4c:           {base: glRGB, bytes: 8, bc: "DXT1", srgb: true},
	0x83f1:           {base: glRGBA, bytes: 8, bc: "DXT1"},
	0x8c4d:           {base: glRGBA, bytes: 8, bc: "DXT1", srgb: true},
	0x83f2:           {base: glRGBA, bytes: 16, bc: "DXT3"},
	0x8c4e:           {base: glRGBA, bytes: 16, bc: "DXT3", srgb: true},
	0x83f3:           {base: glRGBA, bytes: 16, bc: "DXT5"},
	0x8c4f:           {base: glRGBA, bytes: 16, bc: "DXT5", srgb: true},
	0x8dbb:           {base: glRed, bytes: 8, bc: "BC4_UNORM"},
	0x8dbc:           {base: glRed, bytes: 8, bc: "BC4_SNORM"},
	0x8dbd:           {base: glRG, bytes: 16, bc: "BC5_UNORM"},
	0x8dbe:           {base: glRG, bytes: 16, bc: "BC5_SNORM"},
	0x8c70:           {base: glLuminance, bytes: 8, bc: "BC4_UNORM"}, // LATC1
	0x8c71:           {base: glLuminance, bytes: 8, bc: "BC4_SNORM"},
	0x8c72:           {base: glLuminanceAlpha, bytes: 16, bc: "BC5_UNORM"}, // LATC2
	0x8837:           {base: glLuminanceAlpha, bytes: 16, bc: "BC5_UNORM"}, // LUMINANCE_ALPHA_3DC_ATI
	0x8c73:           {base: glLuminanceAlpha, bytes: 16, bc: "BC5_SNORM"},
	0x87f9:           {base: glRGB, bytes: 8, bc: "BC4_UNORM"},  // 3DC_X_AMD
	0x87fa:           {base: glRGB, bytes: 16, bc: "BC5_UNORM"}, // 3DC_XY_AMD
	0x8e8c:           {base: glRGBA, bytes: 16, bc: "BC7"},
	0x8e8d:           {base: glRGBA, bytes: 16, bc: "BC7", srgb: true},
	0x8e8e:           {base: glRGB, bytes: 16, bc: "BC6H_SF16"},
	0x8e8f:           {base: glRGB, bytes: 16, bc: "BC6H_UF16"},
	// ETC1, ETC2 and EAC.
	0x8d64: {base: glRGB, bytes: 8, mobile: texturemobile.ETC1},
	0x9270: {base: glRed, bytes: 8, mobile: texturemobile.EACR},
	0x9271: {base: glRed, bytes: 8, mobile: texturemobile.EACRSigned},
	0x9272: {base: glRG, bytes: 16, mobile: texturemobile.EACRG},
	0x9273: {base: glRG, bytes: 16, mobile: texturemobile.EACRGSigned},
	0x9274: {base: glRGB, bytes: 8, mobile: texturemobile.ETC2RGB},
	0x9275: {base: glRGB, bytes: 8, mobile: texturemobile.ETC2RGB, srgb: true},
	0x9276: {base: glRGBA, bytes: 8, mobile: texturemobile.ETC2A1},
	0x9277: {base: glRGBA, bytes: 8, mobile: texturemobile.ETC2A1, srgb: true},
	0x9278: {base: glRGBA, bytes: 16, mobile: texturemobile.ETC2RGBA},
	0x9279: {base: glRGBA, bytes: 16, mobile: texturemobile.ETC2RGBA, srgb: true},
	// IMG_texture_compression_pvrtc and EXT_pvrtc_sRGB.
	0x8c00: {base: glRGB, bytes: 8, pvFormat: pvrtc.V1_4BPP},
	0x8c01: {base: glRGB, bytes: 8, pvFormat: pvrtc.V1_2BPP},
	0x8c02: {base: glRGBA, bytes: 8, pvFormat: pvrtc.V1_4BPP},
	0x8c03: {base: glRGBA, bytes: 8, pvFormat: pvrtc.V1_2BPP},
	0x8a54: {base: glRGB, bytes: 8, srgb: true, pvFormat: pvrtc.V1_2BPP},
	0x8a55: {base: glRGB, bytes: 8, srgb: true, pvFormat: pvrtc.V1_4BPP},
	0x8a56: {base: glRGBA, bytes: 8, srgb: true, pvFormat: pvrtc.V1_2BPP},
	0x8a57: {base: glRGBA, bytes: 8, srgb: true, pvFormat: pvrtc.V1_4BPP},
	0x9137: {base: glRGBA, bytes: 8, pvFormat: pvrtc.V2_2BPP},
	0x9138: {base: glRGBA, bytes: 8, pvFormat: pvrtc.V2_4BPP},
	0x93f0: {base: glRGBA, bytes: 8, srgb: true, pvFormat: pvrtc.V2_2BPP},
	0x93f1: {base: glRGBA, bytes: 8, srgb: true, pvFormat: pvrtc.V2_4BPP},
}

func init() {
	// KHR_texture_compression_astc_ldr uses one consecutive range per transfer function.
	for format := texturemobile.ASTC4x4; format <= texturemobile.ASTC12x12; format++ {
		offset := uint32(format - texturemobile.ASTC4x4)
		internalFormats[0x93b0+offset] = pixelFormat{base: glRGBA, bytes: 16, mobile: format}
		internalFormats[0x93d0+offset] = pixelFormat{base: glRGBA, bytes: 16, mobile: format, srgb: true}
	}
}

func lookupFormat(typ, typeSize, external, internal, base uint32) (pixelFormat, error) {
	// Packed input may target its matching sized format, an unsized base
	// format, or an 8-bit-per-channel format that can hold its samples.
	var packedBase, packedInternal, byteInternal uint32
	switch typ {
	case glUShort565:
		packedBase, packedInternal, byteInternal = glRGB, 0x8d62, 0x8051
	case glUShort4444:
		packedBase, packedInternal, byteInternal = glRGBA, 0x8056, 0x8058
	case glUShort5551:
		packedBase, packedInternal, byteInternal = glRGBA, 0x8057, 0x8058
	}
	if packedBase != 0 {
		if typeSize != 2 || external != packedBase || base != packedBase ||
			(internal != packedBase && internal != packedInternal && internal != byteInternal) {
			return pixelFormat{}, fmt.Errorf("unsupported KTX1 packed glType %#x with glTypeSize %d, glFormat %#x, glInternalFormat %#x and base %#x", typ, typeSize, external, internal, base)
		}
		return pixelFormat{base: base, bytes: 2}, nil
	}
	f, ok := internalFormats[internal]
	if !ok {
		return f, fmt.Errorf("unsupported KTX1 glInternalFormat %#x", internal)
	}
	if typeSize != 1 {
		return f, fmt.Errorf("unsupported KTX1 glTypeSize %d", typeSize)
	}
	if base != f.base {
		return f, fmt.Errorf("invalid KTX1 glBaseInternalFormat %#x for internal format %#x", base, internal)
	}
	if f.bc != "" || f.pvFormat != 0 || f.mobile != 0 {
		if typ != 0 || external != 0 {
			return f, fmt.Errorf("expected zero glType and glFormat for compressed KTX1 format %#x", internal)
		}
	} else {
		if typ != glUnsignedByte {
			return f, fmt.Errorf("unsupported KTX1 glType %#x (expected GL_UNSIGNED_BYTE)", typ)
		}
		if external != base && !(external == glBGR && base == glRGB) && !(external == glBGRA && base == glRGBA) {
			return f, fmt.Errorf("unsupported KTX1 glFormat %#x for base format %#x", external, base)
		}
	}
	return f, nil
}

func (f pixelFormat) hdr() bool { return f.bc == "BC6H_SF16" || f.bc == "BC6H_UF16" }

func (f pixelFormat) layout(w, h int) (stride, rows int) {
	if f.pvFormat != 0 {
		cols, rows := f.pvFormat.WordGrid(w, h)
		return cols * f.bytes, rows
	}
	if f.mobile != 0 {
		bw, bh, size := f.mobile.BlockSize()
		return ((w + bw - 1) / bw) * size, (h + bh - 1) / bh
	}
	if f.bc != "" {
		return ((w + 3) / 4) * f.bytes, (h + 3) / 4
	}
	return (w*f.bytes + 3) &^ 3, h
}

// decodeRow converts one uncompressed row in file order. The input may
// include alignment padding, which is outside the visible destination width.
func (h header) decodeRow(dst, src []byte) {
	if h.typ != glUnsignedByte {
		for i := 0; i < len(dst); i += 4 {
			v := h.order.Uint16(src)
			p := (*[4]byte)(dst[i:])
			switch h.typ {
			case glUShort565:
				*p = [4]byte{expand5(v >> 11), expand6((v >> 5) & 63), expand5(v & 31), 255}
			case glUShort4444:
				*p = [4]byte{byte(v>>12) * 17, byte(v>>8&15) * 17, byte(v>>4&15) * 17, byte(v&15) * 17}
			case glUShort5551:
				*p = [4]byte{expand5(v >> 11), expand5((v >> 6) & 31), expand5((v >> 1) & 31), byte(v&1) * 255}
			}
			src = src[2:]
		}
		return
	}
	switch h.external {
	case glRGBA, glRGB, glRed, glRG, glBGRA, glBGR:
		rasterconvert.ExpandRGB8(dst, src, h.format.bytes, h.external == glBGRA || h.external == glBGR)
	case glLuminance:
		rasterconvert.OpaqueRGBRow(dst, src, 1, 0, 0, 0)
	case glLuminanceAlpha:
		for x := range len(dst) / 4 {
			v, a := src[2*x], src[2*x+1]
			*(*[4]byte)(dst[4*x:]) = [4]byte{v, v, v, a}
		}
	case glAlpha:
		for x := range len(dst) / 4 {
			*(*[4]byte)(dst[4*x:]) = [4]byte{0, 0, 0, src[x]}
		}
	}
}

func expand5(v uint16) byte { return byte(v<<3 | v>>2) }
func expand6(v uint16) byte { return byte(v<<2 | v>>4) }

func (h header) decodePixels(data []byte, orient string) (image.Image, error) {
	f := h.format
	rect := image.Rect(0, 0, h.width, h.height)
	index := func(x, y int) int {
		if orient[2] == 'l' {
			x = h.width - 1 - x
		}
		if orient[6] == 'u' {
			y = h.height - 1 - y
		}
		return y*h.width + x
	}
	stride, rows := f.layout(h.width, h.height)
	if f.hdr() {
		n, err := imagelimit.Bytes(h.width, h.height, 6)
		if err != nil {
			return nil, err
		}
		out := &FloatImage{Pix: make([]uint16, n/2), Rect: rect}
		var texels [16][4]uint16
		h.eachBlock(data, func(x, y int, block []byte) {
			ddsbptc.DecodeBC6H(block, f.bc == "BC6H_SF16", &texels)
			for dy := range min(4, h.height-y) {
				for dx := range min(4, h.width-x) {
					copy(out.Pix[3*index(x+dx, y+dy):], texels[4*dy+dx][:3])
				}
			}
		})
		return out, nil
	}
	if f.mobile >= texturemobile.ASTC4x4 {
		out, err := f.mobile.Decode(data, h.width, h.height, f.srgb)
		if err != nil {
			return nil, err
		}
		rasterconvert.FlipNRGBA(out, orient[2] == 'l', orient[6] == 'u')
		return out, nil
	}
	out := image.NewNRGBA(rect) // Dimensions caps the output at 100M 4-byte pixels.
	if f.pvFormat != 0 {
		f.pvFormat.Decode(data, h.width, h.height, f.base == glRGB, func(x, y int, p [4]byte) {
			copy(out.Pix[4*index(x, y):], p[:])
		})
		return out, nil
	}
	if f.bc == "" && f.mobile == 0 {
		for y := range rows {
			row := out.Pix[y*out.Stride : (y+1)*out.Stride]
			h.decodeRow(row, data[y*stride:(y+1)*stride])
		}
		rasterconvert.FlipNRGBA(out, orient[2] == 'l', orient[6] == 'u')
		return out, nil
	}
	var decode func([]byte, *[16][4]byte)
	if f.mobile != 0 {
		decode = f.mobile.DecodeETCBlock
	} else {
		decode = texturebc.RGBADecoder(f.bc)
	}
	var texels [16][4]byte
	h.eachBlock(data, func(x, y int, block []byte) {
		decode(block, &texels)
		for dy := range min(4, h.height-y) {
			for dx := range min(4, h.width-x) {
				sample := texels[4*dy+dx]
				switch {
				case f.base == glRed || h.internal == 0x87f9:
					sample[1], sample[2] = 0, 0 // BC4 returns grayscale; RED and 3Dc X supply red only.
				case f.base == glLuminanceAlpha:
					sample[1], sample[2], sample[3] = sample[0], sample[0], sample[1]
				case f.base == glRGB:
					sample[3] = 255 // Includes opaque black for index 3 in BC1 RGB.
				}
				copy(out.Pix[4*index(x+dx, y+dy):], sample[:])
			}
		}
	})
	return out, nil
}

func (h header) eachBlock(data []byte, render func(x, y int, block []byte)) {
	for y := 0; y < h.height; y += 4 {
		for x := 0; x < h.width; x += 4 {
			render(x, y, data[:h.format.bytes])
			data = data[h.format.bytes:]
		}
	}
}
