package all

import (
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/amigaicon"
	"github.com/rabenauge/picsetgo/metadata/ani"
	"github.com/rabenauge/picsetgo/metadata/bmp"
	"github.com/rabenauge/picsetgo/metadata/cameraraw"
	"github.com/rabenauge/picsetgo/metadata/dcx"
	"github.com/rabenauge/picsetgo/metadata/dds"
	"github.com/rabenauge/picsetgo/metadata/fits"
	"github.com/rabenauge/picsetgo/metadata/gif"
	"github.com/rabenauge/picsetgo/metadata/heif"
	"github.com/rabenauge/picsetgo/metadata/icns"
	"github.com/rabenauge/picsetgo/metadata/ico"
	"github.com/rabenauge/picsetgo/metadata/iff"
	"github.com/rabenauge/picsetgo/metadata/jpeg"
	"github.com/rabenauge/picsetgo/metadata/jpeg2000"
	"github.com/rabenauge/picsetgo/metadata/jpegls"
	"github.com/rabenauge/picsetgo/metadata/jpegxl"
	"github.com/rabenauge/picsetgo/metadata/jpegxr"
	"github.com/rabenauge/picsetgo/metadata/ktx"
	"github.com/rabenauge/picsetgo/metadata/layered"
	"github.com/rabenauge/picsetgo/metadata/mpo"
	"github.com/rabenauge/picsetgo/metadata/netpbm"
	"github.com/rabenauge/picsetgo/metadata/openexr"
	"github.com/rabenauge/picsetgo/metadata/png"
	"github.com/rabenauge/picsetgo/metadata/psd"
	"github.com/rabenauge/picsetgo/metadata/pxr"
	"github.com/rabenauge/picsetgo/metadata/radiance"
	"github.com/rabenauge/picsetgo/metadata/retro"
	"github.com/rabenauge/picsetgo/metadata/sct"
	"github.com/rabenauge/picsetgo/metadata/ser"
	"github.com/rabenauge/picsetgo/metadata/texture"
	"github.com/rabenauge/picsetgo/metadata/tga"
	"github.com/rabenauge/picsetgo/metadata/tiff"
	"github.com/rabenauge/picsetgo/metadata/webp"
	"github.com/rabenauge/picsetgo/metadata/xisf"
)

var adapters = []metadata.CapabilityProvider{
	amigaicon.Adapter{}, bmp.Adapter{}, ico.Adapter{}, ico.Adapter{Cursor: true}, icns.Adapter{},
	iff.Adapter{}, iff.MayaAdapter{}, png.Adapter{}, jpeg.Adapter{}, mpo.Adapter{}, webp.Adapter{}, tiff.Adapter{},
	layered.Adapter{Format: "krita"}, layered.Adapter{Format: "openraster"}, psd.Adapter{}, tga.Adapter{}, gif.Adapter{}, ani.Adapter{}, openexr.Adapter{}, radiance.Adapter{}, netpbm.Adapter{},
	cameraraw.Adapter{}, dcx.Adapter{}, jpegls.Adapter{}, sct.Adapter{}, pxr.Adapter{}, ser.Adapter{}, xisf.Adapter{}, fits.Adapter{}, ktx.Adapter{}, ktx.Adapter{Version: ktx.Version2}, dds.Adapter{},
	heif.Adapter{}, heif.Adapter{Format: "heic"}, heif.Adapter{Format: "heif"},
	jpegxl.Adapter{}, jpeg2000.Adapter{}, jpeg2000.CodestreamAdapter{}, jpegxr.Adapter{},
	retro.Adapter{Format: "artstudio"},
	retro.Adapter{Format: "atari8-scr"},
	retro.Adapter{Format: "degas"},
	retro.Adapter{Format: "doodle"},
	retro.Adapter{Format: "koala"},
	retro.Adapter{Format: "macpaint"},
	retro.Adapter{Format: "neochrome"},
	retro.Adapter{Format: "zxspectrum-scr"},
	texture.Adapter{Format: "bflim"}, texture.Adapter{Format: "txtr"}, texture.GTXAdapter{}, texture.XTXAdapter{},
	texture.Adapter{Format: "bclim"}, texture.CTPKAdapter{}, texture.GXTAdapter{},
	texture.Adapter{Format: "astc"}, texture.Adapter{Format: "basis"},
	texture.Adapter{Format: "blp"}, texture.BNTXAdapter{}, texture.GNFAdapter{}, texture.Adapter{Format: "bti"},
	texture.Adapter{Format: "gim"}, texture.Adapter{Format: "gvr"},
	texture.Adapter{Format: "pkm"}, texture.Adapter{Format: "pvr"},
	texture.Adapter{Format: "tex0"}, texture.Adapter{Format: "tim"},
	texture.Adapter{Format: "tim2"}, texture.Adapter{Format: "tpl"},
	texture.Adapter{Format: "vtf"}, texture.Adapter{Format: "xvr"},
}
