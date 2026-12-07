package atari8

import (
	"errors"
	"strings"
)

type Mode struct {
	ID, Label, Storage, ANTIC                                                                              string
	Width, Height, AspectX, AspectY, BitsPerPixel, MaxColors, RegisterCount, BytesPerLine, ScanLinesPerRow int
}
type nativeFormat struct {
	ID, Label, ModeID string
	Extensions        []string
}

var modes = [...]Mode{
	{"antic-f", "ANTIC F / Graphics 8", "bitmap", "F", 320, 192, 1, 1, 1, 2, 2, 40, 1},
	{"gtia-9", "GTIA 9, 16 luminances", "gtia", "F", 80, 192, 4, 1, 4, 16, 1, 40, 1},
	{"antic-e", "ANTIC E", "bitmap", "E", 160, 192, 2, 1, 2, 4, 4, 40, 1},
	{"antic-2-text", "ANTIC 2 / Graphics 0 text", "text", "2", 320, 192, 1, 1, 1, 2, 2, 40, 8},
	{"antic-3-text", "ANTIC 3 descender text", "text", "3", 320, 200, 1, 1, 1, 2, 2, 40, 10},
	{"antic-4-text", "ANTIC 4 multicolor text", "text", "4", 160, 192, 2, 1, 2, 5, 5, 40, 8},
	{"antic-5-text", "ANTIC 5 tall multicolor text", "text", "5", 160, 192, 1, 1, 2, 5, 5, 40, 16},
	{"antic-6-text", "ANTIC 6 colored text", "text", "6", 160, 192, 2, 1, 1, 5, 5, 20, 8},
	{"antic-7-text", "ANTIC 7 tall colored text", "text", "7", 160, 192, 1, 1, 1, 5, 5, 20, 16},
	{"antic-8", "ANTIC 8 / Graphics 3", "bitmap", "8", 40, 24, 1, 1, 2, 4, 4, 10, 8},
	{"antic-9", "ANTIC 9 / Graphics 4", "bitmap", "9", 80, 48, 1, 1, 1, 2, 2, 10, 4},
	{"antic-a", "ANTIC A / Graphics 5", "bitmap", "A", 80, 48, 1, 1, 2, 4, 4, 20, 4},
	{"antic-b", "ANTIC B / Graphics 6", "bitmap", "B", 160, 96, 1, 1, 1, 2, 2, 20, 2},
	{"antic-c", "ANTIC C", "bitmap", "C", 160, 192, 2, 1, 1, 2, 2, 20, 1},
	{"antic-d", "ANTIC D / Graphics 7", "bitmap", "D", 160, 96, 1, 1, 2, 4, 4, 40, 2},
	{"gtia-10", "GTIA 10, nine registers", "gtia", "F", 80, 192, 4, 1, 4, 9, 9, 40, 1},
	{"gtia-11", "GTIA 11, 16 hues", "gtia", "F", 80, 192, 4, 1, 4, 16, 1, 40, 1},
}
var formats = [...]nativeFormat{
	{"atari8.gr8", "Atari Graphics 8", "antic-f", []string{"gr8"}},
	{"atari8.gr9", "Atari Graphics 9", "gtia-9", []string{"gr9"}},
	{"atari8.mic", "Atari MicroPainter/Graphics 15", "antic-e", []string{"mic", "gr15"}},
	{"atari8.pic", "Atari Micro Illustrator PIC", "antic-e", []string{"pic"}},
	{"atari8.raw", "Atari 8-bit ANTIC/GTIA memory", "", []string{"raw", "bin", "fnt", "chr"}},
}

func findFormat(id string) (nativeFormat, bool) {
	for _, f := range formats {
		if id == f.ID {
			return f, true
		}
	}
	return nativeFormat{}, false
}
func ModeInfo(formatID, modeID string) (Mode, error) {
	f, ok := findFormat(formatID)
	if !ok {
		return Mode{}, errors.New("atari8: unknown format")
	}
	if f.ID != "atari8.raw" {
		if modeID != "" && modeID != f.ModeID {
			return Mode{}, errors.New("atari8: mode does not belong to format")
		}
		modeID = f.ModeID
	}
	if modeID == "" {
		return Mode{}, errors.New("atari8: raw decode requires modeId")
	}
	for _, m := range modes {
		if m.ID == modeID {
			return m, nil
		}
	}
	return Mode{}, errors.New("atari8: unsupported mode")
}

// Only ASCII suffixes can match these format extensions. Avoid retaining or
// allocating a caller's arbitrarily large filename or non-ASCII suffix.
func extension(filename string) string {
	dot := strings.LastIndexByte(filename, '.')
	if dot < 0 || len(filename)-dot > 6 {
		return ""
	}
	s := []byte(filename[dot+1:])
	for i, c := range s {
		if c >= 'A' && c <= 'Z' {
			s[i] = c + ('a' - 'A')
		}
	}
	return string(s)
}
func Probe(data []byte, filename string) []ProbeResult {
	ext := extension(filename)
	var results []ProbeResult
	for _, f := range formats {
		if f.ID == "atari8.raw" {
			continue
		}
		if f.ID == "atari8.pic" {
			if len(data) >= 22 && data[0] == 255 && data[1] == 128 && data[2] == 201 && data[3] == 199 {
				confidence := 0.95
				if ext == "pic" {
					confidence = 1
				}
				results = append(results, ProbeResult{f.ID, confidence, "Micro Illustrator PIC wrapper signature"})
			}
			continue
		}
		size := len(data)
		match := f.ID == "atari8.gr8" && size == 7680 || f.ID == "atari8.gr9" && (size == 7680 || size == 7684) || f.ID == "atari8.mic" && size >= 7680 && size <= 7685
		if !match {
			continue
		}
		confidence := 0.55
		for _, e := range f.Extensions {
			if e == ext {
				confidence = 0.95
			}
		}
		results = append(results, ProbeResult{f.ID, confidence, f.Label + " size and extension"})
	}
	return results
}
