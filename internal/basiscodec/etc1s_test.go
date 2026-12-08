package basiscodec

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"testing"
)

// These are the endpoint, selector, Huffman, RGB and alpha streams from an
// 11x9 RGBA texture encoded with KTX Tools 4.4.2 (ktx create --encode basis-lz).
// The digest is from ktx extract --transcode rgba8 --raw.
func etcReferenceStreams(t *testing.T) [5][]byte {
	t.Helper()
	var streams [5][]byte
	for i, s := range []string{
		"0c4004800000004090d95320c01b00010004615424cbd71e996c154014000100000048b986e300880000000020046a93ef5f79710dac5d99ebb9d54c326fa7dc44004492b62509002202",
		"7c00a0aaa4a4a4a48caab22cbdbababad2f7ff7f50d5ff1f50f77f002227272787224df78722cdf707a24cf707a24cd507a04af52fcbd254cdcfcfcf07",
		"00c14400000000000092e6bf8a02300500000000000269a2011ac70d0000240688784a508283006002000000000000010400",
		"73d55988031601", "0e97a423335f03",
	} {
		streams[i] = etcTestBytes(t, s)
	}
	return streams
}

func etcTestBytes(t *testing.T, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestETC1SReference(t *testing.T) {
	s := etcReferenceStreams(t)
	im, err := DecodeETC1S(11, 9, 16, 15, s[0], s[1], s[2], s[3], s[4])
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprintf("%x", sha256.Sum256(im.Pix)); got != "903a0afab0aafc5943e77a3c2abbfc7b3e7b36546a50dad6af50145ac620e124" {
		t.Fatalf("decoded RGBA digest %s", got)
	}
}

func TestETC1STruncatedStream(t *testing.T) {
	original := etcReferenceStreams(t)
	for i := range original {
		s := original
		s[i] = s[i][:len(s[i])/2]
		if _, err := DecodeETC1S(11, 9, 16, 15, s[0], s[1], s[2], s[3], s[4]); err == nil {
			t.Errorf("accepted truncated stream %d", i)
		}
	}
}

// A constant opaque texture from the same reference tool uses a grayscale
// palette, repeated endpoint predictors and a multi-byte selector run count.
func TestETC1SLongRuns(t *testing.T) {
	endpoints := etcTestBytes(t, "01c004000000000000420398080000000000403a0400130000000000008800600200000000000011")
	selectors := etcTestBytes(t, "acaaaaaa02")
	tables := etcTestBytes(t, "0141840001000000880bf2ffab00600200000000000021044c040000000000206d808089000000000000240d1000")
	rgb := []byte{0xa1, 0xb1, 0x3f, 0x80}
	rgb = append(rgb, bytes.Repeat([]byte{0x6b, 0x91}, 89)...)
	rgb = append(rgb, 0x6b, 0x01)
	im, err := DecodeETC1S(717, 719, 1, 1, endpoints, selectors, tables, rgb, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprintf("%x", sha256.Sum256(im.Pix)); got != "249649113b0489d043a67970bf64be2277deadee25a373e9ea383dec526c34c7" {
		t.Fatalf("decoded RGBA digest %s", got)
	}
}
