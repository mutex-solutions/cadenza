//go:build !linux && !darwin

package cli

import "context"

func (a *App) handleKey(context.Context, keyArgs) error {
	return a.keyError("Keys for agents need Linux or macOS.")
}

func (a *App) keeperChild(context.Context, string) error {
	return a.keyError("Keys for agents need Linux or macOS.")
}
