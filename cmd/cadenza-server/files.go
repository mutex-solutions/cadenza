package main

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/adapters/specmap"
	"github.com/mutex-solutions/cadenza/internal/app"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// withOwner runs fn on a started server as its owner.
func withOwner(cfg app.Config, fn func(ctx context.Context, s *app.Server, owner kernel.OwnerID) error) error {
	ctx := context.Background()
	s, err := app.New(ctx, cfg, Version, cfg.Logger(os.Stderr))
	if err != nil {
		return err
	}
	defer s.Close()
	owner, err := s.OwnerID(ctx)
	if err != nil {
		return fmt.Errorf("no owner yet: open the app to set it up first (%w)", err)
	}
	return fn(ctx, s, owner)
}

// runExport saves an artifact as a signed .cadenza file (ADR-0021).
func runExport(cfg app.Config, args []string) error {
	var pos []string
	var in spec.ExportFileInput
	for i := 0; i < len(args); i++ {
		switch {
		case args[i] == "--name" && i+1 < len(args):
			i++
			in.SenderName = args[i]
		case strings.HasPrefix(args[i], "-"):
			return fmt.Errorf("usage: cadenza-server export <artifact-id> <file.cadenza> [--name <sender>]")
		default:
			pos = append(pos, args[i])
		}
	}
	if len(pos) != 2 {
		return fmt.Errorf("usage: cadenza-server export <artifact-id> <file.cadenza> [--name <sender>]")
	}
	return withOwner(cfg, func(ctx context.Context, s *app.Server, owner kernel.OwnerID) error {
		f, err := os.Create(pos[1]) //nolint:gosec // the operator names the file to write on their own server
		if err != nil {
			return err
		}
		out, err := s.FileShare().ExportTo(ctx, owner, pos[0], specmap.ExportFileInputFromSpec(in), f)
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			os.Remove(pos[1]) //nolint:gosec // the file this command just created
			return err
		}
		return report(map[string]any{"file": pos[1], "size": out.File.Size, "sender": out.SenderName, "note": out.Note})
	})
}

// runOpen opens a .cadenza file read-only; a file from someone new needs --accept.
func runOpen(cfg app.Config, args []string) error {
	accept := false
	var pos []string
	for _, a := range args {
		switch {
		case a == "--accept":
			accept = true
		case strings.HasPrefix(a, "-"):
			return fmt.Errorf("usage: cadenza-server open <file.cadenza> [--accept]")
		default:
			pos = append(pos, a)
		}
	}
	if len(pos) != 1 {
		return fmt.Errorf("usage: cadenza-server open <file.cadenza> [--accept]")
	}
	return withOwner(cfg, func(ctx context.Context, s *app.Server, owner kernel.OwnerID) error {
		out, err := s.FileShare().OpenPath(ctx, owner, pos[0], accept)
		if err != nil {
			return err
		}
		note := ""
		if out.Status == spec.OpenFileNeedsOK {
			note = fmt.Sprintf("%s (%s) is new to you: check who sent it, then run again with --accept", out.Sender.Name, out.Sender.Fingerprint)
		}
		return report(map[string]any{"status": out.Status, "title": out.Title, "version": out.Version, "sender": out.Sender.Name,
			"fingerprint": out.Sender.Fingerprint, "artifact_id": out.ArtifactID, "note": note})
	})
}
