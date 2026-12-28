//go:build keyhelpertrial

package cli

import (
	"os"
	"path/filepath"
)

// A program built with this tag looks for the key helper in the folder that
// stands for the computer (cmd/cadenza-keyhelper, system_trial.go), so that
// tests can run both without root. None that is shipped has it.
func init() {
	keySocketPath = filepath.Join(os.Getenv("CADENZA_KEYHELPER_TRIAL"), "control.sock")
}
