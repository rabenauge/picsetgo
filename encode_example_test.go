package picsetgo_test

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"io"

	"github.com/rabenauge/picsetgo"
)

func ExampleEncode() {
	img := &picsetgo.Image{Image: image.NewGray(image.Rect(0, 0, 2, 1))}
	var output bytes.Buffer
	err := picsetgo.Encode(&output, img, "png", &picsetgo.EncodeOptions{
		Animation:     picsetgo.AnimationFirstFrame,
		FormatOptions: &picsetgo.PNGOptions{CompressionLevel: png.BestCompression},
	})
	if err != nil {
		panic(err)
	}
	decoded, err := png.Decode(&output)
	if err != nil {
		panic(err)
	}
	fmt.Println(decoded.Bounds().Size())
	// Output: (2,1)
}

// In a real extension package, replace this illustrative PNG wrapper with the
// new codec. Registration does not require changes to picsetgo's dispatcher.
type exampleEncoder struct{}

func (exampleEncoder) FormatInfo() picsetgo.ExportFormatInfo {
	return picsetgo.ExportFormatInfo{
		FormatInfo: picsetgo.FormatInfo{
			Format: "example-png", Extensions: []string{".examplepng"},
			MimeTypes: []string{"image/png"},
		},
		SupportsTransparency: true, SupportsPartialAlpha: true, MaxBitDepth: 16,
	}
}

func (exampleEncoder) Encode(w io.Writer, img *picsetgo.Image, options any) error {
	if options != nil {
		return fmt.Errorf("%w: example-png expects nil options", picsetgo.ErrInvalidEncodeOptions)
	}
	return png.Encode(w, img.Image)
}

func ExampleRegisterEncoder() {
	// Extension packages typically do this in init().
	if err := picsetgo.RegisterEncoder(exampleEncoder{}); err != nil {
		panic(err)
	}
	img := &picsetgo.Image{Image: image.NewGray(image.Rect(0, 0, 2, 1))}
	data, err := picsetgo.EncodeBytes(img, "example-png", nil)
	if err != nil {
		panic(err)
	}
	_ = data
}
