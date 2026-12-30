// Command inspect lists document layers and selects a stored preview by size.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"

	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/all"
)

func main() {
	size := flag.Int("size", 128, "desired preview width and height in pixels")
	flag.Parse()
	if flag.NArg() != 1 || *size <= 0 {
		log.Fatal("usage: inspect [-size 128] IMAGE")
	}
	r, err := all.NewRegistry()
	if err != nil {
		log.Fatal(err)
	}
	m, err := r.ReadFile(context.Background(), "", flag.Arg(0))
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("format=%s variant=%q %dx%d\n", m.Format, m.Variant, m.Width, m.Height)
	if d := m.Document; d != nil {
		fmt.Printf("Canvas %dx%d\n", d.Width, d.Height)
		if d.LayerCount != nil {
			fmt.Printf("Layer count (groups excluded) %d\n", *d.LayerCount)
		}
		for _, layer := range d.Layers {
			fmt.Printf("depth=%d group=%t name=%q blend=%q\n", layer.Depth, layer.Group, layer.Name, layer.BlendMode)
		}
	}

	// An empty type considers thumbnails, previews, icons and mip levels.
	i, err := metadata.SelectPreview(m.Previews, "", *size, *size)
	if errors.Is(err, metadata.ErrNoPreview) {
		fmt.Println("No matching stored preview")
		return
	}
	if err != nil {
		log.Fatal(err)
	}
	p := m.Previews[i]
	fmt.Printf("Selected %s %dx%d from %q\n", p.Type, p.Width, p.Height, p.Source)
	if p.Valid == nil {
		fmt.Println("Preview pixels have not been verified")
	}
}
