package template

import (
	"bytes"
	"testing"
)

// A definition is opened again under the same limit, so exactly MaxDataBytes is stored and one byte more isn't.
func TestAStoredDefinitionMayFillTheLimit(t *testing.T) {
	if err := CheckStoredSize(bytes.Repeat([]byte("x"), MaxDataBytes)); err != nil {
		t.Errorf("refused %d bytes: %v", MaxDataBytes, err)
	}
	if CheckStoredSize(bytes.Repeat([]byte("x"), MaxDataBytes+1)) == nil {
		t.Errorf("accepted %d bytes", MaxDataBytes+1)
	}
}
