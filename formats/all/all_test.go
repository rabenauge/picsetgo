package all_test

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"slices"
	"strings"
	"testing"

	"github.com/rabenauge/picsetgo"
	_ "github.com/rabenauge/picsetgo/formats/all"
	stdtiff "golang.org/x/image/tiff"
)

func TestAllRegistersBundledFormatsAndMetadata(t *testing.T) {
	want := []string{"amigaicon", "ani", "astc", "basis", "bclim", "bflim", "gtx", "xtx", "txtr", "ctpk", "pkm", "cameraraw", "cur", "jpegls", "sct", "pxr", "softimagepic", "artstudio", "atari8-scr", "avif", "blp", "bmp", "bntx", "bti", "dcx", "dds", "degas", "doodle", "eps", "farbfeld", "ser", "xisf", "fits", "gemimg", "gif", "gim", "gnf", "gxt", "pvr", "sgi", "sunras", "gvr", "heic", "icns", "ico", "ilbm", "pbm", "acbm", "anim", "rgb8", "rgbn", "deep", "macpaint", "mpo", "jpeg", "jp2", "j2k", "jpegxl", "jpegxr", "koala", "krita", "ktx1", "ktx2", "neochrome", "netpbm", "phm", "openexr", "openraster", "pcx", "png", "psd", "qoi", "radiance", "sixel", "tex0", "tga", "tiff", "tim", "tim2", "tpl", "vtf", "wbmp", "webp", "xbm", "xpm", "xvr", "xwd", "zxspectrum-scr"}
	got := picsetgo.RegisteredFormats()
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("registered formats=%v, want %v", got, want)
	}
	infos := picsetgo.RegisteredFormatInfos()
	if len(infos) != len(want) {
		t.Fatalf("metadata entries=%d", len(infos))
	}
	seen := map[string]bool{}
	for _, info := range infos {
		if seen[info.Format] || info.Description == "" || len(info.Extensions) == 0 {
			t.Errorf("missing/duplicate metadata: %+v", info)
		}
		seen[info.Format] = true
		if info.Format == "tiff" && (!slices.Equal(info.Extensions, []string{".tif", ".tiff", ".btf", ".tf8", ".btiff"}) || !slices.Equal(info.MimeTypes, []string{"image/tiff"})) {
			t.Errorf("TIFF metadata=%+v", info)
		}
		if info.Format == "heic" && (!slices.Equal(info.Extensions, []string{".heic", ".heif"}) || !slices.Equal(info.MimeTypes, []string{"image/heic", "image/heif"})) {
			t.Errorf("HEIC metadata=%+v", info)
		}
		if info.Format == "avif" && (!slices.Equal(info.Extensions, []string{".avif"}) || !slices.Equal(info.MimeTypes, []string{"image/avif"})) {
			t.Errorf("AVIF metadata=%+v", info)
		}
		if info.Format == "jpegxl" && (!slices.Equal(info.Extensions, []string{".jxl"}) || !slices.Equal(info.MimeTypes, []string{"image/jxl"})) {
			t.Errorf("JPEG XL metadata=%+v", info)
		}
		if info.Format == "jpegxr" && (!slices.Equal(info.Extensions, []string{".jxr", ".wdp", ".hdp"}) || !slices.Contains(info.MimeTypes, "image/jxr")) {
			t.Errorf("JPEG XR metadata=%+v", info)
		}
		if info.Format == "krita" && (!slices.Equal(info.Extensions, []string{".kra"}) || !slices.Equal(info.MimeTypes, []string{"application/x-krita"})) {
			t.Errorf("Krita metadata=%+v", info)
		}
		if info.Format == "wbmp" && (!slices.Equal(info.Extensions, []string{".wbmp"}) || !slices.Equal(info.MimeTypes, []string{"image/vnd.wap.wbmp"})) {
			t.Errorf("WBMP metadata=%+v", info)
		}
		if info.Format == "xwd" && (!slices.Equal(info.Extensions, []string{".xwd"}) || !slices.Equal(info.MimeTypes, []string{"image/x-xwindowdump"})) {
			t.Errorf("XWD metadata=%+v", info)
		}
		for _, ext := range info.Extensions {
			if !strings.HasPrefix(ext, ".") || ext != strings.ToLower(ext) {
				t.Errorf("invalid extension %q in %s", ext, info.Format)
			}
		}
	}
}

