//go:build !js && browser

package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/rabenauge/picsetgo/internal/testfixture"
)

// Load the same static bundle a site would deploy, including the checked-in bytecode.
func TestBrowserConverter(t *testing.T) {
	for _, mime := range []string{"application/wasm", "application/octet-stream"} {
		t.Run(mime, func(t *testing.T) { testStaticBundle(t, mime) })
	}
}

func testStaticBundle(t *testing.T, wasmMIME string) {
	result := make(chan string, 1)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /test", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, "testdata/browser.html")
	})
	mux.HandleFunc("GET /assets/{file}", func(w http.ResponseWriter, r *http.Request) {
		file := r.PathValue("file")
		switch file {
		case "picsetgo.wasm":
			w.Header().Set("Content-Type", wasmMIME)
		case "picsetgo-converter.js", "picsetgo-worker.js", "wasm_exec.js", "picsetgo-converter.css":
		default:
			http.NotFound(w, r)
			return
		}
		http.ServeFile(w, r, filepath.Join("../../docs/wasm-example", file))
	})
	mux.HandleFunc("GET /sample.ser", func(w http.ResponseWriter, r *http.Request) {
		w.Write(testfixture.SER())
	})
	mux.HandleFunc("GET /sample.xisf", func(w http.ResponseWriter, r *http.Request) {
		w.Write(testfixture.XISF())
	})
	mux.HandleFunc("GET /sample.jls", func(w http.ResponseWriter, r *http.Request) {
		w.Write(testfixture.JPEGLS())
	})
	mux.HandleFunc("GET /sample.sct", func(w http.ResponseWriter, r *http.Request) {
		w.Write(testfixture.ScitexCT())
	})
	mux.HandleFunc("GET /sample.pxr", func(w http.ResponseWriter, r *http.Request) {
		w.Write(testfixture.PXR())
	})
	mux.HandleFunc("GET /sample.fits", func(w http.ResponseWriter, r *http.Request) {
		w.Write(testfixture.FITS())
	})
	mux.HandleFunc("GET /sample.gtx", func(w http.ResponseWriter, r *http.Request) {
		w.Write(testfixture.GTX())
	})
	mux.HandleFunc("GET /sample.bntx", func(w http.ResponseWriter, r *http.Request) {
		w.Write(testfixture.BNTX())
	})
	oriented := testfixture.OrientedPNG(t, 6)
	mux.HandleFunc("GET /oriented.png", func(w http.ResponseWriter, r *http.Request) { w.Write(oriented) })
	hdr := hdrPNG(t)
	mux.HandleFunc("GET /sample-hdr.png", func(w http.ResponseWriter, r *http.Request) { w.Write(hdr) })
	mux.HandleFunc("GET /sample.jxl", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, "../../metadata/jpegxl/testdata/icc.jxl")
	})
	mux.HandleFunc("GET /sample.heic", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, "../../internal/heif/testdata/opaque.heic")
	})
	mux.HandleFunc("GET /sample.jp2", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, "../../testimgs/jpeg2000/rgba.jp2")
	})
	mux.HandleFunc("GET /sample.basis", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, "../../formats/basis/testdata/etc1s.basis")
	})
	mux.HandleFunc("GET /sample.ktx2", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, "../../formats/ktx2/testdata/uastc-rgba.ktx2")
	})
	mux.HandleFunc("GET /sample.gif", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, "../../testimgs/gif/disposal-transparent.gif")
	})
	mux.HandleFunc("POST /result", func(w http.ResponseWriter, r *http.Request) {
		report, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 4096))
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		select {
		case result <- string(report):
		default:
		}
	})
	server := httptest.NewServer(mux)
	defer server.Close()

	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()
	browser := os.Getenv("PICSETGO_BROWSER")
	if browser == "" {
		browser = "chromium"
	}
	chrome := exec.CommandContext(ctx, browser, "--headless", "--disable-gpu", "--remote-debugging-pipe",
		"--disable-background-networking", "--no-first-run", "--user-data-dir="+t.TempDir(), server.URL+"/test")
	// Ask the browser to close its profile and worker processes via its local
	// control pipe. Killing the parent can leave children writing into TempDir.
	commands, control, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer commands.Close()
	defer control.Close()
	replies, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer replies.Close()
	chrome.ExtraFiles = []*os.File{commands, replies}
	if err := chrome.Start(); err != nil {
		t.Fatal(err)
	}
	exit := make(chan error, 1)
	go func() { exit <- chrome.Wait() }()
	select {
	case msg := <-result:
		if _, err := control.WriteString("{\"id\":1,\"method\":\"Browser.close\"}\x00"); err != nil {
			t.Fatal(err)
		}
		if err := <-exit; err != nil {
			t.Fatal(err)
		}
		if msg != "ok" {
			t.Fatal(msg)
		}
	case err := <-exit:
		t.Fatalf("Chromium exited before the conversion finished: %v", err)
	case <-ctx.Done():
		<-exit
		t.Fatal(ctx.Err())
	}
}

// Use different image and mastering primaries to check both value groups.
func hdrPNG(t *testing.T) []byte {
	t.Helper()
	var pngData bytes.Buffer
	if err := png.Encode(&pngData, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	b := pngData.Bytes()[:33:33]
	be := binary.BigEndian
	chunk := func(kind string, data []byte) {
		b = be.AppendUint32(b, uint32(len(data)))
		start := len(b)
		b = append(b, kind...)
		b = append(b, data...)
		b = be.AppendUint32(b, crc32.ChecksumIEEE(b[start:]))
	}
	chunk("cICP", []byte{9, 16, 0, 1})
	var display []byte
	for _, v := range []uint16{34000, 16000, 13250, 34500, 7500, 3000, 15635, 16450} {
		display = be.AppendUint16(display, v)
	}
	chunk("mDCV", be.AppendUint32(be.AppendUint32(display, 10000000), 50))
	chunk("cLLI", be.AppendUint32(be.AppendUint32(nil, 12000500), 4000000))
	return append(b, pngData.Bytes()[33:]...)
}
