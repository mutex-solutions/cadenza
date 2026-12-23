package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/adapters/specmap"
	"github.com/mutex-solutions/cadenza/internal/app"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/fileshare"
)

// withOwner runs fn on a started server as its owner.
func withOwner(cfg app.Config, fn func(ctx context.Context, s *app.Server, owner kernel.OwnerID) error) error {
	if err := checkDatabase(cfg); err != nil {
		return err
	}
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

// runExport saves an artifact as a signed .cadenza file.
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
		var out fileshare.ExportFileOutput
		err := replaceFile(pos[1], func(w io.Writer) error {
			var err error
			out, err = s.FileShare().ExportTo(ctx, owner, pos[0], specmap.ExportFileInputFromSpec(in), w)
			return err
		})
		if err != nil {
			return err
		}
		return report(map[string]any{"file": pos[1], "size": out.File.Size, "sender": out.SenderName, "note": out.Note})
	})
}

// runOpen opens a .cadenza file read-only; a file from someone new needs
// --accept, and one the owner already has is added again only with --again.
func runOpen(cfg app.Config, args []string) error {
	accept, again := false, false
	var pos []string
	for _, a := range args {
		switch {
		case a == "--accept":
			accept = true
		case a == "--again":
			again = true
		case strings.HasPrefix(a, "-"):
			return fmt.Errorf("usage: cadenza-server open <file.cadenza> [--accept] [--again]")
		default:
			pos = append(pos, a)
		}
	}
	if len(pos) != 1 {
		return fmt.Errorf("usage: cadenza-server open <file.cadenza> [--accept] [--again]")
	}
	return withOwner(cfg, func(ctx context.Context, s *app.Server, owner kernel.OwnerID) error {
		out, err := s.FileShare().OpenPath(ctx, owner, pos[0], fileshare.OpenFileInput{Accept: accept, Check: !again})
		if err != nil {
			return err
		}
		note := ""
		switch out.Status {
		case spec.OpenFileNeedsOK:
			note = fmt.Sprintf("%s (%s) is new to you: check who sent it, then run again with --accept", out.Sender.Name, out.Sender.Fingerprint)
		case spec.OpenFileHaveIt:
			out.ArtifactID = out.Have.ArtifactID
			note = fmt.Sprintf("you already have it (version %d), so nothing was added; run again with --again to add another copy", out.Have.Version)
		}
		return report(map[string]any{"status": out.Status, "title": out.Title, "version": out.Version, "sender": out.Sender.Name,
			"fingerprint": out.Sender.Fingerprint, "artifact_id": out.ArtifactID, "note": note})
	})
}