func TestRecognizedCorruptionReportsCorrectDecoder(t *testing.T) {
	for _, tc := range []struct {
		format string
		prefix []byte
	}{
		{"bmp", []byte("BM")}, {"qoi", []byte("qoif")}, {"farbfeld", []byte("farbfeld")},
		{"jpeg", []byte("\xff\xd8\xff")}, {"png", []byte("\x89PNG\r\n\x1a\n")}, {"gif", []byte("GIF89a")}, {"webp", []byte("RIFF\x04\x00\x00\x00WEBP")},
		{"ani", []byte("RIFF\x04\x00\x00\x00ACON")}, {"softimagepic", []byte{0x53, 0x80, 0xf6, 0x34}},
		{"psd", []byte("8BPS")},
		{"eps", []byte("%!PS-Adobe-3.0 EPSF-3.0\nshowpage")},
		{"eps", []byte("\xc5\xd0\xd3\xc6")},
		{"dcx", []byte("\xb1\x68\xde\x3a")},
		{"tiff", []byte("II\x2a\x00")},
		{"jp2", []byte("\x00\x00\x00\x0cjP  \r\n\x87\n")}, {"j2k", []byte("\xff\x4f\xff\x51")},
		{"fits", []byte("SIMPLE  = ")},
		{"openexr", []byte{0x76, 0x2f, 0x31, 1}},
		{"jpegxl", []byte("\xff\x0a")},
		{"jpegxl", []byte("\x00\x00\x00\x0cJXL \x0d\x0a\x87\x0a")},
		{"jpegxr", []byte("II\xbc\x01")},
		{"jpegxr", []byte("II\xbc\x00")},
		{"heic", []byte("\x00\x00\x00\x18ftypheic\x00\x00\x00\x00mif1heic")},
		{"avif", []byte("\x00\x00\x00\x18ftypavif\x00\x00\x00\x00mif1avif")},
		{"tim", []byte{0x10, 0, 0, 0}},
		{"tim2", []byte("TIM2")},
		{"ico", []byte{0, 0, 1, 0}}, {"netpbm", []byte("P6\n")},
		{"vtf", []byte("VTF\x00")},
		{"tex0", []byte("TEX0")}, {"pvr", []byte("PVR\x03")}, {"sgi", []byte{1, 0xda}}, {"sunras", []byte{0x59, 0xa6, 0x6a, 0x95}}, {"gim", []byte("MIG.00.1PSP\x00")},
		{"gvr", []byte("GVRT")}, {"xvr", []byte("XVRT")},
		{"blp", []byte("BLP1")}, {"blp", []byte("BLP2")},
		{"gxt", []byte("GXT\x00")}, {"ctpk", []byte("CTPK")}, {"gnf", []byte("GNF ")}, {"bntx", []byte("BNTX")}, {"basis", []byte("sB\x13\x00M\x00")}, {"astc", []byte("\x13\xab\xa1\x5c")}, {"pkm", []byte("PKM 20")},
		{"ktx1", []byte("\xabKTX 11\xbb\r\n\x1a\n")},
		{"ktx2", []byte("\xabKTX 20\xbb\r\n\x1a\n")},
		{"ilbm", []byte("FORM\x00\x00\x00\x04ILBM")},
		{"acbm", []byte("FORM\x00\x00\x00\x04ACBM")},
		{"anim", []byte("FORM\x00\x00\x00\x04ANIM")},
	} {
		t.Run(tc.format, func(t *testing.T) {
			img, err := picsetgo.Decode(tc.prefix)
			var typed *picsetgo.DecodeError
			if img != nil || !errors.As(err, &typed) || typed.Format != tc.format {
				t.Fatalf("Decode()=%v,%v, want recognized %s error", img, err, tc.format)
			}
		})
	}
}

func TestHEIFSignaturesWinOverRawScreenLengths(t *testing.T) {
	for _, format := range []string{"heic", "avif"} {
		for _, size := range []int{960, 1024, 6912, 9000, 10001} {
			t.Run(fmt.Sprintf("%s/size=%d", format, size), func(t *testing.T) {
				data := make([]byte, size)
				copy(data, "\x00\x00\x00\x18ftyp"+format+"\x00\x00\x00\x00mif1"+format)
				img, err := picsetgo.Decode(data)
				var typed *picsetgo.DecodeError
				if img != nil || !errors.As(err, &typed) || typed.Format != format {
					t.Fatalf("Decode=(%v,%v), want recognized %s error", img, err, format)
				}
			})
		}
	}
}

