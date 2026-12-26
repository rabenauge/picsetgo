package metadata

import (
	"io"
	"os"
	"slices"
)

const (
	// DPI is a registry patch shorthand for print resolution in pixels per inch.
	DPI Field = "dpi"
	// Gamma is a format-specific transfer declaration. It does not convert pixels.
	Gamma Field = "gamma"
)

// Resolution gives the horizontal and vertical print density in pixels per inch.
type Resolution struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

// TechnicalMetadata describes the stored image or selected page or part.
// A nil boolean indicates an unknown property. A non-nil false is explicit.
// BitDepth is the common sample precision. BitsPerChannel also covers mixed
// depths. BitsPerPixel is nominal, before compression or chroma subsampling.
type TechnicalMetadata struct {
	MIMEType         string      `json:"mimeType,omitempty"`
	FileSize         int64       `json:"fileSize,omitempty"`
	FormatVersion    string      `json:"formatVersion,omitempty"`
	BitDepth         int         `json:"bitDepth,omitempty"`
	BitsPerChannel   []int       `json:"bitsPerChannel,omitempty"`
	BitsPerPixel     int         `json:"bitsPerPixel,omitempty"`
	ChannelCount     int         `json:"channelCount,omitempty"`
	ColorModel       string      `json:"colorModel,omitempty"`
	PaletteSize      int         `json:"paletteSize,omitempty"`
	HasAlpha         *bool       `json:"hasAlpha,omitempty"`
	AlphaMode        string      `json:"alphaMode,omitempty"`
	Compression      string      `json:"compression,omitempty"`
	Lossless         *bool       `json:"lossless,omitempty"`
	ByteOrder        string      `json:"byteOrder,omitempty"`
	Interlaced       *bool       `json:"interlaced,omitempty"`
	DPI              *Resolution `json:"dpi,omitempty"`
	PixelAspectRatio *float64    `json:"pixelAspectRatio,omitempty"` // Physical pixel width divided by height.
	Gamma            *float64    `json:"gamma,omitempty"`
	Orientation      int         `json:"orientation,omitempty"`
	XResolution      *float64    `json:"xResolution,omitempty"`
	YResolution      *float64    `json:"yResolution,omitempty"`
	ResolutionUnit   int         `json:"resolutionUnit,omitempty"`
	ColorSpace       int         `json:"colorSpace,omitempty"`
}

// SetChannelDepths records channel precisions in header order.
func (t *TechnicalMetadata) SetChannelDepths(depths ...int) {
	t.BitsPerChannel = slices.Clone(depths)
	t.ChannelCount = len(depths)
	t.BitDepth, t.BitsPerPixel = 0, 0
	for i, b := range depths {
		if i == 0 {
			t.BitDepth = b
		} else if b != t.BitDepth {
			t.BitDepth = 0
		}
		t.BitsPerPixel += b
	}
}

// SetChannels records channels that all have the same sample precision.
func (t *TechnicalMetadata) SetChannels(count, depth int) {
	t.ChannelCount, t.BitDepth, t.BitsPerPixel = count, depth, count*depth
	t.BitsPerChannel = nil
	if count > 0 && count <= 65535 && depth > 0 {
		t.BitsPerChannel = make([]int, count)
		for i := range t.BitsPerChannel {
			t.BitsPerChannel[i] = depth
		}
	}
}

var mimeTypes = map[string]string{
	"jpegls": "image/jls",
	"sct":    "image/x-scitex-ct",
	"pxr":    "image/x-pxr",
	"ser":    "video/x-ser",
	"xisf":   "image/x-xisf",
	"fits":   "image/fits",
	"dcx":    "image/x-dcx", "pcx": "image/x-pcx",
	"bflim": "image/x-bflim", "gtx": "image/x-gtx", "xtx": "image/x-xtx", "txtr": "image/x-txtr",
	"bclim": "image/x-bclim", "ctpk": "image/x-ctpk", "gxt": "image/x-gxt",
	"gnf": "image/x-gnf", "bntx": "image/x-bntx", "astc": "image/astc", "blp": "image/x-blp", "vtf": "image/x-vtf", "pvr": "image/x-pvr", "tim": "image/x-tim",
	"tpl": "image/x-nintendo-tpl", "bti": "image/x-nintendo-bti", "tex0": "image/x-nintendo-tex0",
	"gvr": "image/x-sega-gvr", "xvr": "image/x-sega-xvr",
	"avif": "image/avif", "heic": "image/heic", "heif": "image/heif", "dds": "image/vnd.ms-dds",
	"ani": "application/x-navi-animation", "gif": "image/gif", "iff": "image/x-ilbm", "j2k": "image/j2c", "jp2": "image/jp2",
	"jpeg": "image/jpeg", "mpo": "image/mpo", "jpegxl": "image/jxl", "jpegxr": "image/jxr",
	"ktx1": "image/ktx", "ktx2": "image/ktx2", "openexr": "image/x-exr",
	"png": "image/png", "psd": "image/vnd.adobe.photoshop", "psb": "image/vnd.adobe.photoshop", "radiance": "image/vnd.radiance",
	"tga": "image/x-tga", "tiff": "image/tiff", "webp": "image/webp",
}

func (m *Metadata) technicalDetails() {
	if m.Technical == nil {
		m.Technical = &TechnicalMetadata{}
	}
	t := m.Technical
	if t.MIMEType == "" {
		t.MIMEType = mimeTypes[m.Format]
		if m.Format == "iff" && (m.Variant == "RGB8" || m.Variant == "RGBN" || m.Variant == "DEEP") {
			t.MIMEType = "image/x-iff"
		}
		if m.Format == "iff" && m.Variant == "ANIM" {
			t.MIMEType = "video/x-anim"
		}
		if m.Format == "cameraraw" {
			t.MIMEType = map[string]string{"dng": "image/x-adobe-dng", "nef": "image/x-nikon-nef", "cr2": "image/x-canon-cr2", "cr3": "image/x-canon-cr3", "arw": "image/x-sony-arw", "raf": "image/x-fuji-raf", "orf": "image/x-olympus-orf", "rw2": "image/x-panasonic-rw2"}[m.Variant]
		}
	}
	if m.Retro != nil && t.PaletteSize == 0 {
		t.PaletteSize = len(m.Retro.Palette)
	}
	if x := m.Texture; x != nil {
		t.ByteOrder = x.ByteOrder
		if x.BitsPerPixel != 0 {
			t.BitsPerPixel = int(x.BitsPerPixel)
		}
		t.AlphaMode = x.AlphaMode
		if x.GPUCompression != "" {
			t.Compression = x.GPUCompression
		}
		if t.Compression == "" && x.SupercompressionScheme != nil {
			t.Compression = map[uint32]string{1: "BasisLZ", 2: "Zstandard", 3: "zlib"}[*x.SupercompressionScheme]
		}
	}
}

// Do not consume the raster or move a seekable input to determine its size.
func inputSize(src io.Reader) int64 {
	switch s := src.(type) {
	case *os.File:
		if st, err := s.Stat(); err == nil && st.Mode().IsRegular() {
			if off, err := s.Seek(0, io.SeekCurrent); err == nil && off <= st.Size() {
				return st.Size() - off
			}
		}
	case interface{ Len() int }:
		return int64(s.Len())
	case *io.SectionReader:
		if off, err := s.Seek(0, io.SeekCurrent); err == nil && off <= s.Size() {
			return s.Size() - off
		}
	}
	return 0
}
