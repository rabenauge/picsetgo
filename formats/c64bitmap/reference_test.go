package c64bitmap

import (
	"testing"

	"github.com/rabenauge/picsetgo/internal/testfixture"
)

func loadReference(t *testing.T, name string, dst any) {
	t.Helper()
	testfixture.LoadReference(t, "../../testimgs/c64bitmap", name, dst)
}
