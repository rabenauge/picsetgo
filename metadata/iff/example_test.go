package iff_test

import (
	"context"
	"fmt"
	"os"

	"github.com/rabenauge/picsetgo/metadata/iff"
)

// Inspect the stored palette in the repository's HAM8 sample without
// decoding the bitmap or registering a pixel decoder.
func ExampleAdapter_Read() {
	f, err := os.Open("../../testimgs/iff/ilbm_ham8_aga_gradient.iff")
	if err != nil {
		panic(err)
	}
	defer f.Close()

	m, err := (iff.Adapter{}).Read(context.Background(), f)
	if err != nil {
		panic(err)
	}
	if r := m.Retro; r != nil {
		fmt.Println(m.Variant, m.Technical.ColorModel, r.Chipset)
		fmt.Println(r.Bitplanes, "bitplanes,", len(r.Palette), "stored colors")
	}
	// Output:
	// ILBM HAM8 AGA
	// 8 bitplanes, 64 stored colors
}
