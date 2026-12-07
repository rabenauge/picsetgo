package main

import "github.com/rabenauge/picsetgo/formats/dds"

func init() { decodeDDSMipmap = dds.DecodeMipLevel }
