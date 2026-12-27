package webpush_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/push/webpush"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/notify"
)

func TestABrowserTheServerCannotSendToIsRefusedWhenItRegisters(t *testing.T) {
	pub, priv, err := webpush.GenerateVAPIDKeys()
	if err != nil {
		t.Fatal(err)
	}
	s, err := webpush.New(webpush.Config{VAPIDPublicKey: pub, VAPIDPrivateKey: priv, Subscriber: "mailto:ops@example.com"})
	if err != nil {
		t.Fatal(err)
	}
	e := testkit.New(t)
	svc := notify.NewService(notify.Deps{Repo: e.Store.Notify(), Senders: []notify.Sender{s}, Describe: e.Library, Counter: e.Library,
		Events: e.Store.Events(), Clock: e.Clock, Log: slog.New(slog.NewTextHandler(io.Discard, nil))})
	owner, _ := e.Owner(t)
	register := func(endpoint string) error {
		token := json.RawMessage(`{"endpoint":"` + endpoint + `","keys":{"p256dh":"k","auth":"a"}}`)
		_, err := svc.Register(context.Background(), owner, "", notify.DeviceInput{Provider: webpush.Provider, Token: token})
		return err
	}
	err = register("https://push.unknown.test/x")
	if !kernel.Is(err, kernel.KindInvalid) || !strings.Contains(err.Error(), "can't send notifications to this browser: push.unknown.test") {
		t.Fatalf("registering a browser with an unknown push service: %v, want a refusal in plain words", err)
	}
	if list, err := svc.Devices(context.Background(), owner); err != nil || len(list.Devices) != 0 {
		t.Fatalf("the refused browser must not be stored: %+v %v", list, err)
	}
	if err := register("https://jmt17.google.com/fcm/send/x"); err != nil {
		t.Fatalf("Chromium: %v", err)
	}
}
