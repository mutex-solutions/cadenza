package discovery

import (
	"context"
	"testing"
	"testing/synctest"
)

func TestRunWaitsForTheAdvertisement(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		cfg := validConfig()
		started, release, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
		cfg.Advertise = func(ctx context.Context, _ MDNSService) error {
			close(started)
			<-ctx.Done()
			<-release
			return nil
		}
		a, err := New(cfg)
		if err != nil {
			t.Fatal(err)
		}
		ctx, stop := context.WithCancel(t.Context())
		go func() { defer close(done); a.Run(ctx) }()
		<-started
		stop()
		synctest.Wait()
		select {
		case <-done:
			t.Error("Run returned before mDNS stopped")
		default:
		}
		close(release)
		<-done
	})
}
