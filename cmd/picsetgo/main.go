// Command picsetgo inspects, converts and exports images. It also reads,
// copies, edits and removes metadata without re-encoding the image.
//
//	picsetgo -format-capabilities all
//	picsetgo -metadata-capabilities all
//	picsetgo -metadata-json photo.jpg
//	picsetgo -set-metadata "title=North Sea" -o edited.jpg photo.jpg
//	picsetgo -remove-gps -o public.jpg photo.jpg
//
// For metadata edits and privacy cleanup, use -o to keep the original file.
// Omitting -o replaces the input after a successful rewrite. Run picsetgo
// -help for conversion options and field selection.
package main

import "os"

func main() {
	os.Exit(run(os.Args[0], os.Args[1:], os.Stdout, os.Stderr))
}
