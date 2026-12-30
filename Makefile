GO ?= go
PREFIX ?= /usr/local
BINDIR ?= $(PREFIX)/bin
PORT ?= 8080
BENCHTIME ?= 300ms
BENCHCOUNT ?= $(if $(filter benchmark-baseline benchmark-compare benchmark-check,$(MAKECMDGOALS)),3,1)
BENCH_FILTER ?= .
export FORMATS

BUILD_DIR := build
FORMAT_TOOL := ./scripts/build-formats.sh
WASM_EXAMPLE := docs/wasm-example
WASM_ASSETS := index.html picsetgo-converter.css picsetgo-converter.js picsetgo-worker.js

.DEFAULT_GOAL := build
.PHONY: metadata-interop metadata-check help build test clean install wasm serve docs docs-check
.PHONY: benchmark benchmark-decode benchmark-encode benchmark-preview benchmark-metadata benchmark-decoders benchmark-memory benchmark-peak benchmark-large benchmark-encoders benchmark-images profile-jpeg2000

help:
	@printf '%s\n' 'make [target] [FORMATS=iff,neochrome]' '' \
	  '  help     List targets and format packages' \
	  '  build    Build the CLI (default target)' \
	  '  test     Run the full Go test suite' \
	  '  benchmark          Run image I/O and metadata benchmarks (BENCHTIME=300ms BENCHCOUNT=1)' \
	  '  benchmark-decode   Benchmark loading images (optional BENCH_FILTER=jpeg)' \
	  '  benchmark-decoders Compare decoding with ImageMagick, libvips and Qt' \
	  '  benchmark-memory   Measure Go heap allocations for each decoder' \
	  '  benchmark-peak     Measure peak RSS per decoder in isolated Linux processes' \
	  '  benchmark-large    Decode 4K, 12 MP and 24 MP files and large textures' \
	  '  profile-jpeg2000   Collect a local CPU profile for Go PGO builds' \
	  '  benchmark-encoders Compare encoding with ImageMagick, libvips and Qt' \
	  '  benchmark-encode   Benchmark saving images' \
	  '  benchmark-preview  Benchmark bounded previews' \
	  '  benchmark-metadata Benchmark metadata reads, rewrites, cleanup and XMP' \
	  '  metadata-interop   Check files with ExifTool and Exiv2' \
	  '  benchmark-baseline  Save reference measurements (three runs per case)' \
	  '  benchmark-compare   Measure and check against the reference' \
	  '  benchmark-check     Compare the worktree against BENCH_REF (default HEAD)' \
	  '  build-jpeg2000      Build a separate CLI with a local JPEG 2000 profile' \
	  '  benchmark-report    Regenerate Markdown from saved measurements' \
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

LARGE_DIR ?= build/benchmarks/large
benchmark-images:
	@test -f "$(LARGE_DIR)/SHA256SUMS" || bash scripts/large-images.sh "$(LARGE_DIR)"
	@cd "$(LARGE_DIR)" && sha256sum --quiet -c SHA256SUMS

benchmark-large: benchmark-images
	PICSETGO_LARGE="$(abspath $(LARGE_DIR))" "$(GO)" test ./internal/decodercompare -run '^$$' \
	    -bench '^BenchmarkLarge$$/$(BENCH_FILTER)' -benchmem -cpu=1 -count=$(BENCHCOUNT) -benchtime=$(BENCHTIME)

profile-jpeg2000: benchmark-images
	@mkdir -p build/benchmarks
	"$(GO)" test -pgo=off -c -o build/benchmarks/profile-decoder ./internal/decodercompare
	PICSETGO_LARGE="$(abspath $(LARGE_DIR))" build/benchmarks/profile-decoder -test.run='^$$' \
	    -test.bench='^BenchmarkLarge$$/^photo-4k\.jp2$$' -test.cpu=1 -test.benchtime=1x \
	    -test.cpuprofile=build/benchmarks/jpeg2000.pprof

