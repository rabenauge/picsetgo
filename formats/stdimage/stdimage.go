// Package stdimage enables PicSetGo's bundled decoders and registers
// additional signature-based formats with [image.Decode] and [image.DecodeConfig].
//
//	import _ "github.com/rabenauge/picsetgo/formats/stdimage"
//
// The additional registrations cover ANI, ASTC, Basis Universal, BigTIFF, BLP, BMP, CTPK,
// DCX, DDS, Farbfeld, FITS, GIM, GTX, GVR, GXT, ICNS, IFF ILBM/PBM/ACBM/ANIM/RGB8/RGBN/DEEP, JPEG XL, JPEG XR,
// KTX1, KTX2, NetPBM, OpenEXR, PKM, PVR, Pixar Raster, QOI, Radiance HDR, SER, SGI, Softimage
// PIC, Sun Raster, TEX0, TIM, TIM2, TPL, VTF, XISF, XTX and XVR.
//
// AVIF, GIF, JPEG, JPEG 2000, PNG, classic TIFF and WebP retain upstream Go
// registrations. The PSD/PSB package registers its composite decoder directly.
// Use the PicSetGo registry or format-specific functions for other formats.
// No catch-all signature is registered.
package stdimage

import (
	"image"
	"strings"

	_ "github.com/rabenauge/picsetgo/formats/all"
	"github.com/rabenauge/picsetgo/formats/ani"
	"github.com/rabenauge/picsetgo/formats/astc"
	"github.com/rabenauge/picsetgo/formats/basis"
	"github.com/rabenauge/picsetgo/formats/blp"
	"github.com/rabenauge/picsetgo/formats/bmp"
	"github.com/rabenauge/picsetgo/formats/ctpk"
	"github.com/rabenauge/picsetgo/formats/dcx"
	"github.com/rabenauge/picsetgo/formats/dds"
	"github.com/rabenauge/picsetgo/formats/farbfeld"
	"github.com/rabenauge/picsetgo/formats/fits"
	"github.com/rabenauge/picsetgo/formats/gim"
	"github.com/rabenauge/picsetgo/formats/gtx"
	"github.com/rabenauge/picsetgo/formats/gvr"
	"github.com/rabenauge/picsetgo/formats/gxt"
	"github.com/rabenauge/picsetgo/formats/icns"
	"github.com/rabenauge/picsetgo/formats/iff"
	"github.com/rabenauge/picsetgo/formats/jpegxl"
	"github.com/rabenauge/picsetgo/formats/jpegxr"
	"github.com/rabenauge/picsetgo/formats/ktx1"
	"github.com/rabenauge/picsetgo/formats/ktx2"
	"github.com/rabenauge/picsetgo/formats/netpbm"
	"github.com/rabenauge/picsetgo/formats/openexr"
	"github.com/rabenauge/picsetgo/formats/pkm"
	"github.com/rabenauge/picsetgo/formats/pvr"
	"github.com/rabenauge/picsetgo/formats/pxr"
	"github.com/rabenauge/picsetgo/formats/qoi"
	"github.com/rabenauge/picsetgo/formats/radiance"
	"github.com/rabenauge/picsetgo/formats/ser"
	"github.com/rabenauge/picsetgo/formats/sgi"
	"github.com/rabenauge/picsetgo/formats/softimagepic"
	"github.com/rabenauge/picsetgo/formats/sunras"
	"github.com/rabenauge/picsetgo/formats/tex0"
	"github.com/rabenauge/picsetgo/formats/tiff"
	"github.com/rabenauge/picsetgo/formats/tim"
	"github.com/rabenauge/picsetgo/formats/tim2"
	"github.com/rabenauge/picsetgo/formats/tpl"
	"github.com/rabenauge/picsetgo/formats/vtf"
	"github.com/rabenauge/picsetgo/formats/xisf"
	"github.com/rabenauge/picsetgo/formats/xtx"
	"github.com/rabenauge/picsetgo/formats/xvr"
	"github.com/rabenauge/picsetgo/internal/pcxfile"
)

