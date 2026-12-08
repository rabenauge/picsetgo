//go:build !js && browser

package main

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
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
	chrome := exec.CommandContext(ctx, "chromium", "--headless", "--disable-gpu", "--remote-debugging-pipe",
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
