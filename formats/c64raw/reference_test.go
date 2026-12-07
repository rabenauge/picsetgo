package c64raw

import (
	"testing"

	"github.com/rabenauge/picsetgo/internal/testfixture"
)

func loadReference(t *testing.T, name string, dst any) {
	t.Helper()
	testfixture.LoadReference(t, "../../testimgs/c64raw", name, dst)
}
