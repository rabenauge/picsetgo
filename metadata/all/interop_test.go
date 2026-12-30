package all_test

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/all"
	"golang.org/x/image/tiff"
)

// TestMetadataInterop checks independently authored EXIF and XMP. Both tools
// must see the sensitive tags before their absence counts as successful cleanup.
func TestMetadataInterop(t *testing.T) {
	for _, name := range []string{"exiftool", "exiv2"} {
		if _, err := exec.LookPath(name); err != nil {
			if os.Getenv("PICSETGO_INTEROP") == "1" {
				t.Fatal(err)
			}
			t.Skipf("metadata interoperability requires ExifTool and Exiv2: %v", err)
		}
	}
	registry, err := all.NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	for _, format := range []string{"jpeg", "png", "tiff", "webp"} {
		t.Run(format, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "photo."+format)
			if err := os.WriteFile(path, interopImage(t, format), 0600); err != nil {
				t.Fatal(err)
			}
			interopRun(t, "exiv2", "-Mset Xmp.aux.SerialNumber Body-48152", "-Mset Xmp.aux.LensSerialNumber Lens-2185",
				"-Mset Xmp.exif.GPSLatitude 33,52.5S", "-Mset Xmp.exif.GPSLongitude 151,15E", path)
			// HostComputer and Nickname have no normalized PicSetGo fields.
			interopRun(t, "exiftool", "-overwrite_original", "-EXIF:Make=LabCamera", "-EXIF:Model=Original",
				"-EXIF:HostComputer=KeepHost", "-EXIF:SerialNumber=Body-48152", "-EXIF:LensSerialNumber=Lens-2185",
				"-EXIF:GPSLatitude=33.875", "-EXIF:GPSLatitudeRef=S", "-EXIF:GPSLongitude=151.25", "-EXIF:GPSLongitudeRef=E",
				"-XMP-xmp:Rating=3", "-XMP-xmp:Nickname=KeepNickname", path)
			check := func(model, rating string, clean bool) []byte {
				t.Helper()
				m, err := registry.ReadFile(t.Context(), "", path)
				if err != nil {
					t.Fatal(err)
				}
				if m.Format != format || m.Camera == nil || m.Camera.Model != model || m.Camera.Make != "LabCamera" || !slices.Equal(m.Fields[metadata.Rating], []string{rating}) {
					t.Fatalf("PicSetGo reported %s, %+v", m.Format, m.Fields)
				}
				if clean {
					if m.GPS != nil || m.Camera.SerialNumber != "" || m.Camera.LensSerialNumber != "" {
						t.Fatalf("private metadata survived: %+v", m.Fields)
					}
				} else if m.GPS == nil || m.GPS.Latitude == nil || *m.GPS.Latitude != -33.875 || m.GPS.Longitude == nil || *m.GPS.Longitude != 151.25 ||
					m.Camera.SerialNumber != "Body-48152" || m.Camera.LensSerialNumber != "Lens-2185" {
					t.Fatalf("missing private metadata before cleanup: %+v", m.Fields)
				}
				tags := interopTags(t, path, model, rating, clean)
				data, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				if clean && (bytes.Contains(data, []byte("Body-48152")) || bytes.Contains(data, []byte("Lens-2185"))) {
					t.Error("removed serial number still present in file bytes")
				}
				return interopPayload(t, format, data, tags)
			}
			original := check("Original", "3", false)
			patch := metadata.Patch{
				{Op: metadata.Set, Field: metadata.CameraModel, Values: []string{"Updated-Model"}},
				{Op: metadata.Set, Field: metadata.Rating, Values: []string{"5"}},
			}
			if err := registry.UpdateFile(t.Context(), "", path, patch); err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(original, check("Updated-Model", "5", false)) {
				t.Fatal("edit changed encoded image bytes")
			}
			policy := metadata.RemoveGPS | metadata.RemoveCameraSerial | metadata.RemoveLensSerial
			if err := registry.SanitizeFile(t.Context(), "", path, path, policy); err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(original, check("Updated-Model", "5", true)) {
				t.Fatal("privacy cleanup changed encoded image bytes")
			}
		})
	}
}

func interopRun(t *testing.T, name string, args ...string) []byte {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), name, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("%s %q: %v\n%s\n%s", name, args, err, stderr.String(), out)
	}
	return out
}

