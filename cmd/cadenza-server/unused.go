package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"

	"github.com/mutex-solutions/cadenza/internal/app"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
)

// runUnusedFiles prints the stored files nothing uses. It reads only.
func runUnusedFiles(cfg app.Config, args []string) error {
	if len(args) != 0 {
		return fmt.Errorf("usage: cadenza-server unused-files")
	}
	if err := checkDatabase(cfg); err != nil {
		return err
	}
	rep, err := cfg.UnusedFiles(context.Background(), kernel.SystemClock{}.Now())
	if err != nil {
		return err
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(struct {
		files.LeftoverReport
		Note string `json:"note"`
	}{rep, "nothing was deleted; see cadenza-server unused-files --help for what the reasons mean"})
}
