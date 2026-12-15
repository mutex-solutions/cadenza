package infrastructure

import (
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"fmt"
	"os"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/push/expopush"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/push/fcm"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/push/relaypush"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/push/webpush"
	"github.com/mutex-solutions/cadenza/internal/usecase"
	"github.com/mutex-solutions/cadenza/internal/usecase/notify"
)

const relayKey = "relay_key"

// NewPush builds the push providers (ADR-0016): Web Push and UnifiedPush
// always, with the server's own keys and no third party; the push relay for
// the official apps unless turned off; Expo and FCM when the self-hoster
// configured their own credentials. Keys are made on first start and kept
// in the settings.
func NewPush(ctx context.Context, s Settings, st sqlstore.Settings) (usecase.Push, error) {
	pub, priv, err := vapidKeys(ctx, st)
	if err != nil {
		return usecase.Push{}, err
	}
	out := usecase.Push{VAPIDPublicKey: pub}
	for _, provider := range []string{webpush.Provider, webpush.ProviderUnifiedPush} {
		wp, err := webpush.New(webpush.Config{VAPIDPublicKey: pub, VAPIDPrivateKey: priv, Subscriber: s.VAPIDSubject, Provider: provider,
			Services: s.WebPushServices})
		if err != nil {
			return usecase.Push{}, fmt.Errorf("web push: %w", err)
		}
		out.Senders = append(out.Senders, wp)
	}
	if s.PushRelay != "" {
		relay, err := newRelay(ctx, s.PushRelay, st)
		if err != nil {
			return usecase.Push{}, err
		}
		out.Senders = append(out.Senders, relay)
		out.RelayURL, out.RelayServer = s.PushRelay, relay.ServerID()
	}
	own, err := ownPush(s)
	out.Senders = append(out.Senders, own...)
	return out, err
}

// newRelay returns the push relay sender, signing with the server's relay
// key: the relay knows the server only by it.
func newRelay(ctx context.Context, url string, st sqlstore.Settings) (*relaypush.Sender, error) {
	seedHex, err := storedSecret(ctx, st, relayKey)
	if err != nil {
		return nil, err
	}
	seed, err := hex.DecodeString(seedHex)
	if err != nil || len(seed) != ed25519.SeedSize {
		return nil, fmt.Errorf("the stored push relay key is malformed; delete the %s setting to make a new one", relayKey)
	}
	r, err := relaypush.New(relaypush.Config{URL: url, Key: ed25519.NewKeyFromSeed(seed)})
	if err != nil {
		return nil, fmt.Errorf("CADENZA_PUSH_RELAY: %w", err)
	}
	return r, nil
}

// ownPush is Expo and FCM with the self-hoster's own credentials.
func ownPush(s Settings) ([]notify.Sender, error) {
	var out []notify.Sender
	if s.ExpoEnabled {
		out = append(out, expopush.New(expopush.Config{AccessToken: s.ExpoAccessToken}))
	}
	if s.FCMServiceAccount != "" {
		b, err := os.ReadFile(s.FCMServiceAccount)
		if err != nil {
			return nil, fmt.Errorf("read CADENZA_FCM_SERVICE_ACCOUNT_FILE: %w", err)
		}
		f, err := fcm.New(fcm.Config{ServiceAccountJSON: b})
		if err != nil {
			return nil, fmt.Errorf("fcm: %w", err)
		}
		out = append(out, f)
	}
	return out, nil
}

func vapidKeys(ctx context.Context, st sqlstore.Settings) (pub, priv string, err error) {
	if pub, err = settingOr(ctx, st, "vapid_public", ""); err != nil {
		return "", "", err
	}
	if priv, err = settingOr(ctx, st, "vapid_private", ""); err != nil {
		return "", "", err
	}
	if pub != "" && priv != "" {
		return pub, priv, nil
	}
	if pub, priv, err = webpush.GenerateVAPIDKeys(); err != nil {
		return "", "", fmt.Errorf("generate Web Push keys: %w", err)
	}
	if err := st.SetSetting(ctx, "vapid_public", pub); err != nil {
		return "", "", err
	}
	return pub, priv, st.SetSetting(ctx, "vapid_private", priv)
}
