package radiance

import (
	"bufio"
	"fmt"
	"image"
	"io"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/radiancefmt"
)

type encoder struct{ encoding string }

func init() {
	for _, mode := range []string{rgbeFormat, xyzeFormat} {
		if err := picsetgo.RegisterEncoder(encoder{encoding: mode}); err != nil {
			panic(err)
		}
	}
}

func (e encoder) FormatInfo() picsetgo.ExportFormatInfo {
	info := picsetgo.FormatInfo{
		Format: "radiance", Description: "Radiance HDR (RGBE)",
		Extensions: []string{".hdr", ".pic", ".rgbe"}, MimeTypes: []string{mimeType},
	}
	if e.encoding == xyzeFormat {
		info.Format = "xyze"
		info.Description = "Radiance HDR (XYZE)"
		info.Extensions = []string{".xyze"}
	}
	return picsetgo.ExportFormatInfo{FormatInfo: info, MaxBitDepth: 8}
}

// Encode writes Radiance RGBE. For XYZE output, use the shared encoder
// registry with format "xyze".
func Encode(w io.Writer, img image.Image) error {
	decoded, ok := img.(*picsetgo.Image)
	if !ok {
		decoded = &picsetgo.Image{Image: img}
	}
	return picsetgo.Encode(w, decoded, "radiance", nil)
}

func (e encoder) Encode(w io.Writer, img *picsetgo.Image, options any) error {
	if options != nil {
		return fmt.Errorf("%w: Radiance does not use format options", picsetgo.ErrInvalidEncodeOptions)
	}
	bounds := img.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	if err := imagelimit.Dimensions(width, height); err != nil {
		return fmt.Errorf("radiance: %w", err)
	}
	h := defaultHeader(e.encoding)
	h.Width, h.Height = width, height
	native, _ := img.Image.(*HDRImage)
	if native != nil {
		src := native.header
		h.exposure, h.correction, h.pixelAspect = src.exposure, src.correction, src.pixelAspect
		h.primaries, h.rgbToXYZ, h.hasPrimaries = src.primaries, src.rgbToXYZ, src.hasPrimaries
	} else if e.encoding == rgbeFormat {
		h.primaries, h.rgbToXYZ, h.hasPrimaries = srgbPrimaries, srgbToXYZ, true
	}
	sample, err := exportPixelSampler(img.Image, native, h)
	if err != nil {
		return err
	}
	output := bufio.NewWriter(w)
	if err := writeHeader(output, h); err != nil {
		return err
	}
	if radiancefmt.CanUseRLE(width) {
		if err := writeRLE(output, bounds, sample); err != nil {
			return err
		}
	} else {
		for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
			for x := bounds.Min.X; x < bounds.Max.X; x++ {
				p, err := sample(x, y)
				if err != nil {
					return fmt.Errorf("radiance: pixel (%d, %d): %w", x, y, err)
				}
				if _, err := output.Write(p[:]); err != nil {
					return err
				}
			}
		}
	}
	return output.Flush()
}

func writeHeader(w io.Writer, h header) error {
	if _, err := fmt.Fprintf(w, "%s\nFORMAT=%s\n", radianceMagic, h.Encoding); err != nil {
		return err
	}
	if h.exposure != 1 {
		if _, err := fmt.Fprintf(w, "EXPOSURE=%g\n", h.exposure); err != nil {
			return err
		}
	}
	if c := h.correction; c != [3]float64{1, 1, 1} {
		if _, err := fmt.Fprintf(w, "COLORCORR=%g %g %g\n", c[0], c[1], c[2]); err != nil {
			return err
		}
	}
	if h.hasPrimaries {
		p := h.primaries
		if _, err := fmt.Fprintf(w, "PRIMARIES=%g %g %g %g %g %g %g %g\n", p[0], p[1], p[2], p[3], p[4], p[5], p[6], p[7]); err != nil {
			return err
		}
	}
	if h.pixelAspect != 1 {
		if _, err := fmt.Fprintf(w, "PIXASPECT=%g\n", h.pixelAspect); err != nil {
			return err
		}
	}
	_, err := fmt.Fprintf(w, "\n-Y %d +X %d\n", h.Height, h.Width)
	return err
}

func exportPixelSampler(img image.Image, native *HDRImage, h header) (func(int, int) (pixel, error), error) {
	if native != nil && native.header.Encoding == h.Encoding {
		return func(x, y int) (pixel, error) {
			return native.pixels[y*h.Width+x], nil
		}, nil
	}
	fromSRGB, ok := h.toLinearSRGB().inverse()
	if !ok {
		return nil, fmt.Errorf("radiance: cannot convert to the output primaries")
	}
	linearSample := linearSource(img)
	if native != nil {
		// The output retains EXPOSURE. Convert the stored values directly
		// so that a very small exposure cannot overflow an intermediate.
		linearSample = func(x, y int) [3]float64 {
			values := pixelSamples(native.pixels[y*h.Width+x])
			for i := range values {
				values[i] /= native.header.correction[i]
				if native.header.Encoding == xyzeFormat {
					values[i] /= luminousEfficacy
				}
			}
			return native.linearRGB.apply(values)
		}
	}
	return func(x, y int) (pixel, error) {
		values := fromSRGB.apply(linearSample(x, y))
		for i := range values {
			if h.Encoding == xyzeFormat {
				values[i] *= luminousEfficacy
			}
			values[i] *= h.correction[i]
		}
		return packPixel(values)
	}, nil
}

func linearSource(img image.Image) func(int, int) [3]float64 {
	if native, ok := img.(interface {
		PremultipliedRGBAFloat32At(x, y int) (r, g, b, a float32)
	}); ok {
		return func(x, y int) [3]float64 {
			r, g, b, _ := native.PremultipliedRGBAFloat32At(x, y)
			return [3]float64{float64(r), float64(g), float64(b)}
		}
	}
	return func(x, y int) [3]float64 {
		r, g, b, a := img.At(x, y).RGBA()
		if a == 0 {
			return [3]float64{}
		}
		// Go's associated samples are sRGB. Linearize the straight color
		// first, then composite against black for the opaque output.
		alpha := float64(a) / 65535
		return [3]float64{alpha * srgbToLinear(float64(r)/float64(a)), alpha * srgbToLinear(float64(g)/float64(a)),
			alpha * srgbToLinear(float64(b)/float64(a))}
	}
}

func writeRLE(w io.Writer, bounds image.Rectangle, sample func(int, int) (pixel, error)) error {
	width := bounds.Dx()
	channels := make([]byte, width*4)
	encoded := make([]byte, 0, len(channels)+4*(width/128+1)+4)
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for i := range width {
			x := bounds.Min.X + i
			p, err := sample(x, y)
			if err != nil {
				return fmt.Errorf("radiance: pixel (%d, %d): %w", x, y, err)
			}
			for c, value := range p {
				channels[c*width+i] = value
			}
		}
		encoded = append(encoded[:0], 2, 2, byte(width>>8), byte(width))
		for channel := range 4 {
			encoded = appendComponentRLE(encoded, channels[channel*width:][:width])
		}
		if _, err := w.Write(encoded); err != nil {
			return err
		}
	}
	return nil
}
