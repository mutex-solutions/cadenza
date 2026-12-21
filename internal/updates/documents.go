package updates

import (
	"context"
	"encoding/json"
	"fmt"
)

// Signed is a manifest or directive exactly as the app receives it: Body is
// the part's bytes and Signature the expo-signature header value made over
// them. Body is kept as a string so its bytes survive the JSON round trip.
type Signed struct {
	Body      string `json:"body"`
	Signature string `json:"signature"`
}

// The pointer kinds.
const (
	PointerUpdate   = "update"
	PointerEmbedded = "rollBackToEmbedded"
)

// Pointer says what a (runtime, platform) gets now.
type Pointer struct {
	Kind string `json:"kind"`
	// UpdateID is the current update, for PointerUpdate.
	UpdateID string `json:"updateId,omitempty"`
	// Rollback is the signed rollBackToEmbedded directive, for PointerEmbedded.
	Rollback *Signed `json:"rollback,omitempty"`
	// NoUpdate is a signed noUpdateAvailable directive, sent to a phone that
	// already runs what the pointer names.
	NoUpdate Signed `json:"noUpdate"`
}

func (p Pointer) check() error {
	switch {
	case p.Kind == PointerUpdate && updateIDPattern.MatchString(p.UpdateID):
	case p.Kind == PointerEmbedded && p.Rollback != nil:
	default:
		return fmt.Errorf("pointer kind %q is not valid", p.Kind)
	}
	if p.NoUpdate.Body == "" {
		return fmt.Errorf("pointer has no noUpdateAvailable directive")
	}
	return nil
}

func readJSON(ctx context.Context, s Store, key string, v any) error {
	b, err := readAll(ctx, s, key)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(b, v); err != nil {
		return fmt.Errorf("%s: %w", key, err)
	}
	return nil
}

func readPointer(ctx context.Context, s Store, runtime, platform string) (Pointer, error) {
	var p Pointer
	if err := readJSON(ctx, s, pointerKey(runtime, platform), &p); err != nil {
		return Pointer{}, err
	}
	if err := p.check(); err != nil {
		return Pointer{}, err
	}
	return p, nil
}

func writeJSON(ctx context.Context, s Store, key string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return s.Put(ctx, key, b, "application/json")
}
