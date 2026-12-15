package png

import (
	"bytes"
	"compress/zlib"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"
)

func validKeyword(keyword []byte) bool {
	if len(keyword) < 1 || len(keyword) > 79 || keyword[0] == ' ' || keyword[len(keyword)-1] == ' ' || bytes.Contains(keyword, []byte("  ")) {
		return false
	}
	for _, c := range keyword {
		if c < 32 || (c > 126 && c < 161) {
			return false
		}
	}
	return true
}

func readText(kind string, payload []byte, budget int, readValue bool) (t metadataBlock, err error) {
	keyword, data, ok := bytes.Cut(payload, []byte{0})
	if !ok || !validKeyword(keyword) {
		return t, errors.New("invalid keyword")
	}
	compressed, localized := false, false
	switch kind {
	case "zTXt":
		if len(data) < 1 || data[0] != 0 {
			return t, errors.New("invalid zTXt compression method")
		}
		compressed = true
		data = data[1:]
	case "iTXt":
		if len(data) < 2 || data[0] > 1 || (data[0] == 1 && data[1] != 0) {
			return t, errors.New("invalid iTXt compression flags")
		}
		compressed = data[0] == 1
		lang, rest, found := bytes.Cut(data[2:], []byte{0})
		if !found {
			return t, errors.New("missing language tag terminator")
		}
		for _, c := range lang {
			if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-') {
				return t, errors.New("invalid language tag character")
			}
		}
		translated, text, found := bytes.Cut(rest, []byte{0})
		if !found || !utf8.Valid(translated) {
			return t, errors.New("invalid translated keyword")
		}
		localized = len(lang) != 0 || len(translated) != 0
		data = text
	}

	headerBytes := len(payload) - len(data)
	if headerBytes > budget {
		return t, errors.New("inflated PNG text exceeds metadata limit")
	}
	remaining := budget - headerBytes
	if compressed {
		data, err = inflateText(data, remaining)
		if err != nil {
			return t, err
		}
	}
	if len(data) > remaining {
		return t, errors.New("inflated PNG text exceeds metadata limit")
	}
	if bytes.IndexByte(data, 0) >= 0 {
		return t, errors.New("NUL in PNG text")
	}
	if kind == "iTXt" && !utf8.Valid(data) {
		return t, errors.New("invalid UTF-8")
	}
	t.inflated = headerBytes + len(data)

	if !localized {
		for _, m := range mappings {
			if m.keyword == string(keyword) {
				t.field = m.field
				break
			}
		}
	}
	if readValue && bytes.EqualFold(keyword, []byte("XML:com.adobe.xmp")) {
		t.value = string(data)
	}
	if readValue && t.field != "" {
		if kind == "iTXt" {
			t.value = string(data)
		} else {
			var s strings.Builder
			s.Grow(len(data))
			for _, c := range data {
				s.WriteRune(rune(c))
			}
			t.value = s.String()
		}
	}
	return t, nil
}

func inflateText(data []byte, budget int) ([]byte, error) {
	// PNG forbids zlib preset dictionaries. A bytes.Reader also lets us
	// detect trailing data after the zlib checksum.
	if len(data) < 2 || data[1]&0x20 != 0 {
		return nil, errors.New("invalid PNG text zlib header")
	}
	input := bytes.NewReader(data)
	reader, err := zlib.NewReader(input)
	if err != nil {
		return nil, fmt.Errorf("invalid PNG text compression: %w", err)
	}
	defer reader.Close()
	result, err := io.ReadAll(io.LimitReader(reader, int64(budget)+1))
	if err != nil {
		return nil, fmt.Errorf("invalid compressed text: %w", err)
	}
	if len(result) > budget {
		return nil, errors.New("inflated PNG text exceeds metadata limit")
	}
	if input.Len() != 0 {
		return nil, errors.New("trailing bytes in compressed text")
	}
	return result, nil
}
