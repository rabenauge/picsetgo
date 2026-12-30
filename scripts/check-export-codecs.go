//go:build ignore

// Compare PicSetGo AVIF round trips and externally encoded JPEG XL stills.
// Run from the repository root with FFmpeg (libjxl) on PATH.
package main

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/formats/avif"
	_ "github.com/rabenauge/picsetgo/formats/jpegxl"
)

func sample(bits int) *picsetgo.Image {
	r := image.Rect(0, 0, 65, 47)
	img := image.NewNRGBA64(r)
	for y := range r.Dy() {
		for x := range r.Dx() {
			c := color.NRGBA64{R: uint16(x * 1001), G: uint16(y * 1399), B: uint16((x + y) * 587), A: uint16(x * 1023)}
			if x == 64 {
				c.A = 65535
			}
			img.SetNRGBA64(x, y, c)
		}
	}
	if bits == 16 {
		return &picsetgo.Image{Image: img}
	}
	low := image.NewNRGBA(r)
	for y := range r.Dy() {
		for x := range r.Dx() {
			c := img.NRGBA64At(x, y)
			low.SetNRGBA(x, y, color.NRGBA{R: byte(c.R >> 8), G: byte(c.G >> 8), B: byte(c.B >> 8), A: byte(c.A >> 8)})
		}
	}
	return &picsetgo.Image{Image: low}
}

func reference(img image.Image) ([]byte, error) {
	var input bytes.Buffer
	if err := png.Encode(&input, img); err != nil {
		return nil, err
	}
	cmd := exec.Command("ffmpeg", "-v", "error", "-f", "image2pipe", "-c:v", "png", "-i", "pipe:0", "-frames:v", "1", "-c:v", "libjxl", "-distance", "0", "-threads", "1", "-f", "image2pipe", "pipe:1")
	cmd.Stdin = &input
	cmd.Stderr = os.Stderr
	return cmd.Output()
}

func main() {
	fmt.Println("codec input-bits output-bits bytes changed-rgb changed-alpha hidden-rgb max-rgb max-alpha")
	for _, bits := range []int{8, 16} {
		src := sample(bits)
		for _, name := range []string{"avif", "avif-min-q", "libjxl"} {
			var data []byte
			var err error
			switch name {
			case "libjxl":
				data, err = reference(src.Image)
			case "avif-min-q":
				data, err = picsetgo.EncodeBytes(src, "avif", &picsetgo.EncodeOptions{FormatOptions: &avif.EncodeOptions{Lossless: true, Speed: -1}})
			default:
				data, err = picsetgo.EncodeBytes(src, "avif", nil)
			}
			if err != nil {
				panic(err)
			}
			out, err := picsetgo.Decode(data)
			if err != nil {
				panic(err)
			}
			r, err := picsetgo.ComparePixels(context.Background(), src, out)
			if err != nil || r.ComparedPixels != 65*47 {
				panic(fmt.Sprintf("incomplete comparison: %v %v", r, err))
			}
			fmt.Println(name, bits, r.Output.SampleBits, len(data), r.ColorChanges, r.AlphaChanges, r.HiddenRGBChanges, r.MaxRGBDelta, r.MaxAlphaDelta)
		}
	}
}
