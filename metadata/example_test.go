package metadata_test

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"

	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/all"
	pngmeta "github.com/rabenauge/picsetgo/metadata/png"
)

func ExampleRegistry_Capabilities() {
	r, err := all.NewRegistry()
	if err != nil {
		panic(err)
	}
	c, err := r.Capabilities("jpeg")
	if err != nil {
		panic(err)
	}
	rating := c.Fields[metadata.Rating]
	fmt.Println(rating.Set, rating.Add)
	fmt.Println(c.Fields[metadata.Keywords].Add)
	// Output:
	// true false
	// true
}

func ExampleRegistry_Update() {
	ctx := context.Background()
	var r metadata.Registry
	if err := r.Register(pngmeta.Adapter{}); err != nil {
		panic(err)
	}

	var input, output bytes.Buffer
	if err := png.Encode(&input, image.NewGray(image.Rect(0, 0, 2, 1))); err != nil {
		panic(err)
	}
	patch := metadata.Patch{
		{Op: metadata.Set, Field: metadata.Title, Values: []string{"Küste"}},
		{Op: metadata.Set, Field: metadata.Keywords, Values: []string{"sea"}},
		{Op: metadata.Add, Field: metadata.Keywords, Values: []string{"sand"}},
	}
	if err := r.Update(ctx, "png", &input, &output, patch); err != nil {
		panic(err)
	}
	m, err := r.Read(ctx, "png", &output)
	if err != nil {
		panic(err)
	}
	fmt.Println(m.Fields[metadata.Title], m.Fields[metadata.Keywords])
	// Output: [Küste] [sea sand]
}

func ExampleRegistry_MapToFormat() {
	ctx := context.Background()
	r, err := all.NewRegistry()
	if err != nil {
		panic(err)
	}

	// Copy only the title and rating to an existing JPEG.
	source := metadata.Fields{
		metadata.Title:       {"North Sea"},
		metadata.Rating:      {"4"},
		metadata.GPSLatitude: {"54.5"},
	}
	plan, err := r.MapToFormat(source, "jpeg", metadata.TransferOptions{
		Fields: []metadata.Field{metadata.Title, metadata.Rating},
		Strict: true,
	})
	if err != nil {
		panic(err)
	}

	var target, output bytes.Buffer
	if err := jpeg.Encode(&target, image.NewGray(image.Rect(0, 0, 2, 1)), nil); err != nil {
		panic(err)
	}
	if err := r.Update(ctx, "jpeg", &target, &output, plan.Patch); err != nil {
		panic(err)
	}
	m, err := r.Read(ctx, "jpeg", &output)
	if err != nil {
		panic(err)
	}
	fmt.Println(m.Fields[metadata.Title], m.Fields[metadata.Rating], m.GPS == nil)
	// Output: [North Sea] [4] true
}

func ExampleExportJSON() {
	// In an application, get m from registry.ReadFile.
	m := &metadata.Metadata{Fields: metadata.Fields{
		metadata.Authors: {"Ada", "Sam"},
		metadata.Title:   {"Harbor"},
	}}
	data, err := metadata.ExportJSON(m)
	if err != nil {
		panic(err)
	}
	patch, err := metadata.ImportJSON(data)
	if err != nil {
		panic(err)
	}
	// Apply the patch with registry.RewriteFile to keep the original.
	for _, change := range patch {
		fmt.Println(change.Op, change.Field, change.Values)
	}
	// Output:
	// set authors [Ada Sam]
	// set title [Harbor]
}
