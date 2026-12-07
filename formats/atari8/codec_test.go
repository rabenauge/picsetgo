package atari8

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"image/color"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"unsafe"
)

type referenceMode struct {
	ID, Label, Storage, ANTIC                              string
	Dimensions                                             []struct{ Width, Height int }
	PixelAspect                                            struct{ Numerator, Denominator int }
	BitsPerPixel, MaxColors, BytesPerLine, ScanLinesPerRow int
	Palette                                                struct{ StorableColorEntries int }
}
type referenceDocument struct {
	Kind, FormatID, ModeID              string
	Width, Height                       int
	PixelAspect                         struct{ Numerator, Denominator int }
	DisplayProfile                      Profile
	Palette                             []color.NRGBA
	RGBASHA256                          string
	Indices                             []byte
	Components                          Native
	Metadata                            struct{ ANTIC string }
	Warnings                            []Warning
	GlyphWidth, GlyphHeight, GlyphCount int
	Bitmap, Screen                      []byte
}
type referenceDecode struct {
	Name  string
	Input struct {
		Data    []byte
		Options Options
	}
	Expected struct {
		Accepted bool
		Document referenceDocument
	}
}
type referenceFixture struct {
	Modes    []referenceMode
	Palettes map[string][]color.NRGBA
	Decode   []referenceDecode
	Probe    []struct {
		Name     string
		Data     []byte
		Filename string
		Expected []ProbeResult
	}
	AutoDecode []struct {
		Name     string
		Data     []byte
		Filename string
		Expected struct {
			Accepted bool
			Document referenceDocument
		}
	}
	Sources               map[string]string
	InstalledBackingDrift int
}

