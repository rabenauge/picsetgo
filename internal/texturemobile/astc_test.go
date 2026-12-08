package texturemobile

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"testing"
)

func TestASTCKhronosReference(t *testing.T) {
	// KTX-Software 4.4.2 (Arm astcenc), ktx create and ktx extract.
	// RGBA source at x,y = (40*x,60*y,29*x+17*y,(33*x+45*y)%256).
	blocks, err := hex.DecodeString("42888327023628d20c96ae1aff55aa004210623470ffaad5c03bcd221f0d9f2551888203a8ded1b3fef5f9c7204791c8528041e1e1e171e571f400e46687456e")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		srgb bool
		rgba string
	}{
		{false, "11001111110011116600445566004455a21d768bc1228caae128a4ca113d213d113d213d663d5582663d5582c1228caae128a4caff2ebae8117e336c117e336c667e66b1667e66b1bd71aae8bd71aae8e88bd11711bb449911bb449966bb77dd66bb77dda887a800d3a9d32ee8bae84500ef42b529ef5ed652ef7bf77aee9b18a0f0b838c8f0d559f0f0f27a"},
		{true, "11001111110011116600445566004455a21d768bc1238caae028a4c9113d223e113d223e663d5582663d5582c1238caae028a4c9ff2ebae8117e336c117e336c667e66b0667e66b0bd71aae8bd71aae8e88bd11711bb449911bb449966bb77dd66bb77dda887a800d3a9d32ee8bae84500ef42b529ef5fd652ef7bf77aee9b18a0f0b838c8f0d559f0f0f27a"},
	} {
		want, err := hex.DecodeString(tc.rgba)
		if err != nil {
			t.Fatal(err)
		}
		got, err := ASTC4x4.Decode(blocks, 7, 5, tc.srgb)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got.Pix, want) {
			t.Fatalf("sRGB %v: got %x, want %x", tc.srgb, got.Pix, want)
		}
	}
}

// The blocks and SHA-256 digests are from KTX-Software 4.4.2, using its ASTC
// encoder and PNG extractor on a 47x35 RGBA texture. Prefer blocks with more
// partitions to exercise the procedural partition map and interpolation grid.
func TestASTCNonuniformFootprints(t *testing.T) {
	for _, tc := range []struct {
		w, h          int
		block, digest string
	}{
		{4, 4, "51b87fa52185029c331d2d980215b152", "fac22a20df6458438d1b8d9ec1db13992978b15b352edc229593615128cbecab"},
		{5, 4, "5178554948623b23bd42204949886c1b", "07eabcf50003fe704ad560009fc71af1da20446f92ad3156fadb985d08f2dc56"},
		{5, 5, "f170e021db1d2946b599a94abc47201e", "e09ef4cc772c8b8535194c9b5cb53932a9271e41abdb5b0ae0f40b2f66a97a05"},
		{6, 5, "61717d74b0313c4ef86acc2d0cedf8da", "58958bda7bd1ddd97b5608f1d3d6ede21785cf40195fa7ac5ad756f43350dac0"},
		{6, 6, "71115f6d73c6cc444ba0882e7ffddafe", "af7ed254ef6b18be12a78cfebf4252f20ab448cbf680e2b40eee0c877e4a9d27"},
		{8, 5, "7171086b261bb3bc2688b44a34c10d23", "e575d3e589e0f39735dda8e35ed0e66753321b9383b1512195194168ea94e87a"},
		{8, 6, "241124d4f3adcedcccf482dcfab3f2f9", "298b4a2c4c63c4e1db68cda7fcaa33b1700891d24858aec81ea305962ef86f8f"},
		{8, 8, "24b16dd44b2d4c4d1dd74287e5f6a8b1", "c832974c3a7ab77c4e152aa5ba3e574c88117c97554d6b6270f92b11254d0f4a"},
		{10, 5, "06d194c1690febacac08ad7c5f451aa6", "30a0559ac40cc27a3987682aa18bd785c1d34ac5c8bf9b2d320e09543d7eadfe"},
		{10, 6, "45318b2191558556973ead9aed0d6195", "b872d26d12eee11be15793a12b8605fe4d5923c48c60c948f51cdfa018e6e232"},
		{10, 8, "45118441943bcd9f55beaa9b5f8f4742", "00b5290de2cac490f1f21a18910a4f30235569d935fb3c72e7279a03221a1218"},
		{10, 10, "656953786ed96e26938a5fbf70e58fe9", "770e747813d7329e8d4c8e7e77bad0a0d94beed4c4609706507cc534dfbd4d66"},
		{12, 10, "4408c2874c588acc970e40913e24f9ff", "054855a5b32286c1a2dbca31feef3f92f26ab9a1fde55288d881a667120fa5e2"},
		{12, 12, "f184752a289dab2f0000de12ada52dad", "6b026b94efab1b1aa668eb42daa73f199f8a2577cfc5c61237d2723fcc305934"},
	} {
		t.Run(fmt.Sprintf("%dx%d", tc.w, tc.h), func(t *testing.T) {
			block, err := hex.DecodeString(tc.block)
			if err != nil {
				t.Fatal(err)
			}
			got, err := ASTCFootprint(tc.w, tc.h).Decode(block, tc.w, tc.h, false)
			if err != nil {
				t.Fatal(err)
			}
			if digest := fmt.Sprintf("%x", sha256.Sum256(got.Pix)); digest != tc.digest {
				t.Fatalf("pixel SHA-256 = %s, want %s", digest, tc.digest)
			}
		})
	}
}
