package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"github.com/rabenauge/picsetgo/metadata"
	"image/jpeg"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/rabenauge/picsetgo"
	_ "github.com/rabenauge/picsetgo/formats/all"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

// The Basis CLI file supplies these functions when Basis is included.
var matchBasisTexture func([]byte) bool
var decodeBasisMipmap func(io.Reader, int) (*picsetgo.Image, error)

// The BLP CLI file supplies these functions when BLP is included in the build.
var matchBLPTexture func([]byte) bool
var decodeBLPMipmap func(r io.Reader, level int) (*picsetgo.Image, error)

// The DDS CLI file supplies this function when DDS is included in the build.
var decodeDDSMipmap func(r io.Reader, level int) (*picsetgo.Image, error)

// The KTX2 CLI file supplies these functions when KTX2 is included in the build.
var matchKTX2Texture func([]byte) bool
var decodeKTX2Mipmap func(r io.Reader, level int) (*picsetgo.Image, error)
var ktx2EncodeOptions func(mipmaps, pvrtc2BPP int) any

// The TIM CLI file supplies the bit-depth option in builds including TIM.
var timEncodeOptions func(string) (any, error)

// The WebP CLI file supplies encoder options in builds including WebP.
var webpOptions func(quality int, lowMemory, fast bool) any

var tgaRLEOptions func() any
var fitsOptions func(int) any
var ddsEncodeOptions, gnfEncodeOptions func(mipmaps int, linear bool, compression string) any
var matchGTXTexture func([]byte) bool
var decodeGTXTexture func(r io.Reader, index, level int) (*picsetgo.Image, error)
var matchXTXTexture func([]byte) bool
var decodeXTXTexture func(r io.Reader, index, level int) (*picsetgo.Image, error)
var decodeTXTRMipmap func(io.Reader, int) (*picsetgo.Image, error)
var matchGXTTexture func([]byte) bool
var decodeGXTTexture func(r io.Reader, index, level int) (*picsetgo.Image, error)
var matchCTPKTexture func([]byte) bool
var decodeCTPKTexture func(r io.Reader, index, level int) (*picsetgo.Image, error)
var matchGNFTexture func([]byte) bool
var decodeGNFTexture func(r io.Reader, index, level int) (*picsetgo.Image, error)
var bntxEncodeOptions func(name string, mipmaps int, linear bool) any
var matchBNTXTexture func([]byte) bool
var decodeBNTXTexture func(r io.Reader, index, level int) (*picsetgo.Image, error)

// The TPL CLI file supplies these functions when TPL is included in the build.
var matchTPLTexture func([]byte) bool
var decodeTPLTexture func(r io.Reader, index, level int) (*picsetgo.Image, error)
var tplEncodeOptions func(pixel, palette string, mipmaps int) (any, error)

func hasTextureSelection() bool {
	return decodeTPLTexture != nil || decodeBNTXTexture != nil || decodeCTPKTexture != nil ||
		decodeGXTTexture != nil || decodeGNFTexture != nil || decodeGTXTexture != nil || decodeXTXTexture != nil
}

func hasMipSelection() bool {
	return hasTextureSelection() || decodeBasisMipmap != nil || decodeBLPMipmap != nil || decodeKTX2Mipmap != nil || decodeTXTRMipmap != nil
}

