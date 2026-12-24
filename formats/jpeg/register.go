package jpeg

import "github.com/rabenauge/picsetgo"

func init() {
	picsetgo.Register(Decoder{})
	if err := picsetgo.RegisterEncoder(Encoder{}); err != nil {
		panic(err)
	}
}