func TestTIFFSignatureWinsOverRawScreenLengths(t *testing.T) {
	gray := image.NewGray(image.Rect(0, 0, 2, 1))
	gray.SetGray(0, 0, color.Gray{Y: 18})
	gray.SetGray(1, 0, color.Gray{Y: 228})
	var encoded bytes.Buffer
	if err := stdtiff.Encode(&encoded, gray, nil); err != nil {
		t.Fatal(err)
	}
	for _, size := range []int{960, 1024, 6912, 9000, 10001} {
		for _, corrupt := range []bool{false, true} {
			t.Run(fmt.Sprintf("size=%d/corrupt=%v", size, corrupt), func(t *testing.T) {
				data := make([]byte, size)
				copy(data, encoded.Bytes())
				if corrupt {
					copy(data[4:8], []byte{255, 255, 255, 255})
				}
				decoded, err := picsetgo.Decode(data)
				if corrupt {
					var typed *picsetgo.DecodeError
					if decoded != nil || !errors.As(err, &typed) || typed.Format != "tiff" {
						t.Fatalf("Decode=(%v,%v), want recognized TIFF error", decoded, err)
					}
					return
				}
				if err != nil {
					t.Fatal(err)
				}
				if decoded.Format != "tiff" || decoded.Bounds() != image.Rect(0, 0, 2, 1) {
					t.Fatalf("format=%q bounds=%v", decoded.Format, decoded.Bounds())
				}
				for x, want := range []color.Gray{{Y: 18}, {Y: 228}} {
					if got := color.GrayModel.Convert(decoded.Image.At(x, 0)); got != want {
						t.Fatalf("pixel%d=%v, want %v", x, got, want)
					}
				}
			})
		}
	}
}

func TestTIMSignatureWinsOverRawScreenLengths(t *testing.T) {
	// A 16-bit red/green TIM image followed by compatibility padding.
	valid := []byte{0x10, 0, 0, 0, 2, 0, 0, 0, 16, 0, 0, 0, 0, 0, 0, 0, 2, 0, 1, 0, 0x1f, 0, 0xe0, 3}
	for _, size := range []int{960, 1024, 6912, 9000, 10001} {
		for _, corrupt := range []bool{false, true} {
			t.Run(fmt.Sprintf("size=%d/corrupt=%v", size, corrupt), func(t *testing.T) {
				data := make([]byte, size)
				copy(data, valid)
				if corrupt {
					copy(data[8:12], []byte{255, 255, 255, 255})
				}
				decoded, err := picsetgo.Decode(data)
				if corrupt {
					var typed *picsetgo.DecodeError
					if decoded != nil || !errors.As(err, &typed) || typed.Format != "tim" {
						t.Fatalf("Decode=(%v,%v), want recognized TIM error", decoded, err)
					}
					return
				}
				if err != nil {
					t.Fatal(err)
				}
				if decoded.Format != "tim" || decoded.Bounds() != image.Rect(0, 0, 2, 1) {
					t.Fatalf("format=%q bounds=%v", decoded.Format, decoded.Bounds())
				}
				for x, want := range []color.NRGBA{{R: 255, A: 255}, {G: 255, A: 255}} {
					if got := color.NRGBAModel.Convert(decoded.Image.At(x, 0)); got != want {
						t.Fatalf("pixel%d=%v, want %v", x, got, want)
					}
				}
			})
		}
	}
}

func TestTGAImageIDDoesNotMatchCompressedTIM(t *testing.T) {
	// A 16-byte TGA image ID makes its first byte equal the TIM file ID.
	// Types 1 and 2 and a present/absent color map cover compressed-TIM and
	// version-byte collisions. TGA must still be selected by the registry.
	for _, indexed := range []bool{false, true} {
		t.Run(fmt.Sprintf("indexed=%v", indexed), func(t *testing.T) {
			data := make([]byte, 18)
			data[0] = 16
			data[2], data[12], data[14], data[16], data[17] = 2, 1, 1, 24, 0x20
			if indexed {
				data[1], data[2], data[5], data[7], data[16] = 1, 1, 1, 24, 8
			}
			data = append(data, make([]byte, 16)...)
			data = append(data, 0x30, 0x20, 0x10)
			if indexed {
				data = append(data, 0)
			}
			decoded, err := picsetgo.Decode(data)
			if err != nil {
				t.Fatal(err)
			}
			if decoded.Format != "tga" || decoded.Bounds() != image.Rect(0, 0, 1, 1) {
				t.Fatalf("format=%s bounds=%v", decoded.Format, decoded.Bounds())
			}
			if got := color.NRGBAModel.Convert(decoded.Image.At(0, 0)); got != (color.NRGBA{R: 0x10, G: 0x20, B: 0x30, A: 255}) {
				t.Fatalf("pixel=%v", got)
			}
		})
	}
}