// run owns its flag state and borrows the output writers for one invocation.
// name is the executable name displayed by flag help.
func run(name string, args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet(name, flag.ContinueOnError)
	flags.SetOutput(stderr)
	exportFormats := strings.Join(picsetgo.RegisteredExportFormats(), ", ")
	outPath := flags.String("o", "", "output image path")
	outFormat := flags.String("format", "", "output format: "+exportFormats+" (default: inferred from -o, otherwise png)")
	animation := flags.String("animation", "auto", "animation export: auto, first, or all (all rejects formats without animation support)")
	jpegQuality := jpeg.DefaultQuality
	if _, err := picsetgo.ExportFormat("jpeg"); err == nil {
		flags.IntVar(&jpegQuality, "jpeg-quality", jpeg.DefaultQuality, "JPEG quality (1–100)")
	}
	var ilbm24Bit bool
	var webpQuality int
	var webpLowMemory, webpFast bool
	if webpOptions != nil {
		flags.IntVar(&webpQuality, "webp-quality", 0, "WebP compression: 0 for lossless, 1–100 for lossy quality")
		flags.BoolVar(&webpFast, "webp-fast", false, "Use faster lossless WebP compression (may increase file size)")
		flags.BoolVar(&webpLowMemory, "webp-low-memory", false, "Reduce memory use for lossless WebP output (may increase file size)")
	}
	if _, err := picsetgo.ExportFormat("ilbm"); err == nil {
		flags.BoolVar(&ilbm24Bit, "ilbm-24bit", false, "write a 24-bit planar RGB image on ILBM export")
	}
	var timOptions any
	if timEncodeOptions != nil {
		flags.Func("tim-bpp", "TIM output bits per pixel (4, 8, 16 or 24; default 16)", func(value string) error {
			var err error
			timOptions, err = timEncodeOptions(value)
			return err
		})
	}
	var mipLevel, textureIndex, tplMipmaps, ktx2Mipmaps, pvrtc2BPP int
	var tplPixel, tplPalette, textureUsage string
	if hasMipSelection() || decodeDDSMipmap != nil {
		flags.IntVar(&mipLevel, "mip-level", 0, "Basis, BLP, BNTX, CTPK, DDS, GNF, GTX, GXT, KTX2, TPL, TXTR or XTX mip level (0 is the largest image)")
		textureUsage = " [-mip-level level]"
	}
	var fitsBitpix int
	if fitsOptions != nil {
		flags.IntVar(&fitsBitpix, "fits-bitpix", 0, "FITS sample type: 0 (auto), 8, 16, 32, 64, -32 or -64 (floating point)")
	}
	var tgaRLE bool
	var ddsFlags, gnfFlags textureFlags
	if tgaRLEOptions != nil {
		flags.BoolVar(&tgaRLE, "tga-rle", false, "compress TGA output with run-length encoding")
	}
	if ddsEncodeOptions != nil {
		ddsFlags.register(flags, "dds")
	}
	if gnfEncodeOptions != nil {
		gnfFlags.register(flags, "gnf")
	}
	var bntxName string
	var bntxMipmaps int
	var bntxLinear bool
	if bntxEncodeOptions != nil {
		flags.StringVar(&bntxName, "bntx-name", "", "name of the exported BNTX texture")
		flags.IntVar(&bntxMipmaps, "bntx-mipmaps", 0, "number of additional mip levels to generate on BNTX export")
		flags.BoolVar(&bntxLinear, "bntx-linear", false, "interpret the input samples as linear RGBA8 for BNTX export")
	}
	if ktx2EncodeOptions != nil {
		flags.IntVar(&pvrtc2BPP, "ktx2-pvrtc2-bpp", 0, "KTX2 PVRTC2 compression in bits per pixel (2 or 4; 0 writes RGBA8)")
		flags.IntVar(&ktx2Mipmaps, "ktx2-mipmaps", 0, "number of additional mip levels to generate on KTX2 export")
	}
	var palettePath string
	formats := picsetgo.RegisteredFormats()
	if slices.Contains(formats, "pvr") || slices.Contains(formats, "gvr") || slices.Contains(formats, "tex0") {
		flags.StringVar(&palettePath, "palette", "", "companion PLT0, GVP or PVP palette for indexed TEX0, GVR or Dreamcast PVR input")
		textureUsage += " [-palette file]"
	}
	if hasTextureSelection() {
		flags.IntVar(&textureIndex, "texture-index", 0, "zero-based index of the input BNTX, CTPK, GNF, GTX, GXT, TPL or XTX texture")
		textureUsage += " [-texture-index index]"
	}
	if decodeTPLTexture != nil {
		flags.StringVar(&tplPixel, "tpl-format", "rgba8", "TPL pixel format: i4, i8, ia4, ia8, rgb565, rgb5a3, rgba8, c4, c8, c14x2, cmpr")
		flags.StringVar(&tplPalette, "tpl-palette", "rgb5a3", "TPL palette for indexed formats: ia8, rgb565, rgb5a3")
		flags.IntVar(&tplMipmaps, "tpl-mipmaps", 0, "number of additional mip levels to generate on TPL export")
	}
	list := flags.Bool("collection", false, "list collection entries as JSON without decoding pixels")
	importReport := flags.Bool("import-report", false, "report import limitations on stderr (inspect only unless exporting)")
	importJSON := flags.Bool("import-report-json", false, "write an import report to stdout as JSON")
	pixelReport := flags.Bool("pixel-report", false, "compare decoded output pixels and print a summary on stderr")
	pixelJSON := flags.Bool("pixel-report-json", false, "compare decoded output pixels and write a JSON report to stdout")
	strictPixels := flags.Bool("strict-pixels", false, "require a verified pixel match before writing the output")
	autoOrient := flags.Bool("auto-orient", false, "apply EXIF orientation to the preview or exported pixels")
	embedded := flags.String("embedded", "", "select thumbnail, preview, icon, mipmap or any, optionally followed by :WIDTHxHEIGHT")
	entry := flags.Int("entry", -1, "zero-based collection entry to inspect or export")
	exportAll := flags.Bool("export-all", false, "export all entries to a ZIP file with -o")
	diff := flags.Bool("metadata-diff", false, "compare normalized metadata of two files")
	diffJSON := flags.Bool("metadata-diff-json", false, "compare normalized metadata of two files as JSON")
	pvrBlocks := flags.Bool("pvr-blocks", false, "list PowerVR v3 metadata blocks as JSON")
	nativePatch := flags.String("native-metadata", "", "apply format-specific JSON changes to a separate -o output")
	meta := metadataFlags(flags)
	infoOnly := flags.Bool("info", false, "print image information only")
	infoJSON := flags.Bool("info-json", false, "print image information as JSON without exporting an image")
	var preview bool
	var previewUsage string
	if _, err := picsetgo.ExportFormat("sixel"); err == nil {
		flags.BoolVar(&preview, "preview", false, "write a Sixel preview to stdout (use -o to also export an image)")
		previewUsage = " [-preview]"
	}
	formatsJSON := flags.Bool("formats-json", false, "print registered input formats as JSON")
	exportFormatsJSON := flags.Bool("export-formats-json", false, "print registered output formats and capabilities as JSON")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}

	if *pvrBlocks || *nativePatch != "" {
		if err := nativeMetadata(flags, *pvrBlocks, *nativePatch, *outPath, stdout); err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 1
		}
		return 0
	}
	if meta.xmpMode != "" || meta.batch || meta.exportSidecar || meta.importSidecar != "" || meta.recursive || meta.pattern != "" {
		if !meta.batch && (meta.recursive || meta.pattern != "") {
			fmt.Fprintln(stderr, "error: -recursive and -metadata-glob require -metadata-batch")
			return 2
		}
		if meta.bulk.active() {
			return meta.runBulk(flags, *outPath, stdout, stderr)
		}
		return meta.run(flags, *outPath, stdout, stderr)
	}
	if *diff || *diffJSON {
		return metadataDiff(flags, *diffJSON, stdout, stderr)
	}
	checkPixels := *pixelReport || *pixelJSON || *strictPixels
	checkImport := *importReport || *importJSON
	importOnly := checkImport && !checkPixels && *outPath == "" && strings.TrimSpace(*outFormat) == "" && meta.transfer.Policy == ""
	noDecode := *list || *formatsJSON || *exportFormatsJSON || meta.capabilities != "" || *exportAll ||
		meta.profile.active() || meta.bulk.active() || meta.active() && meta.transfer.Policy == ""
	if checkImport && (noDecode || *importJSON && (preview || *infoJSON || *infoOnly)) {
		fmt.Fprintln(stderr, "error: import reporting requires a single decoded image and -import-report-json needs stdout without a preview or info output")
		return 2
	}
	if checkPixels {
		if noDecode || *infoJSON || *infoOnly || preview && *outPath == "" && strings.TrimSpace(*outFormat) == "" {
			fmt.Fprintln(stderr, "error: pixel reporting requires a single image export")
			return 2
		}
		if *pixelJSON && preview {
			fmt.Fprintln(stderr, "error: -pixel-report-json cannot share stdout with -preview")
			return 2
		}
	}
	var collection *picsetgo.Collection
	var source picsetgo.ImportSource
	selected := false
	conflict := ""
	flags.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "entry":
			selected = true
		case "texture-index", "mip-level", "palette", "formats-json", "export-formats-json", "animation":
			conflict = f.Name
		}
	})
	if *autoOrient && (*list || *exportAll || meta.active() && meta.transfer.Policy == "" || *formatsJSON || *exportFormatsJSON) {
		fmt.Fprintln(stderr, "error: -auto-orient requires image decoding or a single export")
		return 2
	}
	if *embedded != "" {
		if selected || *list || *exportAll {
			fmt.Fprintln(stderr, "error: conflicting collection selectors")
			return 2
		}
		selected = true
	}
	if selected || *list || *exportAll {
		invalidSelection := selected && (*entry < 0 && *embedded == "" || *list || *exportAll) || *list && flags.NFlag() != 1
		incompatible := conflict != "" || meta.capabilities != "" || meta.profile.active() || meta.bulk.active() || meta.format != ""
		invalidArchive := *exportAll && (*infoJSON || *infoOnly || preview || *outPath == "" || meta.active() || meta.transfer.Policy != "" || len(meta.transfer.Fields) > 0)
		if flags.NArg() != 1 || invalidSelection || incompatible || invalidArchive {
			fmt.Fprintln(stderr, "error: choose -collection, -entry N or -export-all -o archive.zip with one input and no other selectors")
			return 2
		}
		var err error
		collection, err = picsetgo.OpenCollection(flags.Arg(0))
		if err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 1
		}
		defer collection.Close()
		if *list {
			if err := json.NewEncoder(stdout).Encode(collection.Entries()); err != nil {
				fmt.Fprintln(stderr, "error:", err)
				return 1
			}
			return 0
		}
		if selected {
			if *embedded != "" {
				kind, size, hasSize := strings.Cut(*embedded, ":")
				if kind == "any" {
					kind = ""
				}
				var w, h int
				if hasSize {
					x, y, ok := strings.Cut(size, "x")
					var ex, ey error
					w, ex = strconv.Atoi(x)
					h, ey = strconv.Atoi(y)
					if !ok || ex != nil || ey != nil || w <= 0 || h <= 0 {
						fmt.Fprintln(stderr, "error: expected WIDTHxHEIGHT")
						return 2
					}
				}
				e, err := collection.SelectPreview(metadata.PreviewType(kind), w, h)
				if err != nil {
					fmt.Fprintln(stderr, "error:", err)
					return 1
				}
				*entry = e.Index
			}
			info, err := collection.Info(*entry)
			if err != nil {
				fmt.Fprintln(stderr, "error:", err)
				return 1
			}
			if meta.active() && meta.transfer.Policy == "" {
				if err := entryMetadata(collection, *entry, meta, flags, *outPath, stdout); err != nil {
					fmt.Fprintln(stderr, "error:", err)
					return 1
				}
				return 0
			}
			if !checkImport && !*autoOrient && (*infoJSON || *infoOnly && !preview) && meta.transfer.Policy == "" {
				if *infoJSON {
					err = json.NewEncoder(stdout).Encode(info)
				} else {
					_, err = fmt.Fprintf(stdout, "format=%s entry=%d kind=%s width=%d height=%d\n", info.Format, info.Index, info.Kind, info.Width, info.Height)
				}
				if err != nil {
					fmt.Fprintln(stderr, "error:", err)
					return 1
				}
				return 0
			}
			needMetadata := meta.transfer.Policy != "" && meta.transfer.Policy != "none"
			if checkImport || needMetadata {
				source.Collection, source.Entry = collection, &info
				m, err := collection.Metadata(*entry)
				if err != nil && needMetadata {
					fmt.Fprintln(stderr, "error:", err)
					return 1
				}
				if err == nil {
					source.Metadata = m.Metadata
					meta.entrySource = m.Metadata
				}
			}
		}
	}
	if meta.capabilities != "" {
		return meta.describe(flags, stdout, stderr)
	}
	if meta.profile.active() {
		return meta.runProfile(flags, *outPath, stderr)
	}
	if meta.bulk.active() {
		return meta.runBulk(flags, *outPath, stdout, stderr)
	}
	if meta.transfer.Policy != "" || len(meta.transfer.Fields) > 0 && meta.copyFrom == "" {
		if err := meta.validateConversion(*infoOnly || *infoJSON || *formatsJSON || *exportFormatsJSON || preview && *outPath == ""); err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 2
		}
	} else if meta.active() {
		return meta.run(flags, *outPath, stdout, stderr)
	}

	if *formatsJSON || *exportFormatsJSON {
		var infos any
		if *formatsJSON {
			infos = picsetgo.RegisteredFormatInfos()
		} else {
			infos = picsetgo.RegisteredExportFormatInfos()
		}
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(infos); err != nil {
			fmt.Fprintf(stderr, "error: %v\n", err)
			return 1
		}
		return 0
	}

	if flags.NArg() != 1 {
		fmt.Fprintf(stderr, "usage: picsetgo [-collection|-entry index|-export-all -o archive.zip] [-formats-json|-export-formats-json] [-info|-info-json]%s [-format name] [-animation auto|first|all]%s [-o out.png] input.iff\noutput formats: %s\n", previewUsage, textureUsage, exportFormats)
		return 2
	}
	if mipLevel < 0 {
		fmt.Fprintln(stderr, "error: -mip-level must be nonnegative")
		return 2
	}
	if textureIndex < 0 {
		fmt.Fprintln(stderr, "error: -texture-index must be nonnegative")
		return 2
	}

	out := *outPath
	format := strings.ToLower(strings.TrimSpace(*outFormat))
	if format == "" && out != "" {
		if info, err := picsetgo.ExportFormatByExtension(filepath.Ext(out)); err == nil {
			format = info.Format
		}
	}
	if format == "" {
		format = "png"
	}
	if fitsBitpix != 0 && format != "fits" {
		fmt.Fprintln(stderr, "error: -fits-bitpix requires FITS output")
		return 2
	}
	if tgaRLE && format != "tga" {
		fmt.Fprintln(stderr, "error: -tga-rle requires TGA output")
		return 2
	}
	if ddsFlags.used() && format != "dds" {
		fmt.Fprintln(stderr, "error: DDS encoder options require DDS output")
		return 2
	}
	if gnfFlags.used() && format != "gnf" {
		fmt.Fprintln(stderr, "error: GNF encoder options require GNF output")
		return 2
	}
	if (bntxName != "" || bntxMipmaps != 0 || bntxLinear) && format != "bntx" {
		fmt.Fprintln(stderr, "error: BNTX encoder options require BNTX output")
		return 2
	}
	if pvrtc2BPP != 0 && (format != "ktx2" || (pvrtc2BPP != 2 && pvrtc2BPP != 4)) {
		fmt.Fprintln(stderr, "error: -ktx2-pvrtc2-bpp requires KTX2 output and a bitrate of 2 or 4")
		return 2
	}
	if webpQuality != 0 && (format != "webp" || webpQuality < 1 || webpQuality > 100) {
		fmt.Fprintln(stderr, "error: -webp-quality requires WebP output and a value from 0 to 100")
		return 2
	}
	if webpFast && (format != "webp" || webpQuality != 0 || webpLowMemory) {
		fmt.Fprintln(stderr, "error: -webp-fast requires WebP output with -webp-quality 0 and without -webp-low-memory")
		return 2
	}
	if webpLowMemory && (format != "webp" || webpQuality != 0) {
		fmt.Fprintln(stderr, "error: -webp-low-memory requires WebP output with -webp-quality 0")
		return 2
	}
	if timOptions != nil && format != "tim" {
		fmt.Fprintln(stderr, "error: -tim-bpp requires TIM output (use -format tim or -o file.tim)")
		return 2
	}
	if ilbm24Bit && format != "ilbm" {
		fmt.Fprintln(stderr, "error: -ilbm-24bit requires ILBM output (use -format ilbm or -o file.iff)")
		return 2
	}

	inPath := flags.Arg(0)
	var options picsetgo.EncodeOptions
	var formatInfo picsetgo.ExportFormatInfo
	previewOnly := preview && out == "" && strings.TrimSpace(*outFormat) == ""
	if !*infoJSON && !*infoOnly && !previewOnly && !importOnly {
		var err error
		formatInfo, err = picsetgo.ExportFormat(format)
		if err != nil {
			fmt.Fprintf(stderr, "error: %v\n", err)
			return 2
		}

		switch formatInfo.Format {
		case "webp":
			if webpOptions != nil {
				options.FormatOptions = webpOptions(webpQuality, webpLowMemory, webpFast)
			}
		case "ilbm":
			if ilbm24Bit {
				options.FormatOptions = &picsetgo.ILBMEncodeOptions{Planes: 24}
			}
		case "jpeg":
			if jpegQuality < 1 || jpegQuality > 100 {
				fmt.Fprintln(stderr, "error: -jpeg-quality must be between 1 and 100")
				return 2
			}
			options.FormatOptions = &jpeg.Options{Quality: jpegQuality}
		case "tga":
			if tgaRLE {
				options.FormatOptions = tgaRLEOptions()
			}
		case "fits":
			if fitsOptions != nil {
				options.FormatOptions = fitsOptions(fitsBitpix)
			}
		case "dds":
			if ddsEncodeOptions != nil {
				options.FormatOptions = ddsEncodeOptions(ddsFlags.mipmaps, ddsFlags.linear, ddsFlags.compression)
			}
		case "gnf":
			if gnfEncodeOptions != nil {
				options.FormatOptions = gnfEncodeOptions(gnfFlags.mipmaps, gnfFlags.linear, gnfFlags.compression)
			}
		case "bntx":
			if bntxEncodeOptions != nil {
				options.FormatOptions = bntxEncodeOptions(bntxName, bntxMipmaps, bntxLinear)
			}
		case "ktx2":
			if ktx2EncodeOptions != nil {
				options.FormatOptions = ktx2EncodeOptions(ktx2Mipmaps, pvrtc2BPP)
			}
		case "tim":
			options.FormatOptions = timOptions
		case "tpl":
			if tplEncodeOptions == nil {
				break
			}
			options.FormatOptions, err = tplEncodeOptions(tplPixel, tplPalette, tplMipmaps)
			if err != nil {
				fmt.Fprintf(stderr, "error: %v\n", err)
				return 2
			}
		}
		switch strings.ToLower(strings.TrimSpace(*animation)) {
		case "auto":
			options.Animation = picsetgo.AnimationAuto
		case "first":
			options.Animation = picsetgo.AnimationFirstFrame
		case "all":
			options.Animation = picsetgo.AnimationAllFrames
		default:
			fmt.Fprintf(stderr, "error: unsupported animation mode %q\n", *animation)
			return 2
		}

	}
	if *exportAll {
		if err := writeCollection(inPath, out, func(w io.Writer) error { return collection.ExportAll(w, format, &options) }); err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 1
		}
		fmt.Fprintln(stdout, "wrote", out)
		return 0
	}
	if selected && out != "" && sameFile(out, inPath) {
		fmt.Fprintln(stderr, "error: specify a separate output for the entry")
		return 2
	}
	var original []byte
	decodeFile := picsetgo.DecodeFile
	playback := formatInfo.SupportsAnimation && options.Animation != picsetgo.AnimationFirstFrame
	if selected && *autoOrient {
		decodeFile = func(string) (*picsetgo.Image, error) {
			return collection.DecodeOriented(*entry)
		}
	} else if selected {
		decodeFile = func(string) (*picsetgo.Image, error) { return collection.Decode(*entry) }
	} else if palettePath != "" {
		if mipLevel != 0 || textureIndex != 0 {
			fmt.Fprintln(stderr, "error: external palettes apply to the base texture")
			return 2
		}
		decodeFile = func(path string) (*picsetgo.Image, error) {
			texture, err := readInputFile(path)
			if err != nil {
				return nil, err
			}
			palette, err := readInputFile(palettePath)
			if err != nil {
				return nil, err
			}
			original = texture
			return picsetgo.DecodeWithPalette(texture, palette)
		}
	} else if mipLevel > 0 || textureIndex > 0 {
		decodeFile = func(path string) (*picsetgo.Image, error) {
			if !checkImport {
				return decodeTextureSelection(path, textureIndex, mipLevel)
			}
			b, err := readInputFile(path)
			if err != nil {
				return nil, err
			}
			original = b
			return decodeTexture(bytes.NewReader(b), b[:min(12, len(b))], textureIndex, mipLevel)
		}
	} else if *autoOrient || checkImport {
		decodeFile = func(path string) (*picsetgo.Image, error) {
			b, err := readInputFile(path)
			if err != nil {
				return nil, err
			}
			original = b
			img, err := decodeInput(b, playback)
			if err != nil || !*autoOrient {
				return img, err
			}
			return img.AutoOrient(b), nil
		}
	} else if !*infoJSON && (preview || playback || (!*infoOnly && acceptsPNGInput(format))) {
		decodeFile = func(path string) (*picsetgo.Image, error) { return decodeFileWithPNG(path, playback) }
	}
	img, err := decodeFile(inPath)
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 1
	}

	b := img.Bounds()
	for _, warning := range img.Warnings {
		fmt.Fprintln(stderr, "warning:", warning)
	}

	var imported picsetgo.ImportReport
	if checkImport {
		if selected {
			imported = picsetgo.AnalyzeImport(img, source)
		} else if mipLevel > 0 || textureIndex > 0 {
			imported = textureImportReport(img, original, textureIndex, mipLevel)
		} else {
			imported = img.ImportReport(original)
		}
		if *importReport {
			fmt.Fprintln(stderr, imported)
		}
		if *importJSON && !*pixelJSON {
			if err := json.NewEncoder(stdout).Encode(imported); err != nil {
				fmt.Fprintln(stderr, "error:", err)
				return 1
			}
		}
		if importOnly && !*infoOnly && !*infoJSON && !preview {
			return 0
		}
	}

	// Conversion policies may exclude private fields. Keep the unfiltered
	// decoder map out of status output for every opt-in policy.
	metaFields := make(map[string]any)
	if meta.transfer.Policy == "" {
		for k, v := range img.Meta {
			metaFields[k] = v
		}
		if img.Hardware != nil {
			for k, v := range img.Hardware.Fields() {
				metaFields[k] = v
			}
		}
	}

	if *infoJSON {
		frameCount := len(img.Frames)
		if frameCount == 0 {
			frameCount = 1
		}
		warnings := img.Warnings
		if warnings == nil {
			warnings = []string{}
		}
		info := struct {
			Format     string         `json:"format"`
			Width      int            `json:"width"`
			Height     int            `json:"height"`
			FrameCount int            `json:"frameCount"`
			Meta       map[string]any `json:"meta"`
			Warnings   []string       `json:"warnings"`
		}{img.Format, b.Dx(), b.Dy(), frameCount, metaFields, warnings}
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(info); err != nil {
			fmt.Fprintf(stderr, "error: %v\n", err)
			return 1
		}
		return 0
	}
	status := stdout
	if *pixelJSON || *importJSON {
		status = io.Discard
	} else if preview {
		status = stderr
	}
	if meta.transfer.Policy == "" {
		fmt.Fprintf(status, "format=%s width=%d height=%d meta=%v\n", img.Format, b.Dx(), b.Dy(), metaFields)
	} else {
		fmt.Fprintf(status, "format=%s width=%d height=%d\n", img.Format, b.Dx(), b.Dy())
	}
	if *infoOnly || previewOnly {
		if preview {
			return showPreview(stdout, stderr, img.Image)
		}
		return 0
	}

	if out == "" {
		ext := filepath.Ext(inPath)
		out = inPath[:len(inPath)-len(ext)] + formatInfo.Extensions[0]
		if out == inPath || sameFile(out, inPath) {
			fmt.Fprintln(stderr, "error: specify -o to avoid overwriting the input file")
			return 2
		}
	}
	outBytes, err := meta.encode(inPath, img, formatInfo.Format, &options, stderr)
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 1
	}
	if checkPixels {
		report, err := picsetgo.CompareEncodedPixels(context.Background(), img, formatInfo.Format, outBytes, picsetgo.DecodeLimits{})
		if err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 1
		}
		if *pixelJSON {
			var result any = report
			if *importJSON {
				result = map[string]any{"importReport": imported, "pixelReport": report}
			}
			if err := json.NewEncoder(stdout).Encode(result); err != nil {
				fmt.Fprintln(stderr, "error:", err)
				return 1
			}
		}
		if *pixelReport || !*pixelJSON {
			fmt.Fprintln(stderr, report)
		}
		if *strictPixels && report.Status != picsetgo.PixelsIdentical {
			fmt.Fprintln(stderr, "error: output requires a verified pixel match")
			return 1
		}
	}
	if err := os.WriteFile(out, outBytes, 0644); err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 1
	}
	fmt.Fprintln(status, "wrote", out)
	if preview {
		converted, err := decodePreviewImage(outBytes)
		if err != nil {
			fmt.Fprintf(stderr, "error: preview of %s export: %v\n", formatInfo.Format, err)
			return 1
		}
		return showPreview(stdout, stderr, converted.Image)
	}
	return 0
}

