package updates

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"time"
)

// Publisher writes updates and rollbacks to the bucket.
type Publisher struct {
	Store     Store
	Signer    *Signer
	PublicURL string           // the service's public base URL, put into asset URLs
	Now       func() time.Time // nil means time.Now
}

// PublishInput is one export to publish.
type PublishInput struct {
	Dist      string   // the `npx expo export` output folder
	Runtime   string   // the runtime version the update is for
	Platforms []string // "ios", "android" or both
	Message   string   // kept in the manifest's extra, for people reading the bucket
	// AppConfig is the public app config (`npx expo config --type public
	// --json`); the app reads it as Constants.expoConfig while it runs an update.
	AppConfig map[string]any
}

// Published is one platform's new update.
type Published struct {
	Platform string
	UpdateID string
	Assets   int
}

type prepared struct {
	platform string
	manifest Signed
	id       string
	files    []file
}

// Publish uploads the assets of every platform, then their manifests, then
// moves the pointers, so no phone sees a manifest before its files exist.
func (p *Publisher) Publish(ctx context.Context, in PublishInput) ([]Published, error) {
	if err := checkAssetBase(p.PublicURL); err != nil {
		return nil, err
	}
	var all []prepared
	for _, platform := range in.Platforms {
		if err := checkTarget(in.Runtime, platform); err != nil {
			return nil, err
		}
		pr, err := p.prepare(in, platform)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", platform, err)
		}
		all = append(all, pr)
	}
	uploaded := map[string]bool{}
	for _, pr := range all {
		if err := p.uploadAssets(ctx, pr.files, uploaded); err != nil {
			return nil, err
		}
	}
	for _, pr := range all {
		if err := writeJSON(ctx, p.Store, updateKey(in.Runtime, pr.platform, pr.id), pr.manifest); err != nil {
			return nil, fmt.Errorf("writing the %s manifest: %w", pr.platform, err)
		}
	}
	out := make([]Published, 0, len(all))
	for _, pr := range all {
		if err := p.point(ctx, in.Runtime, pr.platform, Pointer{Kind: PointerUpdate, UpdateID: pr.id}); err != nil {
			return nil, err
		}
		out = append(out, Published{Platform: pr.platform, UpdateID: pr.id, Assets: len(pr.files)})
	}
	return out, nil
}

func (p *Publisher) prepare(in PublishInput, platform string) (prepared, error) {
	launch, files, err := exportFiles(in.Dist, platform, p.PublicURL)
	if err != nil {
		return prepared{}, err
	}
	id, err := newUUID()
	if err != nil {
		return prepared{}, err
	}
	m := Manifest{
		ID:             id,
		CreatedAt:      p.now().UTC().Format(timeFormat),
		RuntimeVersion: in.Runtime,
		LaunchAsset:    launch.asset,
		Assets:         make([]Asset, 0, len(files)),
		Metadata:       map[string]string{MetadataPlatform: platform},
		Extra:          map[string]any{},
	}
	for _, f := range files {
		m.Assets = append(m.Assets, f.asset)
	}
	if in.AppConfig != nil {
		m.Extra["expoClient"] = in.AppConfig
	}
	if in.Message != "" {
		m.Extra["message"] = in.Message
	}
	body, err := json.Marshal(m)
	if err != nil {
		return prepared{}, err
	}
	signed, err := p.Signer.Sign(body)
	if err != nil {
		return prepared{}, err
	}
	return prepared{platform: platform, manifest: signed, id: id, files: append([]file{launch}, files...)}, nil
}

func (p *Publisher) uploadAssets(ctx context.Context, files []file, done map[string]bool) error {
	for _, f := range files {
		if done[f.sha256Hex] {
			continue
		}
		key := assetKey(f.sha256Hex)
		exists, err := p.Store.Exists(ctx, key)
		if err != nil {
			return fmt.Errorf("checking %s: %w", key, err)
		}
		if !exists {
			if err := p.Store.Put(ctx, key, f.body, f.asset.ContentType); err != nil {
				return fmt.Errorf("uploading %s: %w", key, err)
			}
		}
		done[f.sha256Hex] = true
	}
	return nil
}

// point signs a fresh noUpdateAvailable directive into ptr and writes it.
func (p *Publisher) point(ctx context.Context, runtime, platform string, ptr Pointer) error {
	noUpdate, err := p.signDirective(Directive{Type: DirectiveNoUpdate})
	if err != nil {
		return err
	}
	ptr.NoUpdate = noUpdate
	if err := writeJSON(ctx, p.Store, pointerKey(runtime, platform), ptr); err != nil {
		return fmt.Errorf("moving the %s pointer: %w", platform, err)
	}
	return nil
}

func (p *Publisher) signDirective(d Directive) (Signed, error) {
	body, err := json.Marshal(d)
	if err != nil {
		return Signed{}, err
	}
	return p.Signer.Sign(body)
}

func (p *Publisher) now() time.Time {
	if p.Now != nil {
		return p.Now()
	}
	return time.Now()
}

// timeFormat is ISO 8601 in UTC with milliseconds, which both clients parse.
const timeFormat = "2006-01-02T15:04:05.000Z"

// newUUID returns a random (version 4) UUID, the form the protocol requires
// for an update id.
func newUUID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}
