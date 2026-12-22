# Adding an input format

[Documentation](../README.md) · [Development](README.md)

Create a package that implements `picsetgo.Decoder` and registers itself:

```go
package myformat

import "github.com/rabenauge/picsetgo"

type Decoder struct{}

func init() { picsetgo.Register(Decoder{}) }
func (Decoder) Format() string { return "myformat" }
func (Decoder) Match(data []byte) bool { return len(data) > 4 /* ... */ }
func (Decoder) Decode(data []byte) (*picsetgo.Image, error) { /* ... */ }
```

Then import it for side effects:

```go
import _ "your/module/formats/myformat"
```

For a bundled codec, add its import to [formats/all](../../formats/all/all.go).
Declare [decoder capabilities](../capabilities.md#decoder-capabilities)
and implement `CollectionDecoder` if callers can select individual entries.
Test the default decode path and any additional entry points with valid
and malformed inputs. Add the format guide and [regenerate the index](README.md#documentation).
