//go:build libheif && cgo

// Package testversion exposes the build SDK version to native regression tests.
// It is not imported by the production decoder.
package testversion

/*
#cgo pkg-config: libheif
#include <libheif/heif.h>
#if LIBHEIF_HAVE_VERSION(1, 20, 0)
#define PICSETGO_TEST_MEMORY_LIMITS 1
#else
#define PICSETGO_TEST_MEMORY_LIMITS 0
#endif
*/
import "C"

const MemoryLimits = C.PICSETGO_TEST_MEMORY_LIMITS != 0
