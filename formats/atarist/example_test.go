package atarist_test

import (
	"bytes"
	"context"
	"fmt"
	"image/color"

	"github.com/rabenauge/picsetgo/formats/atarist"
)

func ExampleEncodeContext() {
	raster := atarist.Raster{
		ModeID: "st-low", Width: 320, Height: 200,
		Indices: make([]byte, 320*200),
		Palette: []color.NRGBA{{A: 255}, {R: 255, G: 255, B: 255, A: 255}},
	}
	raster.Indices[0] = 1
	var out bytes.Buffer
	warnings, err := atarist.EncodeContext(context.Background(), &out, raster, "atari-st.degas", atarist.EncodeOptions{})
	fmt.Println(out.Len(), len(warnings), err)
	// Output: 32034 0 <nil>
}