func readInputFile(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return imagelimit.ReadInput(f)
}

// Paths with different extensions can still refer to one inode through links.
func sameFile(out, input string) bool {
	dest, err := os.Stat(out)
	if err != nil {
		return false
	}
	src, err := os.Stat(input)
	return err == nil && os.SameFile(dest, src)
}

type textureFlags struct {
	mipmaps     int
	linear      bool
	compression string
}

func (t *textureFlags) register(flags *flag.FlagSet, key string) {
	name := strings.ToUpper(key)
	flags.StringVar(&t.compression, key+"-compression", "", name+" output storage: rgba8 (default), bc1, bc2, bc3, bc4, bc5, bc6h, bc6h-sf16 or bc7")
	flags.IntVar(&t.mipmaps, key+"-mipmaps", 0, "number of additional mip levels to generate on "+name+" export")
	flags.BoolVar(&t.linear, key+"-linear", false, "interpret the input samples as linear data for "+name+" export")
}
func (t textureFlags) used() bool { return t.mipmaps != 0 || t.linear || t.compression != "" }

func acceptsPNGInput(format string) bool {
	switch format {
	case "amigaicon", "anim", "apng", "bmp", "bntx", "dds", "farbfeld", "fits", "gnf", "icns", "ico", "ilbm", "j2k", "jp2", "jpeg", "ktx2", "openexr", "openraster", "qoi", "radiance", "tga", "tiff", "tim", "tpl", "webp", "xbm", "xyze":
		return true
	default:
		return false
	}
}