func references(t *testing.T) referenceFixture {
	t.Helper()
	var r referenceFixture
	loadReference(t, "cases.json", &r)
	if len(r.Decode) != 113 || len(r.Modes) != 17 || len(r.Probe) != 10 || len(r.AutoDecode) != 8 || len(r.Sources) != 30 || r.InstalledBackingDrift != 0 {
		t.Fatal("incomplete actual Atari8 authority")
	}
	return r
}
func assertDocument(t *testing.T, d *Decoded, w referenceDocument) {
	t.Helper()
	if d == nil {
		t.Fatal("missing native result")
	}
	if d.FormatID != w.FormatID || d.ModeID != w.ModeID || d.Kind != w.Kind || d.Width != w.Width || d.Height != w.Height || d.AspectX != w.PixelAspect.Numerator || d.AspectY != w.PixelAspect.Denominator {
		t.Fatal("native identity/geometry/aspect changed", d.Header)
	}
	if !reflect.DeepEqual(d.Profile, w.DisplayProfile) {
		t.Fatal("profile hint changed", d.Profile, w.DisplayProfile)
	}
	if !reflect.DeepEqual(d.Palette, w.Palette) {
		t.Fatal("native ordered palette changed")
	}
	if d.Pixels == nil || d.Pixels.Bounds().Dx() != w.Width || d.Pixels.Bounds().Dy() != w.Height {
		t.Fatal("preview geometry")
	}
	h := sha256.Sum256(d.Pixels.Pix)
	if hex.EncodeToString(h[:]) != w.RGBASHA256 {
		t.Fatal("actual native pixel mismatch")
	}
	if w.Kind == "raster" && !bytes.Equal(d.Indices, w.Indices) {
		t.Fatal("native color codes changed")
	}
	for i, pair := range [][2][]byte{{d.Native.Bitmap, w.Components.Bitmap}, {d.Native.Registers, w.Components.Registers}, {d.Native.Charset, w.Components.Charset}, {d.Native.Screen, w.Components.Screen}, {d.Native.Stored, w.Components.Stored}} {
		if !bytes.Equal(pair[0], pair[1]) {
			t.Fatal("native component changed", i)
		}
	}
	if len(d.Warnings) != len(w.Warnings) {
		t.Fatal("assumption warnings changed")
	}
	for i := range w.Warnings {
		if d.Warnings[i] != w.Warnings[i] {
			t.Fatal("warning text/order changed")
		}
	}
	if w.Kind == "charset" && (d.GlyphWidth != w.GlyphWidth || d.GlyphHeight != w.GlyphHeight || d.GlyphCount != w.GlyphCount || !bytes.Equal(d.Native.Charset, w.Bitmap)) {
		t.Fatal("charset metadata/bitmap changed")
	}
	m, e := ModeInfo(d.FormatID, d.ModeID)
	if e != nil || m.ANTIC != w.Metadata.ANTIC {
		t.Fatal("native ANTIC metadata", e)
	}
	owned := int64(len(d.Palette)*4 + len(d.Indices) + len(d.Pixels.Pix) + len(d.Native.Bitmap) + len(d.Native.Charset) + len(d.Native.Screen) + len(d.Native.Registers) + len(d.Native.Stored))
	if d.PayloadBytes < owned {
		t.Fatal("result payload allowance omits owned buffers", d.PayloadBytes, owned)
	}
}
func TestDecodeActualAtari8(t *testing.T) {
	for _, c := range references(t).Decode {
		t.Run(c.Name, func(t *testing.T) {
			h, he := HeaderContext(context.Background(), c.Input.Data, c.Input.Options)
			d, e := DecodeContext(context.Background(), c.Input.Data, c.Input.Options)
			if !c.Expected.Accepted {
				if he == nil || e == nil || d != nil {
					t.Fatal("Original rejected native input admitted")
				}
				return
			}
			if he != nil || e != nil {
				t.Fatal("Original accepted native input refused", he, e)
			}
			if h != d.Header {
				t.Fatal("preflight and actual payload disagree")
			}
			assertDocument(t, d, c.Expected.Document)
		})
	}
}
func TestAtari8PalettesModesAndProbe(t *testing.T) {
	r := references(t)
	for standard, pal := range r.Palettes {
		for i := range pal {
			pal[i].A = 255
		}
		got := CanonicalPalette(standard)
		if !reflect.DeepEqual(got, pal) {
			t.Fatal("actual PAL/NTSC palette changed", standard)
		}
		got[0].R ^= 255
		if !reflect.DeepEqual(CanonicalPalette(standard), pal) {
			t.Fatal("palette caller aliases canonical storage")
		}
	}
	for _, m := range r.Modes {
		got, e := ModeInfo("atari8.raw", m.ID)
		if e != nil {
			t.Fatal(e)
		}
		if got.ID != m.ID || got.Label != m.Label || got.Storage != m.Storage || got.ANTIC != m.ANTIC || got.Width != m.Dimensions[0].Width || got.Height != m.Dimensions[0].Height || got.AspectX != m.PixelAspect.Numerator || got.AspectY != m.PixelAspect.Denominator || got.MaxColors != m.MaxColors || got.BitsPerPixel != m.BitsPerPixel || got.RegisterCount != m.Palette.StorableColorEntries || got.BytesPerLine != m.BytesPerLine || got.ScanLinesPerRow != m.ScanLinesPerRow {
			t.Fatal("mode catalogue changed", m.ID, got)
		}
	}
	for _, c := range r.Probe {
		got := Probe(c.Data, c.Filename)
		if len(got) != len(c.Expected) {
			t.Fatal("probe candidates changed", c.Name)
		}
		for i := range got {
			if got[i] != c.Expected[i] {
				t.Fatal("probe confidence/reason/order changed", c.Name, got[i], c.Expected[i])
			}
		}
	}
	for _, c := range r.AutoDecode {
		t.Run("auto/"+c.Name, func(t *testing.T) {
			d, e := DecodeContext(context.Background(), c.Data, Options{Filename: c.Filename})
			if !c.Expected.Accepted {
				if e == nil || d != nil {
					t.Fatal("ambiguous/broken signed input was guessed")
				}
				return
			}
			if e != nil {
				t.Fatal(e)
			}
			assertDocument(t, d, c.Expected.Document)
		})
	}
	if _, e := ModeInfo("atari8.raw", ""); e == nil {
		t.Fatal("raw mode hint omitted")
	}
}
func TestAtari8DecodePreflightOwnershipAndCancellation(t *testing.T) {
	r := references(t)
	var c referenceDecode
	for _, v := range r.Decode {
		if v.Name == "raw/antic-f/pal" {
			c = v
			break
		}
	}
	if c.Name == "" {
		t.Fatal("ownership fixture missing")
	}
	if d, e := DecodeContext(nil, c.Input.Data, c.Input.Options); e == nil || d != nil {
		t.Fatal("nil context accepted")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, e := HeaderContext(ctx, c.Input.Data, c.Input.Options); !errors.Is(e, context.Canceled) {
		t.Fatal("preflight ignored cancellation", e)
	}
	if d, e := DecodeContext(ctx, c.Input.Data, c.Input.Options); !errors.Is(e, context.Canceled) || d != nil {
		t.Fatal("decode ignored cancellation", e)
	}
	bad := c.Input.Options
	bad.ModeID = strings.Repeat("x", 65)
	if _, e := HeaderContext(context.Background(), c.Input.Data, bad); e == nil {
		t.Fatal("excessive mode accepted")
	}
	bad = c.Input.Options
	bad.Profile = &Profile{Hardware: strings.Repeat("x", 129)}
	if _, e := HeaderContext(context.Background(), c.Input.Data, bad); e == nil {
		t.Fatal("excessive profile accepted")
	}
	if _, e := HeaderContext(context.Background(), make([]byte, (64<<20)+1), c.Input.Options); e == nil {
		t.Fatal("oversized primary accepted")
	}
	opts := c.Input.Options
	flag := true
	backing := strings.Repeat("x", 8<<20) + "hint"
	opts.Profile = &Profile{Hardware: backing[len(backing)-4:], VideoStandard: "pal", Interlaced: &flag}
	opts.Palette = CanonicalPalette("pal")
	d, e := DecodeContext(context.Background(), c.Input.Data, opts)
	if e != nil {
		t.Fatal(e)
	}
	if unsafe.StringData(d.Profile.Hardware) == unsafe.StringData(opts.Profile.Hardware) {
		t.Error("result pins caller profile backing")
	}
	flag = false
	opts.Palette[0].R = 111
	opts.Components.Registers[0] = 222
	c.Input.Data[0] ^= 255
	if d.Profile.Interlaced == nil || !*d.Profile.Interlaced || d.Palette[0].R == 111 || d.Native.Registers[0] == 222 || d.Native.Bitmap[0] == c.Input.Data[0] {
		t.Fatal("result aliases caller buffers/profile")
	}
	pixel := d.Pixels.Pix[0]
	d.Indices[0] ^= 255
	d.Palette[0].G ^= 255
	if d.Pixels.Pix[0] != pixel {
		t.Fatal("independently exposed result buffers alias")
	}
	runtime.KeepAlive(backing)
	for _, v := range r.Decode {
		if v.Name == "raw/antic-f/empty-registers" {
			d, e := DecodeContext(context.Background(), v.Input.Data, v.Input.Options)
			if e != nil || d.Native.Registers == nil || len(d.Native.Registers) != 0 {
				t.Fatal("explicit empty native register buffer lost", e)
			}
		}
	}
}
