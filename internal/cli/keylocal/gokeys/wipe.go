// Package gokeys overwrites the private keys of Go's own library, which has no
// call for that. It looks into their unexported fields, so it depends on how a
// version of Go keeps them: its test fails under every version it wasn't tried
// with, and CI builds no other. Built by hand with another version nothing
// breaks: a key that isn't kept as expected is left as it is.
package gokeys

import (
	"crypto/ecdh"
	"crypto/mlkem"
	"reflect"
	"unsafe"
)

// WipeMLKEM overwrites a key for ML-KEM. It reports whether it could.
func WipeMLKEM(key *mlkem.DecapsulationKey768) bool {
	v := reflect.ValueOf(key).Elem()
	if v.Kind() != reflect.Struct || v.NumField() == 0 {
		return false
	}
	return wipeStruct(v.Field(0))
}

// WipeX25519 overwrites a key for X25519. It reports whether it could.
func WipeX25519(key *ecdh.PrivateKey) bool {
	return wipeBytes(reflect.ValueOf(key).Elem().FieldByName("privateKey"))
}

func wipeBytes(b reflect.Value) bool {
	if !b.IsValid() || b.Kind() != reflect.Slice || b.Type().Elem().Kind() != reflect.Uint8 {
		return false
	}
	clear(b.Bytes())
	return true
}

// wipeStruct overwrites the numbers p points to.
func wipeStruct(p reflect.Value) bool {
	if p.Kind() != reflect.Pointer || p.IsNil() || p.Type().Elem().Kind() != reflect.Struct || holdsPointer(p.Type().Elem()) {
		return false
	}
	clear(unsafe.Slice((*byte)(p.UnsafePointer()), p.Type().Elem().Size()))
	return true
}

func holdsPointer(t reflect.Type) bool {
	switch t.Kind() {
	case reflect.Struct:
		for i := range t.NumField() {
			if holdsPointer(t.Field(i).Type) {
				return true
			}
		}
		return false
	case reflect.Array:
		return holdsPointer(t.Elem())
	default:
		return t.Kind() > reflect.Complex128
	}
}
