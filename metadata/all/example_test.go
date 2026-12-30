package all_test

import (
	"fmt"

	"github.com/rabenauge/picsetgo/metadata/all"
)

// Discover the operations available in the current build. These totals
// describe the full registry. A selective build may return fewer keys.
func ExampleNewRegistry() {
	r, err := all.NewRegistry()
	if err != nil {
		panic(err)
	}
	var read, write, sanitize, profiles int
	for _, key := range r.Formats() {
		c, err := r.Capabilities(key)
		if err != nil {
			panic(err)
		}
		if c.CanRead {
			read++
		}
		if c.CanWrite {
			write++
		}
		if c.CanSanitize {
			sanitize++
		}
		if c.CanWriteICC {
			profiles++
		}
	}
	fmt.Println(read, "readable,", write, "editable,", sanitize, "with cleanup,", profiles, "with ICC editing")
	// Output: 69 readable, 24 editable, 18 with cleanup, 10 with ICC editing
}
