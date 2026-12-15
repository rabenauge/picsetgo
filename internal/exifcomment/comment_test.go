package exifcomment

import (
	"encoding/binary"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestEncodedSizeLimit(t *testing.T) {
	for _, value := range []string{strings.Repeat("x", MaxBytes-8), strings.Repeat("ü", (MaxBytes-10)/2)} {
		data := Encode(value, binary.LittleEndian)
		if got, ok := Decode(data, binary.LittleEndian); !ok || got != value {
			t.Fatal("failed at size limit")
		}
		if Encode(value+"x", binary.LittleEndian) != nil {
			t.Fatal("accepted oversized comment")
		}
	}
}

func FuzzComment(f *testing.F) {
	for _, s := range []string{"", "ASCII\x00\x00\x00A", "UNICODE\x00\xfe\xff\x00\xdf", "JIS\x00\x00\x00\x00\x00F|K\\", "東京 🦊"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		for _, o := range []binary.ByteOrder{binary.LittleEndian, binary.BigEndian} {
			if got, ok := Decode([]byte(s), o); ok && (!utf8.ValidString(got) || strings.ContainsRune(got, 0)) {
				t.Fatal("invalid decoded string")
			}
			if !utf8.ValidString(s) || strings.ContainsRune(s, 0) {
				continue
			}
			if b := Encode(s, o); b != nil {
				if got, ok := Decode(b, o); !ok || got != s {
					t.Fatal("round trip failed")
				}
			}
		}
	})
}
