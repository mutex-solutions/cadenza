package grant

import (
	"bytes"
	"errors"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/keyhelper"
	"github.com/mutex-solutions/cadenza/internal/keyhelper/keytest"
)

// Wherever the key was opened, nothing of it stays, also when it finds no place.
func TestMovedLeavesNothingBehind(t *testing.T) {
	for name, place := range map[string]func(n int) (keyhelper.Secret, error){
		"a place":     func(n int) (keyhelper.Secret, error) { return &keytest.Secret{Value: make([]byte, n)}, nil },
		"no place":    func(int) (keyhelper.Secret, error) { return nil, errors.New("no memory") },
		"a small one": func(n int) (keyhelper.Secret, error) { return &keytest.Secret{Value: make([]byte, n-1)}, nil },
	} {
		value := []byte("npm_EXAMPLE_not_a_real_key")
		s, err := moved(value, place)
		if len(bytes.Trim(value, "\x00")) != 0 {
			t.Errorf("%s: the value is still there", name)
		}
		if (err == nil) != (name == "a place") || err == nil && string(s.Bytes()) != "npm_EXAMPLE_not_a_real_key" {
			t.Errorf("%s: %v", name, err)
		}
	}
}
