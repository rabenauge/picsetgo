# Build and install PicSetGo

[PicSetGo](../README.md) · [Documentation](README.md)

From the repository root, use Go 1.27.4 or newer. Choose an input file for one
of the examples below; the decoder detects the format from the file contents.
Run `-formats-json` for the complete list of registered formats and extensions.

`make` builds the CLI as `build/picsetgo`. `make test` runs the Go test suite,
and `make clean` removes the generated CLI and browser bundle files.
`make install` installs the CLI to `/usr/local/bin` by default. Set `PREFIX`
to change the installation prefix, or `DESTDIR` to stage a package.
For a system-wide install with `sudo`, run `make build` as your regular user,
then run `sudo make install` to copy the built executable.

`make help` lists the optional format packages. Set `FORMATS` to a
comma-separated list to select packages for the CLI or browser build.

```sh
make build FORMATS=iff,neochrome
make wasm FORMATS=iff
make serve FORMATS=iff
```

`iff` includes ILBM, PBM, ACBM, RGB8, RGBN, DEEP and ANIM. The `basis`, `blp`, `dds`, `ktx2` and
`tpl` packages support `-mip-level`. Select
`sixel` for `-preview`, `png` for PNG import, and `jpeg` for JPEG import and export in a selective build. PNG and GIF are built-in outputs. The browser also
accepts PNG and JPEG as built-in inputs.

Selected builds are stored under `build/formats/` in the format order shown by
`make help`. The first example builds `build/formats/iff,neochrome/picsetgo`.
Pass the same `FORMATS` selection to `make install` or `make clean`. Omitting
`FORMATS` selects the full build in `build/`.

```bash
go test ./...
go build -o picsetgo ./cmd/picsetgo
./picsetgo -o icon.png input.ico
./picsetgo -o picture.tiff input.png
./picsetgo -o photo.png photo.jpg
go run ./cmd/picsetgo -o output.png input.iff
go run ./cmd/picsetgo -o output.png input.lbm
go run ./cmd/picsetgo -o output.png input.pbm
go run ./cmd/picsetgo -o output.png input.qoi
go run ./cmd/picsetgo -o output.png  ...
...
go run ./cmd/picsetgo -format gif -o output.gif input.iff
go run ./cmd/picsetgo -o animation.gif input.anim
go run ./cmd/picsetgo -info input.ico
go run ./cmd/picsetgo -info-json input.dds
go run ./cmd/picsetgo -formats-json
go run ./cmd/picsetgo -o icon.png testimgs/amigaicon/amigaicon.info
```

## Use the current branch in another Go module

The guides follow the current branch. For the collection API and other
changes added since the last release, install the branch from a Go module.

```sh
go get github.com/rabenauge/picsetgo@main
```

See the [Go API](go.md) for a complete example and [the CLI guide](cli.md)
for command-line usage.

## Use a tagged release in another Go module

Install the tagged release from another Go module.

```bash
go get github.com/rabenauge/picsetgo@v0.6.2
```

Go records `v0.6.2` in the consuming module's `go.mod`. The Git tag `v0.6.2`
sets the release version. The `go` directive in this module's `go.mod` specifies
the minimum Go version.
