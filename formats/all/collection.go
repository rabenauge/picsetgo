package all

import (
	"github.com/rabenauge/picsetgo"
	meta "github.com/rabenauge/picsetgo/metadata/all"
)

func init() { picsetgo.RegisterCollectionMetadata(meta.NewRegistry) }
