package updates

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"time"
)

// Env is what the publish and rollback commands use from outside.
type Env struct {
	Getenv    func(string) string
	OpenStore func(BucketConfig) (Store, error)
	Stdout    io.Writer
	Now       func() time.Time // nil means time.Now
}

// Publish runs `cadenza-updates publish`.
func Publish(ctx context.Context, args []string, env Env) error {
	fs := flag.NewFlagSet("publish", flag.ContinueOnError)
	dist := fs.String("dist", "", "the `npx expo export` output folder")
	runtime := fs.String("runtime", "", "the runtime version the update is for (app.json expo.runtimeVersion)")
	platform := fs.String("platform", "all", "ios, android or all")
	keyPath := fs.String("key", "", "the update signing key (PEM)")
	certPath := fs.String("cert", "", "the certificate the app is built with; the key must match it")
	message := fs.String("message", "", "a note kept with the update")
	appConfig := fs.String("app-config", "", "the public app config as JSON (`npx expo config --type public --json`)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *dist == "" || *runtime == "" || *keyPath == "" {
		return errors.New("usage: cadenza-updates publish --dist <dir> --runtime <version> --platform ios|android|all --key <pem> [--cert <pem>] [--message <text>] [--app-config <json>]")
	}
	in := PublishInput{Dist: *dist, Runtime: *runtime, Message: *message}
	var err error
	if in.Platforms, err = platforms(*platform); err != nil {
		return err
	}
	if *appConfig != "" {
		if in.AppConfig, err = readAppConfig(*appConfig); err != nil {
			return err
		}
	}
	p, err := newPublisher(env, *keyPath, *certPath, true)
	if err != nil {
		return err
	}
	out, err := p.Publish(ctx, in)
	if err != nil {
		return err
	}
	for _, u := range out {
		fmt.Fprintf(env.Stdout, "published %s update %s for runtime %s (%d files)\n", u.Platform, u.UpdateID, in.Runtime, u.Assets)
	}
	return nil
}

// Rollback runs `cadenza-updates rollback`.
func Rollback(ctx context.Context, args []string, env Env) error {
	fs := flag.NewFlagSet("rollback", flag.ContinueOnError)
	runtime := fs.String("runtime", "", "the runtime version to roll back")
	platform := fs.String("platform", "all", "ios, android or all")
	keyPath := fs.String("key", "", "the update signing key (PEM)")
	certPath := fs.String("cert", "", "the certificate the app is built with; the key must match it")
	to := fs.String("to", "", "republish this earlier update id")
	embedded := fs.Bool("embedded", false, "go back to the bundle built into the app")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *runtime == "" || *keyPath == "" || (*to == "") == !*embedded {
		return errors.New("usage: cadenza-updates rollback --runtime <version> --platform ios|android|all --key <pem> [--cert <pem>] (--to <update id> | --embedded)")
	}
	plats, err := platforms(*platform)
	if err != nil {
		return err
	}
	p, err := newPublisher(env, *keyPath, *certPath, false)
	if err != nil {
		return err
	}
	out, err := p.Rollback(ctx, RollbackInput{Runtime: *runtime, Platforms: plats, ToID: *to})
	if err != nil {
		return err
	}
	for _, u := range out {
		if u.UpdateID == "" {
			fmt.Fprintf(env.Stdout, "%s runtime %s now rolls back to the embedded bundle\n", u.Platform, *runtime)
		} else {
			fmt.Fprintf(env.Stdout, "%s runtime %s now gets update %s (a copy of %s)\n", u.Platform, *runtime, u.UpdateID, *to)
		}
	}
	return nil
}

func newPublisher(env Env, keyPath, certPath string, needURL bool) (*Publisher, error) {
	cfg, err := LoadConfig(env.Getenv)
	if err != nil {
		return nil, err
	}
	if needURL {
		if err := cfg.checkPublicURL(); err != nil {
			return nil, err
		}
	}
	signer, err := LoadSigner(keyPath)
	if err != nil {
		return nil, err
	}
	if certPath != "" {
		cert, err := os.ReadFile(certPath) // #nosec G304 -- the publisher names the certificate
		if err != nil {
			return nil, err
		}
		if err := signer.CheckCertificate(cert); err != nil {
			return nil, err
		}
	}
	store, err := env.OpenStore(cfg.Bucket)
	if err != nil {
		return nil, err
	}
	return &Publisher{Store: store, Signer: signer, PublicURL: cfg.PublicURL, Now: env.Now}, nil
}

func platforms(p string) ([]string, error) {
	switch p {
	case "all":
		return []string{PlatformIOS, PlatformAndroid}, nil
	case PlatformIOS, PlatformAndroid:
		return []string{p}, nil
	}
	return nil, fmt.Errorf("platform %q must be ios, android or all", p)
}

func readAppConfig(path string) (map[string]any, error) {
	b, err := os.ReadFile(path) // #nosec G304 -- the publisher names the file
	if err != nil {
		return nil, err
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return m, nil
}
