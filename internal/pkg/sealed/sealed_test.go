package sealed

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

func box(t *testing.T, fill byte) *Box {
	t.Helper()
	b, err := New(bytes.Repeat([]byte{fill}, KeySize))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestOnlyTheSameKeyAndUseOpenAText(t *testing.T) {
	b := box(t, 1)
	hidden := b.Seal("secret-token", "c_1")
	if strings.Contains(hidden, "secret") || hidden == b.Seal("secret-token", "c_1") {
		t.Fatalf("sealed as %q", hidden)
	}
	if got, err := b.Open(hidden, "c_1"); err != nil || got != "secret-token" {
		t.Fatalf("opened: %q %v", got, err)
	}
	other := byte('A')
	if hidden[len(hidden)/2] == other {
		other = 'B'
	}
	changed := hidden[:len(hidden)/2] + string(other) + hidden[len(hidden)/2+1:]
	for name, try := range map[string]func() (string, error){
		"another key": func() (string, error) { return box(t, 2).Open(hidden, "c_1") },
		"another use": func() (string, error) { return b.Open(hidden, "c_2") },
		"changed":     func() (string, error) { return b.Open(changed, "c_1") },
		"cut":         func() (string, error) { return b.Open(hidden[:8], "c_1") },
		"no version":  func() (string, error) { return b.Open("secret-token", "c_1") },
		"empty":       func() (string, error) { return b.Open("", "c_1") },
	} {
		if got, err := try(); !errors.Is(err, ErrUnreadable) || got != "" {
			t.Errorf("%s: %q %v", name, got, err)
		}
	}
}

func TestAKeyOfAnotherSizeIsRefused(t *testing.T) {
	if _, err := New([]byte("short")); err == nil {
		t.Error("a short key was taken")
	}
}
