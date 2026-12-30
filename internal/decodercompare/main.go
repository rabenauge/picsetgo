// Command decodercompare measures full, in-memory decodes on trusted fixtures.
package main

import (
	"crypto/sha256"
	"encoding/csv"
	"flag"
	"fmt"
	"image"
	"image/draw"
	"image/jpeg"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"time"

	"github.com/rabenauge/picsetgo"
	_ "github.com/rabenauge/picsetgo/formats/all"
)

type reference struct {
	width, height, frames int
	ns                    int64
	pixels                []byte
}

func baseline(data []byte, runs int) (reference, error) {
	img, err := picsetgo.DecodeWithLimits(data, picsetgo.DecodeLimits{})
	if err != nil {
		return reference{}, err
	}
	b := img.Bounds()
	ref := reference{width: b.Dx(), height: b.Dy(), frames: max(1, len(img.Frames))}
	for j := range 16 {
		for i := range 16 {
			r, g, bl, a := img.At(b.Min.X+(2*i+1)*b.Dx()/32, b.Min.Y+(2*j+1)*b.Dy()/32).RGBA()
			for _, v := range []uint32{r, g, bl, a} {
				ref.pixels = append(ref.pixels, byte((v+128)/257))
			}
		}
	}
	times := make([]int64, runs)
	for i := range times {
		start := time.Now()
		decoded, err := picsetgo.DecodeWithLimits(data, picsetgo.DecodeLimits{})
		times[i] = time.Since(start).Nanoseconds()
		if err != nil {
			return ref, err
		}
		runtime.KeepAlive(decoded)
	}
	slices.Sort(times)
	ref.ns = times[runs/2]
	return ref, nil
}

type benchmark struct {
	memory, peak bool
	runs         int
	workers      []*worker
	out          *csv.Writer
	counts       map[string]int
}

func (b *benchmark) measure(suite string, data []byte) error {
	if len(data) == 0 || len(data) > 64<<20 {
		return fmt.Errorf("expected 1 byte to 64 MiB per worker input, got %d bytes", len(data))
	}
	info, err := picsetgo.Identify(data)
	if err != nil {
		return err
	}
	if suite == "corpus" {
		b.counts[info.Format]++
	}
	if b.memory {
		return b.memoryRow(suite, info.Format, data)
	}
	ref, err := baseline(data, b.runs)
	if err != nil {
		return fmt.Errorf("%s: %w", info.Format, err)
	}
	record := []string{suite, info.Format, fmt.Sprintf("%x", sha256.Sum256(data)), strconv.Itoa(len(data)), strconv.Itoa(ref.width), strconv.Itoa(ref.height), strconv.Itoa(ref.frames), strconv.FormatInt(ref.ns, 10)}
	for _, w := range b.workers {
		r, err := w.measure(data, ref)
		if err != nil {
			return err
		}
		ns := ""
		if r.ns > 0 {
			ns = strconv.FormatInt(r.ns, 10)
		}
		record = append(record, r.status, r.loader, ns, r.mae)
	}
	if err := b.out.Write(record); err != nil {
		return err
	}
	b.out.Flush()
	return b.out.Error()
}

