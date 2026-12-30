//go:build !linux && !darwin

package launch

// EnterArg and Enter do nothing here: the helper runs on Linux and macOS only.
const EnterArg = "--enter"

// Enter returns at once.
func Enter() {}
