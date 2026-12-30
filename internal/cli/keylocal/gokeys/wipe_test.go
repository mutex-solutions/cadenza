package gokeys

import (
	"bytes"
	"crypto/ecdh"
	"crypto/mlkem"
	"crypto/rand"
	"reflect"
	"regexp"
	"runtime"
	"testing"
)

// tried are the versions of Go whose keys were looked at. Before another one is
// added: read how crypto/mlkem and crypto/ecdh keep a key there, and that
// nothing of it lies outside of what is overwritten here.
var tried = regexp.MustCompile(`^go1\.26(?:\.|$|[ -])`)

func TestThisVersionOfGoWasTried(t *testing.T) {
	if v := runtime.Version(); !tried.MatchString(v) {
		t.Errorf("%s: nobody looked yet how it keeps private keys", v)
	}
}

func TestKeysAreOverwritten(t *testing.T) {
	pq, err := mlkem.GenerateKey768()
	if err != nil {
		t.Fatal(err)
	}
	x, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		seed func() []byte
		wipe func() bool
	}{
		"ML-KEM": {pq.Bytes, func() bool { return WipeMLKEM(pq) }},
		"X25519": {x.Bytes, func() bool { return WipeX25519(x) }},
	} {
		if len(bytes.Trim(c.seed(), "\x00")) == 0 {
			t.Fatalf("%s: no key to begin with", name)
		}
		if !c.wipe() || len(bytes.Trim(c.seed(), "\x00")) != 0 {
			t.Errorf("%s: the seed stays", name)
		}
	}
}

// A key that another version keeps in another way is left alone.
func TestAnotherLayoutIsLeftAlone(t *testing.T) {
	kept := []byte("kept")
	for name, v := range map[string]any{
		"no pointer": struct{ A int }{1}, "a pointer in it": &struct{ B []byte }{kept}, "no struct": &kept, "nil": (*struct{ A int })(nil), "an array of pointers": &struct{ A [1]*int }{},
	} {
		if wipeStruct(reflect.ValueOf(v)) {
			t.Errorf("%s: overwritten", name)
		}
	}
	if wipeBytes(reflect.Value{}) || wipeBytes(reflect.ValueOf("text")) || wipeBytes(reflect.ValueOf([]int{1})) || string(kept) != "kept" {
		t.Error("something else was overwritten")
	}
}
