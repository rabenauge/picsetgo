// Command koala changes the shared C64 background code while keeping the bitmap.
package main

import (
	"context"
	"flag"
	"log"
	"os"

	"github.com/rabenauge/picsetgo/examples/internal/output"
	"github.com/rabenauge/picsetgo/metadata/retro"
)

func main() {
	color := flag.Int("background", 0, "C64 background color code (0–15)")
	flag.Parse()
	if flag.NArg() != 2 || *color < 0 || *color > 15 {
		log.Fatal("usage: koala [-background 0] INPUT.koa OUTPUT.koa")
	}
	src, err := os.Open(flag.Arg(0))
	if err != nil {
		log.Fatal(err)
	}
	patch := retro.ScreenPatch{BackgroundColor: new(uint8(*color))}
	err = output.Create(flag.Arg(1), func(dst *os.File) error {
		return retro.RewriteScreen(context.Background(), "koala", src, dst, patch)
	})
	src.Close()
	if err != nil {
		log.Fatal(err)
	}
}
