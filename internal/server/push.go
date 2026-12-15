package server

import (
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"fmt"
	"os"

	"github.com/mutex-solutions/cadenza/internal/adapter/expopush"
	"github.com/mutex-solutions/cadenza/internal/adapter/fcm"
	"github.com/mutex-solutions/cadenza/internal/adapter/relaypush"
	"github.com/mutex-solutions/cadenza/internal/adapter/webpush"
	"github.com/mutex-solutions/cadenza/internal/notify"
)

// pushSetup is the push providers and what the apps need to register.
type pushSetup struct {
	senders     []notify.Sender
	vapidPublic string
	relayServer string
}

// push builds the push providers (ADR-0016): Web Push and UnifiedPush
// always, with the server's own keys and no third party; the push relay for
// the official apps unless turned off; Expo and FCM when the self-hoster
// configured their own credentials.
func (s *Server) push(ctx context.Context) (pushSetup, error) {
	pub, priv, err := s.vapidKeys(ctx)
	if err != nil {
		return pushSetup{}, err
	}
	out := pushSetup{vapidPublic: pub}
	for _, provider := range []string{webpush.Provider, webpush.ProviderUnifiedPush} {
		wp, err := webpush.New(webpush.Config{VAPIDPublicKey: pub, VAPIDPrivateKey: priv, Subscriber: s.cfg.VAPIDSubject, Provider: provider})
		if err != nil {
			return pushSetup{}, fmt.Errorf("web push: %w", err)
		}
		out.senders = append(out.senders, wp)
	}
	if s.cfg.PushRelay != "" {
		relay, err := s.relay(ctx)
		if err != nil {
			return pushSetup{}, err
		}
		out.senders, out.relayServer = append(out.senders, relay), relay.ServerID()
	}
	more, err := s.ownPush()
	out.senders = append(out.senders, more...)
	return out, err
}

// vapidKeys returns the server's Web Push keys, made on first start.
func (s *Server) vapidKeys(ctx context.Context) (pub, priv string, err error) {
	if pub, err = s.settingOr(ctx, "vapid_public", ""); err != nil {
		return "", "", err
	}
	if priv, err = s.settingOr(ctx, "vapid_private", ""); err != nil || (pub != "" && priv != "") {
		return pub, priv, err
	}
	if pub, priv, err = webpush.GenerateVAPIDKeys(); err != nil {
		return "", "", fmt.Errorf("generate Web Push keys: %w", err)
	}
	st := s.store.Settings()
	if err := st.SetSetting(ctx, "vapid_public", pub); err != nil {
		return "", "", err
	}
	return pub, priv, st.SetSetting(ctx, "vapid_private", priv)
}

// relay returns the push relay sender, signing with the server's relay key
// (made on first start; the relay knows the server only by it).
func (s *Server) relay(ctx context.Context) (*relaypush.Sender, error) {
	seed, err := s.secret(ctx, "relay_key")
	if err != nil {
		return nil, err
	}
	b, err := hex.DecodeString(seed)
	if err != nil || len(b) != ed25519.SeedSize {
		return nil, fmt.Errorf("the stored push relay key is damaged; delete the relay_key setting to make a new one")
	}
	r, err := relaypush.New(relaypush.Config{URL: s.cfg.PushRelay, Key: ed25519.NewKeyFromSeed(b)})
	if err != nil {
		return nil, fmt.Errorf("CADENZA_PUSH_RELAY: %w", err)
	}
	return r, nil
}

// ownPush is Expo and FCM with the self-hoster's own credentials.
func (s *Server) ownPush() ([]notify.Sender, error) {
	var out []notify.Sender
	if s.cfg.ExpoEnabled {
		out = append(out, expopush.New(expopush.Config{AccessToken: s.cfg.ExpoAccessToken}))
	}
	if s.cfg.FCMServiceAccount != "" {
		b, err := os.ReadFile(s.cfg.FCMServiceAccount)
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