func TestTIM2SignatureWinsOverRawScreenLengths(t *testing.T) {
	for _, size := range []int{960, 1024, 6912, 9000, 10001} {
		t.Run(fmt.Sprintf("size=%d", size), func(t *testing.T) {
			data := make([]byte, size)
			copy(data, "TIM2")
			data[4] = 4
			data[6] = 1
			// Corrupt picture size; the signature must retain a TIM2 error.
			copy(data[16:20], []byte{255, 255, 255, 255})
			img, err := picsetgo.Decode(data)
			var typed *picsetgo.DecodeError
			if img != nil || !errors.As(err, &typed) || typed.Format != "tim2" {
				t.Fatalf("Decode=(%v,%v), want recognized TIM2 error", img, err)
			}
		})
	}
}

func TestBTIWithICOPrefix(t *testing.T) {
	// An I4 texture 256 pixels wide starts with the ICO directory marker.
	data := make([]byte, 32+32*32)
	copy(data[:6], []byte{0, 0, 1, 0, 0, 1})
	data[24], data[31], data[32] = 1, 32, 0xf0
	for _, decode := range []func() (*picsetgo.Image, error){
		func() (*picsetgo.Image, error) { return picsetgo.Decode(data) },
		func() (*picsetgo.Image, error) { return picsetgo.DecodeReader(bytes.NewReader(data)) },
	} {
		img, err := decode()
		if err != nil {
			t.Fatal(err)
		}
		if img.Format != "bti" || img.Bounds() != image.Rect(0, 0, 256, 1) {
			t.Fatalf("format %q, bounds %v", img.Format, img.Bounds())
		}
		if got := color.NRGBAModel.Convert(img.At(0, 0)); got != (color.NRGBA{255, 255, 255, 255}) {
			t.Fatalf("first I4 texel = %v", got)
		}
	}
}

func TestBundledDecoderCapabilities(t *testing.T) {
	for _, c := range picsetgo.RegisteredCodecCapabilities() {
		f := c.DecoderCapabilities
		if c.Decoder == nil {
			if f != nil {
				t.Errorf("encoder-only %s has decoder capabilities", c.Format)
			}
			continue
		}
		if f == nil || f.SupportsAnimation == nil || f.SupportsTransparency == nil || f.SupportsHDR == nil || f.SupportsMipmaps == nil || f.SupportsMultipleImages == nil || f.SupportsEmbeddedPreview == nil || f.MaxBitDepth <= 0 {
			t.Errorf("%s has incomplete decoder capabilities: %+v", c.Format, f)
			continue
		}
		if f.SupportsExternalPalette != (c.PaletteExtension != "") {
			t.Errorf("%s palette support disagrees with companion", c.Format)
		}
	}
}

func TestDecoderOperations(t *testing.T) {
	features := func(name string) *picsetgo.DecoderCapabilities {
		t.Helper()
		c, ok := picsetgo.LookupCodecCapabilities(name)
		if !ok || c.DecoderCapabilities == nil {
			t.Fatalf("no decoder capabilities for %s", name)
		}
		return c.DecoderCapabilities
	}
	// These describe operations available to callers, even where an input
	// container has features that the decoder does not expose.
	if png := features("png"); png.MaxBitDepth != 16 || !*png.SupportsTransparency || *png.SupportsAnimation || *png.SupportsHDR {
		t.Error("PNG should expose a 16-bit still with transparency")
	}
	if gif := features("gif"); !*gif.SupportsAnimation || !*gif.SupportsTransparency || *gif.SupportsMultipleImages {
		t.Error("GIF frames should count as animation")
	}
	if dds := features("dds"); !*dds.SupportsHDR || !*dds.SupportsMipmaps || !dds.SupportsStreaming {
		t.Error("DDS should expose native HDR samples, selectable mipmaps and streaming")
	}
	if psd := features("psd"); psd.MaxBitDepth != 32 || !*psd.SupportsEmbeddedPreview || !psd.SupportsStreaming {
		t.Error("PSD should expose 32-bit samples, thumbnail access and streaming")
	}
	if tpl := features("tpl"); !*tpl.SupportsMultipleImages || !*tpl.SupportsMipmaps || tpl.SupportsStreaming {
		t.Error("TPL should expose texture and level selection without forward streaming")
	}
	if !features("tex0").SupportsExternalPalette || features("jpeg").SupportsExternalPalette {
		t.Error("unexpected companion palette support")
	}
	if !*features("tiff").SupportsMultipleImages || *features("tim2").SupportsMipmaps {
		t.Error("TIFF pages should be selectable while TIM2 mipmaps are unavailable")
	}
}
