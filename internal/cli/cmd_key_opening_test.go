//go:build linux || darwin

package cli

import (
	"bytes"
	"crypto/ecdh"
	"crypto/hpke"
	"crypto/mlkem"
	"reflect"
	"testing"
)

// Go's own keys keep copies of the seeds. This finds them after a change of Go.
func TestKeyThatOpensIsWiped(t *testing.T) {
	o := newOpening()
	seeds := bytes.Clone(o.seeds)
	var kept hpke.PrivateKey
	must(t, o.use(func(k hpke.PrivateKey) error { kept = k; return nil }))
	pq := reflect.ValueOf(kept).Elem().FieldByName("pq").Elem().UnsafePointer()
	x := reflect.ValueOf(kept).Elem().FieldByName("t").Elem().UnsafePointer()
	if b := (*mlkem.DecapsulationKey768)(pq).Bytes(); len(bytes.Trim(b, "\x00")) != 0 {
		t.Error("the ML-KEM seed stays")
	}
	if b := (*ecdh.PrivateKey)(x).Bytes(); len(b) != 32 || len(bytes.Trim(b, "\x00")) != 0 {
		t.Error("the X25519 key stays")
	}
	if !bytes.Equal(o.seeds, seeds) {
		t.Error("its own seeds are needed again")
	}
	held := o.seeds
	locked := o.locked != nil
	o.wipe()
	if o.seeds != nil || !locked && len(bytes.Trim(held, "\x00")) != 0 {
		t.Error("the seeds stay")
	}
}