func interopImage(t *testing.T, format string) []byte {
	t.Helper()
	img := image.NewGray(image.Rect(0, 0, 9, 7))
	for i := range img.Pix {
		img.Pix[i] = byte(i * 7)
	}
	var b bytes.Buffer
	var err error
	switch format {
	case "jpeg":
		err = jpeg.Encode(&b, img, nil)
	case "png":
		err = png.Encode(&b, img)
	case "tiff":
		err = tiff.Encode(&b, img, &tiff.Options{Compression: tiff.Deflate})
	case "webp":
		// The same small VP8L image used by TestICCEditing.
		var data []byte
		data, err = base64.StdEncoding.DecodeString("UklGRh4AAABXRUJQVlA4TBEAAAAvAkAAEAdQhpLVpWOBiOh/AAA=")
		b.Write(data)
	}
	if err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func interopTags(t *testing.T, path, model, rating string, clean bool) map[string]any {
	t.Helper()
	data := interopRun(t, "exiftool", "-j", "-n", "-G0", "-EXIF:GPS*", "-XMP:GPS*", "-EXIF:SerialNumber", "-EXIF:LensSerialNumber",
		"-XMP:SerialNumber", "-XMP:LensSerialNumber", "-EXIF:Model", "-XMP:Rating", "-EXIF:HostComputer", "-XMP:Nickname",
		"-EXIF:StripOffsets", "-EXIF:StripByteCounts", path)
	var rows []map[string]any
	if err := json.Unmarshal(data, &rows); err != nil || len(rows) != 1 {
		t.Fatalf("ExifTool: %s (%v)", data, err)
	}
	et := rows[0]
	ev := map[string]string{}
	for line := range strings.SplitSeq(string(interopRun(t, "exiv2", "-Pkv", path)), "\n") {
		if key, value, ok := strings.Cut(line, " "); ok {
			ev[key] = strings.TrimSpace(value)
		}
	}
	for _, pair := range []struct{ tool, exiv, value string }{
		{"EXIF:Model", "Exif.Image.Model", model}, {"XMP:Rating", "Xmp.xmp.Rating", rating},
		{"EXIF:HostComputer", "Exif.Image.HostComputer", "KeepHost"}, {"XMP:Nickname", "Xmp.xmp.Nickname", "KeepNickname"},
	} {
		if fmt.Sprint(et[pair.tool]) != pair.value || ev[pair.exiv] != pair.value {
			t.Errorf("%s: ExifTool=%v Exiv2=%q want %q", pair.tool, et[pair.tool], ev[pair.exiv], pair.value)
		}
	}
	// Exiv2 prints raw GPS rationals or XMP degrees and minutes.
	for _, pair := range []struct{ tool, exiv, decimal, raw string }{
		{"EXIF:SerialNumber", "Exif.Photo.BodySerialNumber", "Body-48152", "Body-48152"},
		{"XMP:SerialNumber", "Xmp.aux.SerialNumber", "Body-48152", "Body-48152"},
		{"EXIF:LensSerialNumber", "Exif.Photo.LensSerialNumber", "Lens-2185", "Lens-2185"},
		{"XMP:LensSerialNumber", "Xmp.aux.LensSerialNumber", "Lens-2185", "Lens-2185"},
		{"EXIF:GPSLatitude", "Exif.GPSInfo.GPSLatitude", "33.875", "33/1 52/1 30/1"},
		{"EXIF:GPSLongitude", "Exif.GPSInfo.GPSLongitude", "151.25", "151/1 15/1 0/1"},
		{"EXIF:GPSLatitudeRef", "Exif.GPSInfo.GPSLatitudeRef", "S", "S"},
		{"EXIF:GPSLongitudeRef", "Exif.GPSInfo.GPSLongitudeRef", "E", "E"},
		{"XMP:GPSLatitude", "Xmp.exif.GPSLatitude", "-33.875", "33,52.5S"},
		{"XMP:GPSLongitude", "Xmp.exif.GPSLongitude", "151.25", "151,15E"},
	} {
		value, found := et[pair.tool]
		raw, present := ev[pair.exiv]
		if clean {
			if found || present {
				t.Errorf("%s survived cleanup: ExifTool=%v Exiv2=%q", pair.tool, value, raw)
			}
			continue
		}
		if fmt.Sprint(value) != pair.decimal || raw != pair.raw {
			t.Errorf("%s before cleanup: ExifTool=%v want %s, Exiv2=%q want %q", pair.tool, value, pair.decimal, raw, pair.raw)
		}
	}
	return et
}

// These tiny fixtures each have one scan, IDAT, VP8L chunk or Deflate strip.
// Use ExifTool's active TIFF offsets, as old directories can remain in the file.
func interopPayload(t *testing.T, format string, data []byte, tags map[string]any) []byte {
	t.Helper()
	var start, n int
	switch format {
	case "jpeg":
		start = bytes.LastIndex(data, []byte{0xff, 0xda})
		n = len(data) - start
	case "png":
		i := bytes.Index(data, []byte("IDAT"))
		if i < 4 {
			t.Fatal("missing PNG data")
		}
		start, n = i+4, int(binary.BigEndian.Uint32(data[i-4:]))
	case "webp":
		i := bytes.Index(data, []byte("VP8L"))
		if i < 0 || len(data)-i < 8 {
			t.Fatal("missing VP8L data")
		}
		start, n = i+8, int(binary.LittleEndian.Uint32(data[i+4:]))
	case "tiff":
		start, _ = strconv.Atoi(fmt.Sprint(tags["EXIF:StripOffsets"]))
		n, _ = strconv.Atoi(fmt.Sprint(tags["EXIF:StripByteCounts"]))
	}
	if start <= 0 || n <= 0 || n > len(data)-start {
		t.Fatalf("invalid %s image range %d + %d", format, start, n)
	}
	return data[start : start+n]
}
