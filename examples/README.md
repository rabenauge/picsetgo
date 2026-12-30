# Go examples

Run the commands from the repository root in a POSIX shell. The programs use
the current Go module. Each writer [creates a new private file](internal/output/output.go)
and refuses to overwrite an existing path, including the input. Use a fresh
directory for each run.

```sh
demo=$(mktemp -d)
```

## Inspect document layers and choose a preview

[inspect](inspect/main.go) detects the format and reads metadata without
rendering pixels. Try a layered Photoshop document and a cursor.

```sh
go run ./examples/inspect testimgs/psd/swatches.psd
go run ./examples/inspect -size 32 testimgs/cursors/dot.cur
```

The document reports one layer named `L1`. The cursor offers a 3×3 icon.
`metadata.SelectPreview` chooses the smallest entry covering the target
size, falling back to the largest available entry. An empty preview type
accepts all kinds. Use `metadata.PreviewThumbnail` to restrict the search.
Selection uses stored dimensions and leaves pixel validity unverified.
See [embedded previews](../docs/previews.md) for decoding options.

## Exchange XMP and handle conflicting values

[sidecar](sidecar/main.go) imports a packet into a new image or exports
supported global fields. A sidecar can contain GPS coordinates and other
sensitive information. Keep the original file for native packets, profiles
and frame metadata.

Create a sample packet, apply it to a bundled PNG and export the result.

```sh
image=testimgs/c64bitmap/images/abc58d5127d7cdf313be.png
cat > "$demo/credit.xmp" <<'XMP'
<rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#">
  <rdf:Description xmlns:dc="http://purl.org/dc/elements/1.1/"
      dc:title="Harbor" dc:rights="Example Studio">
    <dc:creator><rdf:Seq><rdf:li>Ada</rdf:li></rdf:Seq></dc:creator>
  </rdf:Description>
</rdf:RDF>
XMP
go run ./examples/sidecar import "$image" "$demo/credit.xmp" "$demo/labeled.png"
go run ./examples/sidecar export "$demo/labeled.png" "$demo/labeled.xmp"
```

Change the title in a separate packet. The next import intentionally fails
with a `title` conflict and leaves `rejected.png` absent.

```sh
sed 's/Harbor/Port/' "$demo/credit.xmp" > "$demo/new.xmp"
go run ./examples/sidecar import "$demo/labeled.png" "$demo/new.xmp" "$demo/rejected.png"
```

After reviewing the change, choose `replace` to accept the new title. Other
policies are `keep` to fill missing fields and `union` to combine lists while
keeping existing single values. [XMP import](../docs/metadata/sidecars.md)
checks all requested changes before writing.

```sh
go run ./examples/sidecar -conflict replace import \
  "$demo/labeled.png" "$demo/new.xmp" "$demo/retitled.png"
```

## Clean a copy and verify the result

[privacy](privacy/main.go) requests `RemovePersonalData | KeepCopyright`,
rereads the output and checks the copyright notice and a selection of
sensitive fields. It prints only statuses and field names from
`metadata.Diff`. For the example above, expect `lost authors`.

```sh
go run ./examples/privacy "$demo/retitled.png" "$demo/public.png"
go run ./examples/sidecar export "$demo/public.png" "$demo/public.xmp"
```

The exported packet retains the title `Port` and notice `Example Studio`.
Inspect the result before sharing. [Privacy cleanup](../docs/metadata/privacy.md)
cannot guarantee anonymity. The comparison omits native blocks and pixels.

## Change a Koala screen's background

[koala](koala/main.go) uses `retro.RewriteScreen` to set the shared C64 color
code to blue. This changes how the picture displays while preserving the
bitmap, screen bytes and color RAM. The bundled file changes by one byte.

```sh
go run ./examples/koala -background 6 testimgs/koala/rabenauge.koa "$demo/blue.koa"
```

See the [C64 guide](../docs/formats/retro/c64.md) for cell edits and other
native screen layouts.
