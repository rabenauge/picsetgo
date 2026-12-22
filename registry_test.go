package picsetgo

import (
	"errors"
	"fmt"
	"image"
	"slices"
	"sync"
	"testing"
)

type registryDecoder struct {
	name   string
	match  func([]byte) bool
	decode func([]byte) (*Image, error)
}

func (d registryDecoder) Format() string                  { return d.name }
func (d registryDecoder) Match(b []byte) bool             { return d.match != nil && d.match(b) }
func (d registryDecoder) Decode(b []byte) (*Image, error) { return d.decode(b) }

func isolatedRegistry(t *testing.T) {
	t.Helper()
	mu.Lock()
	old := decoders
	decoders = nil
	mu.Unlock()
	t.Cleanup(func() { mu.Lock(); decoders = old; mu.Unlock() })
}

func TestRegistrySelectionAndErrorBoundary(t *testing.T) {
	for _, broken := range []bool{false, true} {
		t.Run(fmt.Sprint(broken), func(t *testing.T) {
			isolatedRegistry(t)
			want := &Image{Image: image.NewGray(image.Rect(0, 0, 2, 1)), Format: "first"}
			cause := errors.New("damaged recognized image")
			Register(registryDecoder{name: "unrelated", match: func([]byte) bool { return false }, decode: func([]byte) (*Image, error) { t.Fatal("unmatched decoder called"); return nil, nil }})
			Register(registryDecoder{name: "first", match: func([]byte) bool { return true }, decode: func([]byte) (*Image, error) {
				if broken {
					return nil, cause
				}
				return want, nil
			}})
			Register(registryDecoder{name: "later", match: func([]byte) bool { return true }, decode: func([]byte) (*Image, error) { t.Fatal("must not fall through a recognized format"); return nil, nil }})
			got, err := Decode([]byte("input"))
			if broken {
				var typed *DecodeError
				if got != nil || !errors.Is(err, cause) || !errors.As(err, &typed) || typed.Format != "first" {
					t.Fatalf("Decode()=%v,%v", got, err)
				}
			} else if err != nil || got != want {
				t.Fatalf("Decode()=%v,%v", got, err)
			}
		})
	}
}

func TestRegistrySnapshotsAndUnknownInput(t *testing.T) {
	isolatedRegistry(t)
	Register(registryDecoder{name: "plain"}) // no FormatDescriber implementation
	formats := RegisteredFormats()
	formats[0] = "modified"
	if got := RegisteredFormats(); !slices.Equal(got, []string{"plain"}) {
		t.Fatalf("registry exposed mutable names: %v", got)
	}
	infos := RegisteredFormatInfos()
	if len(infos) != 1 || infos[0].Format != "plain" {
		t.Fatalf("missing plain decoder metadata: %v", infos)
	}
	if img, err := Decode([]byte("unknown")); img != nil || err == nil {
		t.Fatalf("unknown input: %v,%v", img, err)
	}
	defer func() {
		if recover() == nil {
			t.Error("Register(nil) must panic")
		}
		if !slices.Equal(RegisteredFormats(), []string{"plain"}) {
			t.Error("nil registration changed registry")
		}
	}()
	Register(nil)
}

func TestConcurrentRegistrationAndDecode(t *testing.T) {
	isolatedRegistry(t)
	want := &Image{Image: image.NewGray(image.Rect(0, 0, 1, 1)), Format: "stable"}
	Register(registryDecoder{name: "stable", match: func([]byte) bool { return true }, decode: func([]byte) (*Image, error) { return want, nil }})
	var wg sync.WaitGroup
	for worker := 0; worker < 8; worker++ {
		wg.Go(func() {
			for i := 0; i < 20; i++ {
				Register(registryDecoder{name: fmt.Sprintf("extra-%d-%d", worker, i)})
				if got, err := Decode(nil); err != nil || got != want {
					t.Errorf("concurrent decode=%v,%v", got, err)
				}
				if names := RegisteredFormats(); len(names) == 0 || names[0] != "stable" {
					t.Errorf("invalid snapshot: %v", names)
				}
				RegisteredFormatInfos()
				if c, ok := LookupCodecCapabilities("stable"); !ok || !c.CanDecode {
					t.Errorf("missing decoder during registration: %+v", c)
				}
			}
		})
	}
	wg.Wait()
	if got := len(RegisteredFormats()); got != 161 {
		t.Fatalf("lost registrations: %d", got)
	}
}

type signatureRegistryDecoder struct {
	registryDecoder
	signature func([]byte) bool
}

func (d signatureRegistryDecoder) MatchSignature(data []byte) bool { return d.signature(data) }

func TestSignatureDetectionPrecedenceAndErrorBoundary(t *testing.T) {
	for _, matching := range []bool{false, true} {
		for _, broken := range []bool{false, true} {
			t.Run(fmt.Sprintf("matching=%v/broken=%v", matching, broken), func(t *testing.T) {
				isolatedRegistry(t)
				want := &Image{Image: image.NewGray(image.Rect(0, 0, 1, 1))}
				cause := errors.New("broken signature format")
				Register(registryDecoder{name: "heuristic", match: func([]byte) bool { return true }, decode: func([]byte) (*Image, error) {
					if matching {
						t.Fatal("heuristic hid a matching signature")
					}
					return want, nil
				}})
				Register(signatureRegistryDecoder{registryDecoder: registryDecoder{name: "signature", decode: func([]byte) (*Image, error) {
					if broken {
						return nil, cause
					}
					return want, nil
				}}, signature: func([]byte) bool { return matching }})
				Register(signatureRegistryDecoder{registryDecoder: registryDecoder{name: "later signature", decode: func([]byte) (*Image, error) {
					t.Fatal("equal signatures must retain registration order")
					return nil, nil
				}}, signature: func([]byte) bool { return matching }})
				got, err := Decode(nil)
				if matching && broken {
					var typed *DecodeError
					if got != nil || !errors.Is(err, cause) || !errors.As(err, &typed) || typed.Format != "signature" {
						t.Fatalf("Decode=(%v,%v)", got, err)
					}
				} else if err != nil || got != want {
					t.Fatalf("Decode=(%v,%v)", got, err)
				}
			})
		}
	}
}
