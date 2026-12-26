GO ?= go
PREFIX ?= /usr/local
BINDIR ?= $(PREFIX)/bin
PORT ?= 8080
export FORMATS

BUILD_DIR := build
FORMAT_TOOL := ./scripts/build-formats.sh
WASM_EXAMPLE := docs/wasm-example
WASM_ASSETS := index.html picsetgo-converter.css picsetgo-converter.js picsetgo-worker.js

.DEFAULT_GOAL := build
.PHONY: metadata-check help build test clean install wasm serve docs docs-check

help:
	@printf '%s\n' 'make [target] [FORMATS=iff,neochrome]' '' \
	  '  help     List targets and format packages' \
	  '  build    Build the CLI (default target)' \
	  '  test     Run the full Go test suite' \
	  '  metadata-check  Compare metadata audits with their reference tables' \
	  '  docs     Regenerate README counts and the format support table' \
	  '  docs-check  Verify format counts, the table and local links' \
	  '  install  Install the selected CLI (PREFIX or DESTDIR can change the destination)' \
	  '  wasm     Build the browser bundle' \
	  '  serve    Build and serve the browser bundle (PORT=8080 by default)' \
	  '  clean    Remove the selected build' \
	  '' 'Omit FORMATS to include all format packages.' \
	  'Selected builds are stored in build/formats/ with packages ordered as listed below.' \
	  'iff includes ILBM, PBM, ACBM, RGB8, RGBN, DEEP and ANIM.' \
	  'Select tex0, gvr or pvr for companion palette input with -palette.' \
	  'Select basis, blp, bntx, ctpk, dds, gnf, gtx, gxt, ktx2, tpl, txtr or xtx for -mip-level and sixel for -preview.' '' 'Available format packages'
	@$(FORMAT_TOOL) list | xargs | fold -s -w 76

build:
	@set -e; dir=$$($(FORMAT_TOOL) directory "$(BUILD_DIR)"); \
	mkdir -p "$$dir"; \
	GO="$(GO)" $(FORMAT_TOOL) build -o "$$dir/picsetgo" ./cmd/picsetgo

test:
	"$(GO)" test ./...

metadata-check:
	GO="$(GO)" sh scripts/check-metadata.sh

docs:
	"$(GO)" run ./internal/docgen

docs-check:
	"$(GO)" run ./internal/docgen -check

# Under sudo, install the binary built by the regular user.
ifeq ($(strip $(SUDO_USER)),)
install: build
endif

install:
	@set -e; dir=$$($(FORMAT_TOOL) directory "$(BUILD_DIR)"); \
	test -x "$$dir/picsetgo" || { printf 'error: run make build%s as your regular user before sudo make install\n' "$${FORMATS:+ FORMATS=$$FORMATS}" >&2; exit 1; }; \
	install -d "$(DESTDIR)$(BINDIR)"; \
	install -m 0755 "$$dir/picsetgo" "$(DESTDIR)$(BINDIR)/picsetgo"

wasm:
	@set -e; dir=$$($(FORMAT_TOOL) directory "$(BUILD_DIR)"); \
	GO="$(GO)" ./$(WASM_EXAMPLE)/build.sh "$$dir/wasm"; \
	cp -f $(addprefix $(WASM_EXAMPLE)/,$(WASM_ASSETS)) "$$dir/wasm/"

serve: wasm
	@set -e; dir=$$($(FORMAT_TOOL) directory "$(BUILD_DIR)"); \
	cd "$$dir/wasm"; \
	exec "$(GO)" run "$(abspath $(WASM_EXAMPLE)/server.go)" -addr "127.0.0.1:$(PORT)"

clean:
	@set -e; dir=$$($(FORMAT_TOOL) directory "$(BUILD_DIR)"); \
	rm -f -- "$$dir/picsetgo" $(foreach file,$(WASM_ASSETS) picsetgo.wasm wasm_exec.js,"$$dir/wasm/$(file)"); \
	rmdir "$$dir/wasm" "$$dir" "$(BUILD_DIR)/formats" "$(BUILD_DIR)" 2>/dev/null || :
