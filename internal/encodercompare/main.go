// Command encodercompare times in-memory exports and checks every output
// against the same straight-alpha PNG inputs using independent Go readers.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"log"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"time"

	"github.com/rabenauge/picsetgo"
	_ "github.com/rabenauge/picsetgo/formats/jpeg"
	webpenc "github.com/rabenauge/picsetgo/formats/webp"
	"golang.org/x/image/webp"
)

func straight(src image.Image) *image.NRGBA {
	if p, ok := src.(*image.NRGBA); ok && p.Stride == 4*p.Rect.Dx() {
		return p
	}
	dst := image.NewNRGBA(src.Bounds())
	for y := dst.Rect.Min.Y; y < dst.Rect.Max.Y; y++ {
		for x := dst.Rect.Min.X; x < dst.Rect.Max.X; x++ {
			p := src.At(x, y)
			// Avoid premultiplication and rounding when a VP8X file has an alpha plane.
			if v, ok := p.(color.NYCbCrA); ok {
				r, g, b := color.YCbCrToRGB(v.Y, v.Cb, v.Cr)
				dst.SetNRGBA(x, y, color.NRGBA{r, g, b, v.A})
			} else {
				dst.SetNRGBA(x, y, color.NRGBAModel.Convert(p).(color.NRGBA))
			}
		}
	}
	return dst
}

// The fixture generator may clear RGB on fully transparent rows.
// Supply identical, nonzero hidden colors to every encoder.
func markTransparent(src *image.NRGBA) {
	for i := 0; i < len(src.Pix); i += 4 {
		if src.Pix[i+3] == 0 {
			src.Pix[i], src.Pix[i+1], src.Pix[i+2] = byte(i/4), 73, 191
		}
	}
}

type quality struct {
	psnr          string
	alpha, hidden int
}

func compare(src, decoded *image.NRGBA) (quality, error) {
	var q quality
	if src.Rect != decoded.Rect {
		return q, fmt.Errorf("dimensions changed to %v", decoded.Rect)
	}
	var squared uint64
	for i := 0; i < len(src.Pix); i += 4 {
		a, b := src.Pix[i:i+4], decoded.Pix[i:i+4]
		if a[3] != b[3] {
			q.alpha++
		}
		if a[3] == 0 && !bytes.Equal(a[:3], b[:3]) {
			q.hidden++
		}
		for c := range 3 {
			d := int(a[c]) - int(b[c])
			squared += uint64(d * d)
		}
	}
	q.psnr = "exact"
	if squared > 0 {
		q.psnr = fmt.Sprintf("%.2f", 10*math.Log10(255*255*3*float64(len(src.Pix)/4)/float64(squared)))
	}
	return q, nil
}

func verify(src *image.NRGBA, mode string, file []byte) (quality, error) {
	var img image.Image
	var err error
	r := bytes.NewReader(file)
	switch mode {
	case "png":
		img, err = png.Decode(r)
	case "jpeg":
		img, err = jpeg.Decode(r)
	default:
		img, err = webp.Decode(r)
	}
	if err != nil {
		return quality{}, err
	}
	return compare(src, straight(img))
}

func encode(src *image.NRGBA, mode string, runs int) (int64, []byte, error) {
	img := &picsetgo.Image{Image: src}
	opts := &picsetgo.EncodeOptions{}
	switch mode {
	case "jpeg":
		opts.FormatOptions = &jpeg.Options{Quality: 85}
	case "webp85":
		mode = "webp"
		opts.FormatOptions = &webpenc.EncodeOptions{Quality: 85}
	}
	samples := make([]int64, runs)
	var file []byte
	var err error
	for i := -1; i < runs; i++ {
		start := time.Now()
		file, err = picsetgo.EncodeBytes(img, mode, opts)
		dt := time.Since(start)
		if err != nil {
			return 0, nil, err
		}
		if i >= 0 {
			samples[i] = dt.Nanoseconds()
		}
	}
	slices.Sort(samples)
	return samples[runs/2], file, nil
}

func native(worker, engine, mode string, src *image.NRGBA, runs int) (int64, []byte, error) {
	cmd := exec.Command(worker, engine, mode, strconv.Itoa(src.Rect.Dx()), strconv.Itoa(src.Rect.Dy()), strconv.FormatBool(!src.Opaque()), strconv.Itoa(runs))
	cmd.Stdin = bytes.NewReader(src.Pix)
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	if err != nil {
		return 0, nil, err
	}
	line, file, ok := bytes.Cut(out, []byte{'\n'})
	if !ok || len(file) == 0 {
		return 0, nil, fmt.Errorf("invalid worker output")
	}
	ns, err := strconv.ParseInt(string(line), 10, 64)
	return ns, file, err
}

func main() {
	worker := flag.String("worker", "", "native encoder worker")
	runs := flag.Int("runs", 3, "odd number of measured encodes")
	flag.Parse()
	if flag.NArg() != 1 || *runs < 1 || *runs > 999 || *runs%2 == 0 || *worker == "" {
		log.Fatal("expected -worker, odd -runs in 1..999 and corpus directory")
	}
	fmt.Printf("Median of %d in-memory encodes after one warm-up. RGB PSNR includes transparent pixels.\n\n", *runs)
	fmt.Println("JPEG and webp85 use quality 85. The webp mode requests lossless compression. Alpha and hidden RGB changes count pixels.")
	fmt.Println()
	fmt.Println("| Source | Mode | Encoder | ms | Bytes | RGB dB | Alpha changes | Hidden RGB changes |")
	fmt.Println("|---|---|---|---:|---:|---:|---:|---:|")
	for _, name := range []string{"photo", "alpha"} {
		data, err := os.ReadFile(filepath.Join(flag.Arg(0), "encode-"+name+".png"))
		if err != nil {
			log.Fatal(err)
		}
		img, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			log.Fatal(err)
		}
		src := straight(img)
		markTransparent(src)
		for _, mode := range []string{"jpeg", "png", "webp", "webp85"} {
			if mode == "jpeg" && !src.Opaque() {
				continue
			}
			for _, engine := range []string{"PicSetGo", "ImageMagick", "libvips", "Qt"} {
				var file []byte
				var ns int64
				if engine == "PicSetGo" {
					ns, file, err = encode(src, mode, *runs)
				} else {
					ns, file, err = native(*worker, engine, mode, src, *runs)
				}
				if err != nil {
					log.Fatalf("%s %s %s: %v", name, mode, engine, err)
				}
				q, err := verify(src, mode, file)
				if err != nil {
					log.Fatalf("%s %s %s verification: %v", name, mode, engine, err)
				}
				fmt.Printf("| %s | %s | %s | %.2f | %d | %s | %d | %d |\n", name, mode, engine, float64(ns)/1e6, len(file), q.psnr, q.alpha, q.hidden)
			}
		}
	}
}
