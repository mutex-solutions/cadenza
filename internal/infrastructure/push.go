package infrastructure

import (
	"context"
	"fmt"
	"os"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/push/expopush"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/push/fcm"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/push/webpush"
	"github.com/mutex-solutions/cadenza/internal/usecase"
	"github.com/mutex-solutions/cadenza/internal/usecase/notify"
)

// NewPush builds the push providers: Web Push always, Expo and FCM when the
// self-hoster configured their own credentials. The Web Push keys are made
// on first start and kept in the settings.
func NewPush(ctx context.Context, s Settings, st sqlstore.Settings) (usecase.Push, error) {
	pub, priv, err := vapidKeys(ctx, st)
	if err != nil {
		return usecase.Push{}, err
	}
	wp, err := webpush.New(webpush.Config{VAPIDPublicKey: pub, VAPIDPrivateKey: priv, Subscriber: s.VAPIDSubject})
	if err != nil {
		return usecase.Push{}, fmt.Errorf("web push: %w", err)
	}
	senders := []notify.Sender{wp}
	if s.ExpoEnabled {
		senders = append(senders, expopush.New(expopush.Config{AccessToken: s.ExpoAccessToken}))
	}
	if s.FCMServiceAccount != "" {
		b, err := os.ReadFile(s.FCMServiceAccount)
		if err != nil {
			return usecase.Push{}, fmt.Errorf("read CADENZA_FCM_SERVICE_ACCOUNT_FILE: %w", err)
		}
		f, err := fcm.New(fcm.Config{ServiceAccountJSON: b})
		if err != nil {
			return usecase.Push{}, fmt.Errorf("fcm: %w", err)
		}
		senders = append(senders, f)
	}
	return usecase.Push{Senders: senders, VAPIDPublicKey: pub}, nil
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
