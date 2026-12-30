package jpeg2000_test

import (
	"bytes"
	"image"
	"sync"
	"testing"

	codec "github.com/mrjoshuak/go-jpeg2000"
	"github.com/rabenauge/picsetgo"
	_ "github.com/rabenauge/picsetgo/formats/jpeg2000"
)

func TestParallelHTJ2K(t *testing.T) { testParallelJPEG2000(t, true) }
func TestParallelPart1(t *testing.T) { testParallelJPEG2000(t, false) }

func testParallelJPEG2000(t *testing.T, ht bool) {
	src := image.NewGray(image.Rect(0, 0, 128, 96))
	for i := range src.Pix {
		src.Pix[i] = byte(i*17 + i/13)
	}
	var data bytes.Buffer
	opts := codec.DefaultOptions()
	opts.Format, opts.HighThroughput, opts.Lossless = codec.FormatJ2K, ht, true
	if err := codec.Encode(&data, src, opts); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 3 {
				got, err := picsetgo.Decode(data.Bytes())
				if err != nil {
					t.Error(err)
					return
				}
				if !bytes.Equal(got.Image.(*image.Gray).Pix, src.Pix) {
					t.Error("wrong JPEG 2000 pixels")
					return
				}
			}
		})
	}
	wg.Wait()
}
