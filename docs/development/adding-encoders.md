# Adding an export format

[Documentation](../README.md) · [Development](README.md)

Implement `picsetgo.Encoder` in a codec package:

```go
type Encoder interface {
    FormatInfo() picsetgo.ExportFormatInfo
    Encode(w io.Writer, img *picsetgo.Image, options any) error
}
```

Register an instance with `picsetgo.RegisterEncoder`, normally from `init()`:

```go
func init() {
    if err := picsetgo.RegisterEncoder(MyEncoder{}); err != nil {
        panic(err)
    }
}
```

Here `MyEncoder{}` denotes your concrete implementation. Its metadata must
include a format name, at least one extension and at least one concrete MIME
type without parameters. Names/extensions contain ASCII letters, digits,
`-`, `_` or `+`; extensions may have a leading dot. The first extension is the
default output suffix, and the first MIME type is used for data URLs. Names and
extensions are normalized to lowercase. Duplicate names or extensions are
rejected atomically, leaving the registry unchanged. Registration copies the
metadata and cannot replace an existing encoder.

Encoders must support concurrent calls, keep the writer open, and leave source
images and options unchanged. Validate option types and values before writing;
wrap `ErrInvalidEncodeOptions` for unsupported settings. A still export receives
an image with `Frames` omitted. Animation encoders receive the original frame
semantics, including [GIF partial frames and metadata](../formats/gif.md#gif-animation-playback). They must
interpret these correctly; this API does not normalize animation playback.

Importing the codec package registers it for all shared helpers. Add its import
to the CLI build (or the application's codec bundle) to expose it automatically
in CLI help, extension selection and `-export-formats-json`. No CLI dispatch
changes are needed. Decoder registration remains separate: supporting import
of a format does not imply support for export. See
[`encode_example_test.go`](../../encode_example_test.go) for a compilable example.