// Add two fixed-size workloads to the mostly small format-compatibility cases.
func eachPhoto(root string, visit func(string, image.Point, []byte) error) error {
	original, err := os.ReadFile(filepath.Join(root, "testimgs/netpbm/blackbuck.ascii.ppm"))
	if err != nil {
		return err
	}
	photo, err := picsetgo.Decode(original)
	if err != nil {
		return err
	}
	for _, size := range []image.Point{image.Pt(512, 512), image.Pt(1920, 1080)} {
		dst := image.NewNRGBA(image.Rectangle{Max: size})
		for y := 0; y < size.Y; y += photo.Bounds().Dy() {
			for x := 0; x < size.X; x += photo.Bounds().Dx() {
				draw.Draw(dst, photo.Bounds().Add(image.Pt(x, y)), photo.Image, photo.Bounds().Min, draw.Src)
			}
		}
		formats := []string{"bmp", "gif", "jpeg", "png", "qoi", "tga", "tiff", "webp"}
		if size.X == 512 {
			formats = append(formats, "avif", "jp2", "j2k", "openexr", "dds")
		}
		for _, format := range formats {
			var opts picsetgo.EncodeOptions
			if format == "jpeg" {
				opts.FormatOptions = &jpeg.Options{Quality: 85}
			}
			data, err := picsetgo.EncodeBytes(&picsetgo.Image{Image: dst}, format, &opts)
			if err != nil {
				return fmt.Errorf("generate %s: %w", format, err)
			}
			info, err := picsetgo.Identify(data)
			if err != nil || info.Format != format {
				return fmt.Errorf("identify %s: %+v %v", format, info, err)
			}
			if err := visit(format, size, data); err != nil {
				return err
			}
		}
	}
	return nil
}

func run() error {
	runtime.GOMAXPROCS(1)
	runs := flag.Int("runs", 7, "odd number of timed decodes per engine and input")
	path := flag.String("worker", "build/decoder-compare/worker", "native worker executable")
	memory := flag.Bool("memory", false, "measure Go heap allocation without external workers")
	peak := flag.Bool("peak", false, "also measure Linux peak RSS for each input")
	child := flag.Int("peak-child", 0, "read a single input of this size from stdin")
	photos := flag.Bool("photos", true, "include fixed-size photo workloads")
	flag.Parse()
	if *child != 0 {
		return measurePeak(*child)
	}
	if *peak && (runtime.GOOS != "linux" || !*memory) {
		return fmt.Errorf("-peak requires Linux and -memory")
	}
	if flag.NArg() != 1 || *runs < 1 || *runs > 999 || *runs%2 == 0 {
		return fmt.Errorf("expected a corpus directory and odd -runs between 1 and 999")
	}
	files, err := os.ReadDir(flag.Arg(0))
	if err != nil {
		return err
	}
	out := csv.NewWriter(os.Stdout)
	out.Comma = '\t'
	b := benchmark{memory: *memory, peak: *peak, runs: *runs, out: out, counts: map[string]int{}}
	header := []string{"suite", "format", "sha256", "bytes", "width", "height", "frames"}
	if *memory {
		header = append(header, "allocated_bytes", "allocations")
		if *peak {
			header = append(header, "peak_rss_kib")
		}
	} else {
		header = append(header, "picsetgo_ns")
		for _, name := range []string{"magick", "vips", "qt"} {
			w := &worker{name: name, path: *path, runs: *runs}
			if err := w.start(); err != nil {
				return err
			}
			defer w.close()
			b.workers = append(b.workers, w)
			for _, key := range []string{"status", "loader", "ns", "mae"} {
				header = append(header, name+"_"+key)
			}
		}
	}
	if err := out.Write(header); err != nil {
		return err
	}
	if *photos {
		err := eachPhoto(".", func(_ string, _ image.Point, data []byte) error {
			return b.measure("photo", data)
		})
		if err != nil {
			return err
		}
	}
	for _, f := range files {
		if !f.Type().IsRegular() {
			continue
		}
		data, err := os.ReadFile(filepath.Join(flag.Arg(0), f.Name()))
		if err != nil {
			return err
		}
		if err = b.measure("corpus", data); err != nil {
			return fmt.Errorf("%s: %w", f.Name(), err)
		}
	}
	out.Flush()
	if err := out.Error(); err != nil {
		return err
	}
	if len(b.counts) == 0 {
		return fmt.Errorf("no regular files in corpus %q", flag.Arg(0))
	}
	for _, key := range picsetgo.RegisteredFormats() {
		if b.counts[key] == 0 {
			fmt.Fprintln(os.Stderr, "missing decoder", key)
		}
	}
	return nil
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
