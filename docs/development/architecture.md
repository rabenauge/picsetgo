# How PicSetGo loads and saves an image

[Documentation](../README.md) · [Development](README.md)

## Read the source

Import [formats/all](../../formats/all/all.go) or selected codec packages.
They register decoders and encoders at initialization. The [decoder registry](../../decoder.go)
uses the contents of the input to choose a decoder. For a stream, the
[reader path](../../reader.go) can use a codec's streaming or random-access
implementation when available. The caller owns the stream.

Choose the least expensive operation that answers the question.

| Question | API |
| --- | --- |
| What kind of file is this? | [Identify](../previews.md) |
| Which tags or profiles does it contain? | [Metadata registry](../metadata/api.md) |
| What pages, sizes or frames are available? | [OpenCollection](../collections.md) |
| What does it look like at a smaller size? | [DecodePreview](../previews.md) |
| What are the pixels and decoder details? | [Decode, DecodeReader or DecodeFile](../go.md) |

A [collection](../../collection.go) retains encoded bytes and entry descriptors.
A codec implementing `CollectionDecoder` supplies the index and deferred reads.
An animation may need earlier frames to reconstruct the selected canvas.

## Save a result

For a new image, [Encode](../../encode.go) selects an encoder by format key
and writes to the caller's stream. Encoders declare their own settings and
constraints. The input format and output format can differ.

For an edit to the source tags, the [metadata registry](../../metadata/registry.go)
validates a patch and asks the selected adapter to rewrite the container.
For conversion with a [transfer policy](../metadata/transfer.md), the
[decoded package](../../metadata/decoded/) combines encoding with a metadata
transfer plan. Check its warnings and skipped fields.

## Expose a format

[Capabilities](../../capabilities/formats.go) combines registered codecs with
a metadata registry. The [CLI](../../cmd/picsetgo/) and
[WebAssembly bridge](../../cmd/picsetgo-wasm/) use those packages directly.
The [selective build script](../../scripts/build-formats.sh) limits which
format packages and adapters are linked. The [format table](../formats/README.md)
uses the full build.