func decodeTextureSelection(path string, index, level int) (*picsetgo.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var input io.Reader = f
	var signature []byte
	if hasMipSelection() {
		var header [12]byte
		prefix, reader, err := inputWithPrefix(f, header[:])
		if err != nil {
			return nil, err
		}
		input, signature = reader, prefix
	}
	return decodeTexture(input, signature, index, level)
}

func textureImportReport(img *picsetgo.Image, data []byte, index, level int) picsetgo.ImportReport {
	var src picsetgo.ImportSource
	if c, err := picsetgo.OpenCollectionBytes(data); err == nil {
		defer c.Close()
		for _, e := range c.Entries() {
			if e.SourceIndex == index && e.Level == level && (e.Kind == picsetgo.EntryTexture || e.Kind == picsetgo.EntryMipLevel) {
				src.Collection, src.Entry = c, &e
				if m, err := c.Metadata(e.Index); err == nil {
					src.Metadata = m.Metadata
				}
				break
			}
		}
	}
	return picsetgo.AnalyzeImport(img, src)
}

func decodeTexture(input io.Reader, signature []byte, index, level int) (*picsetgo.Image, error) {
	if matchGTXTexture != nil && matchGTXTexture(signature) {
		return decodeGTXTexture(input, index, level)
	}
	if matchXTXTexture != nil && matchXTXTexture(signature) {
		return decodeXTXTexture(input, index, level)
	}
	if matchGXTTexture != nil && matchGXTTexture(signature) {
		return decodeGXTTexture(input, index, level)
	}
	if matchCTPKTexture != nil && matchCTPKTexture(signature) {
		return decodeCTPKTexture(input, index, level)
	}
	if matchGNFTexture != nil && matchGNFTexture(signature) {
		return decodeGNFTexture(input, index, level)
	}
	if matchBNTXTexture != nil && matchBNTXTexture(signature) {
		return decodeBNTXTexture(input, index, level)
	}
	if matchTPLTexture != nil && matchTPLTexture(signature) {
		return decodeTPLTexture(input, index, level)
	}
	if index != 0 {
		return nil, errors.New("-texture-index requires a BNTX, CTPK, GNF, GTX, GXT, TPL or XTX input")
	}
	if decodeTXTRMipmap != nil && len(signature) >= 12 && binary.BigEndian.Uint32(signature) <= 10 {
		return decodeTXTRMipmap(input, level)
	}
	if matchBasisTexture != nil && matchBasisTexture(signature) {
		return decodeBasisMipmap(input, level)
	}
	if matchBLPTexture != nil && matchBLPTexture(signature) {
		return decodeBLPMipmap(input, level)
	}
	if matchKTX2Texture != nil && matchKTX2Texture(signature) {
		return decodeKTX2Mipmap(input, level)
	}
	if decodeDDSMipmap == nil {
		return nil, errors.New("-mip-level requires a Basis, BLP, BNTX, CTPK, DDS, GNF, GTX, GXT, KTX2, TPL, TXTR or XTX input supported by this build")
	}
	return decodeDDSMipmap(input, level)
}