func init() {
	for _, magic := range []string{"II+\x00", "MM\x00+"} {
		image.RegisterFormat("tiff", magic, tiff.Decode, tiff.DecodeConfig)
	}
	image.RegisterFormat("basis", basis.Magic, basis.Decode, basis.DecodeConfig)
	image.RegisterFormat("astc", astc.Magic, astc.Decode, astc.DecodeConfig)
	for _, magic := range []string{"PKM 10", "PKM 20"} {
		image.RegisterFormat("pkm", magic, pkm.Decode, pkm.DecodeConfig)
	}
	image.RegisterFormat("ani", "RIFF????ACON", ani.Decode, ani.DecodeConfig)
	image.RegisterFormat("softimagepic", softimagepic.Magic, softimagepic.Decode, softimagepic.DecodeConfig)
	image.RegisterFormat("openexr", "\x76\x2f\x31\x01", openexr.Decode, openexr.DecodeConfig)
	for _, magic := range []string{"BLP1", "BLP2"} {
		image.RegisterFormat("blp", magic, blp.Decode, blp.DecodeConfig)
	}
	image.RegisterFormat("bmp", "BM", bmp.Decode, bmp.DecodeConfig)
	image.RegisterFormat("gtx", gtx.Magic, gtx.Decode, gtx.DecodeConfig)
	image.RegisterFormat("xtx", xtx.Magic, xtx.Decode, xtx.DecodeConfig)
	image.RegisterFormat("gxt", gxt.Magic, gxt.Decode, gxt.DecodeConfig)
	image.RegisterFormat("ctpk", ctpk.Magic, ctpk.Decode, ctpk.DecodeConfig)
	image.RegisterFormat("dcx", pcxfile.DCXMagic, dcx.Decode, dcx.DecodeConfig)
	image.RegisterFormat("dds", "DDS ", dds.Decode, dds.DecodeConfig)
	image.RegisterFormat("farbfeld", "farbfeld", farbfeld.Decode, farbfeld.DecodeConfig)
	image.RegisterFormat("pxr", pxr.Magic, pxr.Decode, pxr.DecodeConfig)
	image.RegisterFormat("ser", ser.Magic, ser.Decode, ser.DecodeConfig)
	image.RegisterFormat("xisf", xisf.Magic, xisf.Decode, xisf.DecodeConfig)
	image.RegisterFormat("fits", fits.Magic, fits.Decode, fits.DecodeConfig)
	image.RegisterFormat("icns", "icns", icns.Decode, icns.DecodeConfig)
	image.RegisterFormat("ktx1", ktx1.Magic, ktx1.Decode, ktx1.DecodeConfig)
	image.RegisterFormat("ktx2", ktx2.Magic, ktx2.Decode, ktx2.DecodeConfig)
	image.RegisterFormat("qoi", "qoif", qoi.Decode, qoi.DecodeConfig)
	for _, magic := range []string{"#?RADIANCE", "#?RGBE", "#?AUTOPANO"} {
		image.RegisterFormat("radiance", magic, radiance.Decode, radiance.DecodeConfig)
	}
	// Go signature patterns have fixed lengths. Match the payload signature
	// at the two conventional global-index sizes, including its length field,
	// so a GameCube, Dreamcast or PlayStation texture cannot be misidentified.
	prefixes := []string{""}
	for _, tag := range []string{"GBIX", "GCIX"} {
		for _, size := range []byte{4, 8} {
			prefixes = append(prefixes, tag+string(size)+"\x00\x00\x00"+strings.Repeat("?", int(size)))
		}
	}
	for _, prefix := range prefixes {
		image.RegisterFormat("gvr", prefix+"GVRT", gvr.Decode, gvr.DecodeConfig)
		image.RegisterFormat("xvr", prefix+"XVRT", xvr.Decode, xvr.DecodeConfig)
		if !strings.HasPrefix(prefix, "GCIX") {
			for _, layout := range pvr.DreamcastLayouts {
				image.RegisterFormat("pvr", prefix+"PVRT?????"+string(layout), pvr.Decode, pvr.DecodeConfig)
			}
		}
		for layout := byte(0x70); layout <= 0x7c; layout++ {
			image.RegisterFormat("xvr", prefix+"PVRT?????"+string(layout), xvr.Decode, xvr.DecodeConfig)
		}
	}
	for _, magic := range []string{"MIG.00.1", ".GIM1.00"} {
		image.RegisterFormat("gim", magic, gim.Decode, gim.DecodeConfig)
	}
	for _, magic := range []string{"PVR\x03", "\x03RVP",
		"4\x00\x00\x00" + strings.Repeat("?", 40) + "PVR!", "\x00\x00\x004" + strings.Repeat("?", 40) + "!RVP"} {
		image.RegisterFormat("pvr", magic, pvr.Decode, pvr.DecodeConfig)
	}
	image.RegisterFormat("sgi", sgi.Magic, sgi.Decode, sgi.DecodeConfig)
	image.RegisterFormat("sunras", sunras.Magic, sunras.Decode, sunras.DecodeConfig)
	image.RegisterFormat("tex0", "TEX0", tex0.Decode, tex0.DecodeConfig)
	image.RegisterFormat("tim", "\x10\x00\x00\x00", tim.Decode, tim.DecodeConfig)
	image.RegisterFormat("tim2", "TIM2", tim2.Decode, tim2.DecodeConfig)
	image.RegisterFormat("tpl", "\x00\x20\xaf\x30", tpl.Decode, tpl.DecodeConfig)
	image.RegisterFormat("vtf", vtf.Magic, vtf.Decode, vtf.DecodeConfig)
	for _, magic := range []string{"\xff\x0a", "\x00\x00\x00\x0cJXL \x0d\x0a\x87\x0a"} {
		image.RegisterFormat("jpegxl", magic, jpegxl.Decode, jpegxl.DecodeConfig)
	}
	for _, magic := range []string{"II\xbc\x01", "II\xbc\x00"} {
		image.RegisterFormat("jpegxr", magic, jpegxr.Decode, jpegxr.DecodeConfig)
	}
	for _, magic := range []string{"P1", "P2", "P3", "P4", "P5", "P6", "P7", "PF", "Pf", "PH", "Ph"} {
		image.RegisterFormat("netpbm", magic, netpbm.Decode, netpbm.DecodeConfig)
	}
	for _, format := range []struct{ name, kind string }{
		{"ilbm", "ILBM"}, {"pbm", "PBM "}, {"acbm", "ACBM"}, {"anim", "ANIM"},
		{"rgb8", "RGB8"}, {"rgbn", "RGBN"}, {"deep", "DEEP"},
	} {
		image.RegisterFormat(format.name, "FORM????"+format.kind, iff.Decode, iff.DecodeConfig)
	}
}
