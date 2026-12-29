package updates

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
)

// RollbackInput says where a (runtime, platforms) goes back to: an earlier
// update by id, or the bundle built into the app when ToID is empty. An update
// id belongs to one platform, so ToID needs exactly one.
type RollbackInput struct {
	Runtime   string
	Platforms []string
	ToID      string
}

// Rollback moves the pointers back. Going back to an earlier update
// republishes its manifest under a new id and time, because the app only
// loads an update newer than the one it runs; going back to the embedded
// bundle sends a signed rollBackToEmbedded directive whose commitTime is now.
func (p *Publisher) Rollback(ctx context.Context, in RollbackInput) ([]Published, error) {
	if in.ToID != "" && len(in.Platforms) != 1 {
		return nil, errors.New("an update id belongs to one platform; name ios or android, not all")
	}
	for _, platform := range in.Platforms {
		if err := checkTarget(in.Runtime, platform); err != nil {
			return nil, err
		}
	}
	var out []Published
	for _, platform := range in.Platforms {
		ptr, err := p.rollbackPointer(ctx, in, platform)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", platform, err)
		}
		if err := p.point(ctx, in.Runtime, platform, ptr); err != nil {
			return nil, err
		}
		out = append(out, Published{Platform: platform, UpdateID: ptr.UpdateID})
	}
	return out, nil
}

func (p *Publisher) rollbackPointer(ctx context.Context, in RollbackInput, platform string) (Pointer, error) {
	if in.ToID == "" {
		d := Directive{Type: DirectiveEmbedded, Parameters: map[string]any{
			"commitTime": p.now().UTC().Format(timeFormat),
		}}
		signed, err := p.signDirective(d)
		if err != nil {
			return Pointer{}, err
		}
		return Pointer{Kind: PointerEmbedded, Rollback: &signed}, nil
	}
	m, err := p.readManifest(ctx, in.Runtime, platform, in.ToID)
	if err != nil {
		return Pointer{}, err
	}
	if m.ID, err = newUUID(); err != nil {
		return Pointer{}, err
	}
	m.CreatedAt = p.now().UTC().Format(timeFormat)
	if m.Extra == nil {
		m.Extra = map[string]any{}
	}
	m.Extra["republishedFrom"] = in.ToID
	body, err := json.Marshal(m)
	if err != nil {
		return Pointer{}, err
	}
	signed, err := p.Signer.Sign(body)
	if err != nil {
		return Pointer{}, err
	}
	if err := writeJSON(ctx, p.Store, updateKey(in.Runtime, platform, m.ID), signed); err != nil {
		return Pointer{}, err
	}
	return Pointer{Kind: PointerUpdate, UpdateID: m.ID}, nil
}

// readManifest reads an update to publish again. What it returns gets a new
// signature, so the stored one must hold, and the signed body must be of this
// very update: a bucket can hold a changed or misplaced one.
func (p *Publisher) readManifest(ctx context.Context, runtime, platform, id string) (Manifest, error) {
	if !updateIDPattern.MatchString(id) {
		return Manifest{}, fmt.Errorf("update id %q is not a lower-case UUID", id)
	}
	var old Signed
	err := readJSON(ctx, p.Store, updateKey(runtime, platform, id), &old)
	if errors.Is(err, ErrNotFound) {
		return Manifest{}, fmt.Errorf("no update %s for runtime %s", id, runtime)
	}
	if err != nil {
		return Manifest{}, err
	}
	if err := p.Signer.verify(old); err != nil {
		return Manifest{}, fmt.Errorf("update %s cannot be published again: %w", id, err)
	}
	var m Manifest
	if err := json.Unmarshal([]byte(old.Body), &m); err != nil {
		return Manifest{}, fmt.Errorf("update %s: %w", id, err)
	}
	if got := m.Metadata[MetadataPlatform]; m.ID != id || m.RuntimeVersion != runtime || got != platform {
		return Manifest{}, fmt.Errorf("update %s cannot be published again: the bucket has update %s for %s, runtime %s, in its place", id, m.ID, got, m.RuntimeVersion)
	}
	return m, nil
}
