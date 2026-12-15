// Command wasm-example serves the current directory for the PicSetGo
// WebAssembly demo. Run it from docs/wasm-example after building the demo.
// The default listen address is :8080. For local access only, use
//
//	go run server.go -addr localhost:8080
package main

import (
	"flag"
	"log"
	"net/http"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP listen address")
	flag.Parse()
	log.Printf("Serving WASM example on %s", *addr)
	log.Fatal(http.ListenAndServe(*addr, http.FileServer(http.Dir("."))))
}
