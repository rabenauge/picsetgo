package decoded_test

import (
	"bytes"
	"context"
	"fmt"
	"image"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/all"
	"github.com/rabenauge/picsetgo/metadata/decoded"
)

func ExampleEncodeBytes() {
	ctx := context.Background()
	r, err := all.NewRegistry()
	if err != nil {
		panic(err)
	}
	img := &picsetgo.Image{Image: image.NewGray(image.Rect(0, 0, 2, 1))}
	src := &metadata.Metadata{Fields: metadata.Fields{
		metadata.Title:        {"At sea"},
		metadata.CameraSerial: {"1234"},
	}}
	data, plan, err := decoded.EncodeBytes(ctx, r, img, "png", decoded.EncodeOptions{
		Source:   src,
		Transfer: metadata.ConversionOptions{Policy: metadata.PolicyPrivacy, Strict: true},
	})
	if err != nil {
		panic(err)
	}
	m, err := r.Read(ctx, "png", bytes.NewReader(data))
	if err != nil {
		panic(err)
	}
	// Deliberate policy exclusions do not count as skipped fields.
	_, hasSerial := m.Fields[metadata.CameraSerial]
	fmt.Println(m.Fields[metadata.Title], hasSerial, len(plan.Skipped))
	// Output: [At sea] false 0
}