build-jpeg2000: profile-jpeg2000
	"$(GO)" build -pgo="$(abspath build/benchmarks/jpeg2000.pprof)" -o build/benchmarks/picsetgo-jp2 ./cmd/picsetgo

benchmark-encoders: benchmark-images
	GO="$(GO)" CXX="$(CXX)" bash scripts/compare-encoders.sh "$(LARGE_DIR)"

benchmark-memory:
	GO="$(GO)" bash scripts/compare-decoders.sh --memory

benchmark-peak:
	GO="$(GO)" bash scripts/compare-decoders.sh --peak

benchmark-decoders:
	GO="$(GO)" CXX="$(CXX)" bash scripts/compare-decoders.sh

benchmark: BENCH_GROUP = (Decode|Encode|Preview|Metadata)
benchmark-decode: BENCH_GROUP = Decode
benchmark-encode: BENCH_GROUP = Encode
benchmark-preview: BENCH_GROUP = Preview
benchmark-metadata: BENCH_GROUP = Metadata
benchmark benchmark-decode benchmark-encode benchmark-preview benchmark-metadata:
	"$(GO)" test ./internal/benchmarks -run '^$$' -bench '^Benchmark$(BENCH_GROUP)$$/$(BENCH_FILTER)' \
		-benchmem -cpu=1 -benchtime="$(BENCHTIME)" -count="$(BENCHCOUNT)"

metadata-interop:
	PICSETGO_INTEROP=1 "$(GO)" test ./metadata/all -count=1 -run '^TestMetadataInterop$$' -v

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

BENCH_DIR ?= build/benchmarks
BENCH_TIME_PCT ?= 15
BENCH_BYTES_PCT ?= 5
BENCH_ALLOCS_PCT ?= 5
BENCH_SIZE_PCT ?= 5
BENCH_CHECK ?= $(if $(filter benchmark-compare,$(MAKECMDGOALS)),true,false)

.PHONY: benchmark-baseline benchmark-compare benchmark-report benchmark-check build-jpeg2000
benchmark-baseline: BENCH_FILE = baseline
benchmark-compare: BENCH_FILE = current
benchmark-baseline benchmark-compare:
	@set -e; dir="$(BENCH_DIR)"; mkdir -p "$$dir"; \
	if test "$(BENCH_FILE)" = current && ! test -s "$$dir/baseline.txt"; then echo 'Run make benchmark-baseline first' >&2; exit 1; fi; \
	tmp=$$(mktemp "$$dir/$(BENCH_FILE).XXXXXX"); trap 'rm -f -- "$$tmp"' EXIT; \
	$(MAKE) --no-print-directory -s benchmark BENCHCOUNT=$(BENCHCOUNT) > "$$tmp" || { cat "$$tmp" >&2; exit 1; }; \
	"$(GO)" run ./internal/benchreport "$$tmp"; \
	mv "$$tmp" "$$dir/$(BENCH_FILE).txt"; echo "Saved $$dir/$(BENCH_FILE).txt"; \
	if test "$(BENCH_FILE)" = current; then $(MAKE) --no-print-directory benchmark-report BENCH_CHECK=$(BENCH_CHECK); fi

benchmark-check:
	@GO="$(GO)" BENCHTIME="$(BENCHTIME)" BENCHCOUNT="$(BENCHCOUNT)" BENCH_FILTER="$(BENCH_FILTER)" \
	  BENCH_DIR="$(BENCH_DIR)" bash scripts/check-benchmarks.sh
	@$(MAKE) --no-print-directory benchmark-report BENCH_CHECK=true

benchmark-report:
	@"$(GO)" run ./internal/benchreport -time="$(BENCH_TIME_PCT)" -bytes="$(BENCH_BYTES_PCT)" \
	  -allocs="$(BENCH_ALLOCS_PCT)" -size="$(BENCH_SIZE_PCT)" -check="$(BENCH_CHECK)" \
	  -out="$(BENCH_DIR)/report.md" "$(BENCH_DIR)/baseline.txt" "$(BENCH_DIR)/current.txt"
