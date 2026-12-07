package netpbm

import (
	"context"
	"image"
	"image/color"
	"testing"
)

func TestSampledConvertRejectsMissingColors(t *testing.T) {
	var nilColor *color.NRGBA
	paletted := image.NewPaletted(image.Rect(0, 0, 1, 1), color.Palette{color.Black})
	paletted.Pix[0] = 1
	for name, input := range map[string]image.Image{
		"nil-color":             sampleGenericImage{image.Rect(0, 0, 1, 1), nil},
		"typed-nil-color":       sampleGenericImage{image.Rect(0, 0, 1, 1), nilColor},
		"missing-palette-entry": paletted,
	} {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if v := recover(); v != nil {
					t.Errorf("invalid source panicked: %v", v)
				}
			}()
			if result, err := ConvertSamplesContext(context.Background(), input, SampleConvertOptions{FormatID: "netpbm.pam", ModeID: "rgb-alpha"}); err == nil || result != nil {
				t.Fatal("missing color accepted")
			}
		})
	}
}

func TestSampledRenderRejectsIncompatibleFloatChannelModel(t *testing.T) {
	for _, model := range []string{"rgb-alpha", "grayscale-alpha", "rgb", "unknown"} {
		t.Run(model, func(t *testing.T) {
			defer func() {
				if v := recover(); v != nil {
					t.Errorf("invalid sample layout panicked: %v", v)
				}
			}()
			source := &SampledImage{Header: SampleHeader{Width: 1, Height: 1, Channels: 1, SampleType: "float32", ChannelModel: model, ScaleFactor: 1}, Floats: []float32{1}, RowOrder: "bottom-up"}
			if result, err := RenderSamplesContext(context.Background(), source, PreviewOptions{}); err == nil || result != nil {
				t.Fatal("incompatible float channel model accepted")
			}
		})
	}
}
