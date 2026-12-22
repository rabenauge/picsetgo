package all_test

import (
	"bytes"
	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/formats/amigaicon"
	"github.com/rabenauge/picsetgo/formats/ani"
	"github.com/rabenauge/picsetgo/formats/artstudio"
	"github.com/rabenauge/picsetgo/formats/atari8scr"
	"github.com/rabenauge/picsetgo/formats/avif"
	"github.com/rabenauge/picsetgo/formats/bmp"
	"github.com/rabenauge/picsetgo/formats/cameraraw"
	"github.com/rabenauge/picsetgo/formats/cur"
	"github.com/rabenauge/picsetgo/formats/dcx"
	"github.com/rabenauge/picsetgo/formats/dds"
	"github.com/rabenauge/picsetgo/formats/degas"
	"github.com/rabenauge/picsetgo/formats/doodle"
	"github.com/rabenauge/picsetgo/formats/eps"
	"github.com/rabenauge/picsetgo/formats/farbfeld"
	"github.com/rabenauge/picsetgo/formats/gemimg"
	"github.com/rabenauge/picsetgo/formats/gif"
	"github.com/rabenauge/picsetgo/formats/heic"
	"github.com/rabenauge/picsetgo/formats/ico"
	"github.com/rabenauge/picsetgo/formats/iff"
	"github.com/rabenauge/picsetgo/formats/jpeg2000"
	"github.com/rabenauge/picsetgo/formats/jpegxl"
	"github.com/rabenauge/picsetgo/formats/jpegxr"
	"github.com/rabenauge/picsetgo/formats/koala"
	"github.com/rabenauge/picsetgo/formats/krita"
	"github.com/rabenauge/picsetgo/formats/neochrome"
	"github.com/rabenauge/picsetgo/formats/netpbm"
	"github.com/rabenauge/picsetgo/formats/openexr"
	"github.com/rabenauge/picsetgo/formats/pcx"
	"github.com/rabenauge/picsetgo/formats/qoi"
	"github.com/rabenauge/picsetgo/formats/sixel"
	"github.com/rabenauge/picsetgo/formats/softimagepic"
	"github.com/rabenauge/picsetgo/formats/tga"
	"github.com/rabenauge/picsetgo/formats/tiff"
	"github.com/rabenauge/picsetgo/formats/tim"
	"github.com/rabenauge/picsetgo/formats/tim2"
	"github.com/rabenauge/picsetgo/formats/webp"
	"github.com/rabenauge/picsetgo/formats/xpm"
	"github.com/rabenauge/picsetgo/formats/zxspectrum"
	"errors"
	"image"
	"io"
	"os"
	"reflect"
	"testing"
)

type errorReader struct{ err error }

func (r errorReader) Read([]byte) (int, error) { return 0, r.err }

func TestExplicitFormatReaderErrors(t *testing.T) {
	cause := errors.New("reader failed")
	for _, tc := range []struct {
		name   string
		decode func(io.Reader) (image.Image, error)
	}{
		{"amigaicon", amigaicon.Decode},
		{"ani", ani.Decode},
		{"artstudio", artstudio.Decode},
		{"atari8scr", atari8scr.Decode},
		{"avif", avif.Decode},
		{"bmp", bmp.Decode},
		{"cameraraw", cameraraw.Decode},
		{"cur", cur.Decode},
		{"dcx", dcx.Decode},
		{"dds", dds.Decode},
		{"degas", degas.Decode},
		{"doodle", doodle.Decode},
		{"eps", eps.Decode},
		{"farbfeld", farbfeld.Decode},
		{"gemimg", gemimg.Decode},
		{"gif", gif.Decode},
		{"heic", heic.Decode},
		{"ico", ico.Decode},
		{"ilbm", iff.Decode},
		{"jpeg2000", jpeg2000.Decode},
		{"jpegxl", jpegxl.Decode},
		{"jpegxr", jpegxr.Decode},
		{"koala", koala.Decode},
		{"krita", krita.Decode},
		{"neochrome", neochrome.Decode},
		{"netpbm", netpbm.Decode},
		{"openexr", openexr.Decode},
		{"pcx", pcx.Decode},
		{"qoi", qoi.Decode},
		{"sixel", sixel.Decode},
		{"softimagepic", softimagepic.Decode},
		{"tga", tga.Decode},
		{"tiff", tiff.Decode},
		{"tim", tim.Decode},
		{"tim2", tim2.Decode},
		{"webp", webp.Decode},
		{"xpm", xpm.Decode},
		{"zxspectrum", zxspectrum.Decode},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if img, err := tc.decode(errorReader{cause}); img != nil || !errors.Is(err, cause) {
				t.Fatalf("reader error=%v,%v", img, err)
			}
			if img, err := tc.decode(nil); img != nil || err == nil {
				t.Fatal("nil reader accepted")
			}
			if img, err := tc.decode(bytes.NewReader(nil)); img != nil || err == nil {
				t.Fatal("empty input accepted")
			}
		})
	}
}

func TestExplicitReadersPreserveLegacyResults(t *testing.T) {
	for _, tc := range []struct {
		path   string
		decode func(io.Reader) (image.Image, error)
		legacy picsetgo.Decoder
	}{
		{"../../testimgs/gif/BYTELOCK.GIF", gif.Decode, gif.Decoder{}},
		{"../../testimgs/iff/anim5_transparent.iff", iff.Decode, iff.ANIMDecoder{}},
		{"../../testimgs/iff/ilbm_ehb_6plane.iff", iff.Decode, iff.Decoder{}},
		{"../../testimgs/tim/texture16.tim", tim.Decode, tim.Decoder{}},
		{"../../testimgs/amigaicon/amigaicon.info", amigaicon.Decode, amigaicon.Decoder{}},
		{"../../testimgs/neochrome/SNAP1.NEO", neochrome.Decode, neochrome.Decoder{}},
		{"../../testimgs/degas/girl1.pi1", degas.Decode, degas.Decoder{}},
		{"../../testimgs/koala/rabenauge.koa", koala.Decode, koala.Decoder{}},
	} {
		t.Run(tc.path, func(t *testing.T) {
			data, err := os.ReadFile(tc.path)
			if err != nil {
				t.Fatal(err)
			}
			want, err := tc.legacy.Decode(data)
			if err != nil {
				t.Fatal(err)
			}
			got, err := tc.decode(bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}
			wrapped, ok := got.(*picsetgo.Image)
			if !ok || !reflect.DeepEqual(wrapped, want) {
				t.Fatal("reader lost legacy pixels, metadata, frames or warnings")
			}
		})
	}
}
