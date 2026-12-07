package picsetgo_test

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"testing"

	"github.com/rabenauge/picsetgo"
	_ "github.com/rabenauge/picsetgo/formats/all"
)

func TestNativeEncodersRejectInvalidPaletteValues(t *testing.T) {
	for _, format := range []string{"koala", "artstudio", "ilbm"} {
		for _, invalid := range []string{"typed-nil", "index"} {
			t.Run(format+"-"+invalid, func(t *testing.T) {
				width := 160
				if format == "artstudio" {
					width = 320
				}
				palette := color.Palette{color.NRGBA{A: 255}}
				if invalid == "typed-nil" {
					var nilColor *color.NRGBA
					palette[0] = nilColor
				}
				src := image.NewPaletted(image.Rect(0, 0, width, 200), palette)
				if invalid == "index" {
					src.Pix[0] = 1
				}
				var dst bytes.Buffer
				err := picsetgo.Encode(&dst, &picsetgo.Image{Image: src}, format, nil)
				var validation *picsetgo.EncodeValidationError
				if !errors.As(err, &validation) || dst.Len() != 0 {
					t.Fatalf("invalid palette: error=%v bytes=%d", err, dst.Len())
				}
			})
		}
	}
}

// Rejecting foreign option types is required by the upstream Encoder contract.
func TestNativeEncodersValidateUpstreamFormatOptions(t *testing.T) {
	for _, format := range []string{"koala", "artstudio", "ilbm"} {
		t.Run(format, func(t *testing.T) {
			width := 160
			if format == "artstudio" {
				width = 320
			}
			src := image.NewPaletted(image.Rect(0, 0, width, 200), color.Palette{color.NRGBA{A: 255}})
			img := &picsetgo.Image{Image: src}
			var typedNil any = (*picsetgo.C64EncodeOptions)(nil)
			if format == "ilbm" {
				typedNil = (*picsetgo.ILBMEncodeOptions)(nil)
			}
			baseline, err := picsetgo.EncodeBytes(img, format, nil)
			if err != nil || len(baseline) == 0 {
				t.Fatalf("default export: %v", err)
			}
			for _, value := range []any{nil, typedNil} {
				got, err := picsetgo.EncodeBytes(img, format, &picsetgo.EncodeOptions{FormatOptions: value})
				if err != nil || !bytes.Equal(got, baseline) {
					t.Fatalf("nil defaults: %v", err)
				}
			}
			wrong := []any{42, picsetgo.PNGOptions{}, &picsetgo.PNGOptions{}}
			if format == "ilbm" {
				wrong = append(wrong, &picsetgo.C64EncodeOptions{}, &picsetgo.ILBMEncodeOptions{Hardware: "invalid"})
			} else {
				badBackground := uint8(16)
				wrong = append(wrong, &picsetgo.ILBMEncodeOptions{}, &picsetgo.C64EncodeOptions{Background: &badBackground}, &picsetgo.C64EncodeOptions{DisplayPalette: color.Palette{color.NRGBA{A: 255}}})
			}
			for _, value := range wrong {
				var dst bytes.Buffer
				err := picsetgo.Encode(&dst, img, format, &picsetgo.EncodeOptions{FormatOptions: value})
				if !errors.Is(err, picsetgo.ErrInvalidEncodeOptions) || dst.Len() != 0 {
					t.Fatalf("%T: err=%v bytes=%d", value, err, dst.Len())
				}
			}
			// Native encoders must also participate in extension and Data URL discovery.
			info, err := picsetgo.ExportFormat(format)
			if err != nil {
				t.Fatal(err)
			}
			found, err := picsetgo.ExportFormatByExtension(info.Extensions[0])
			if err != nil || found.Format != format {
				t.Fatalf("extension lookup: %+v %v", found, err)
			}
			if info.SupportsAnimation || info.SupportsPartialAlpha || info.SupportsTransparency != (format == "ilbm") {
				t.Fatalf("capabilities: %+v", info)
			}
			url, err := picsetgo.EncodeDataURLAs(img, format, nil)
			if err != nil || len(url) < len(baseline) {
				t.Fatalf("Data URL: %v", err)
			}
		})
	}
}
