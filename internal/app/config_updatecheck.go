package app

import (
	"strings"

	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// loadUpdateCheck reads the settings of the daily update check
// (docs/update-check.md). A mode it does not know is off, never an error or a
// guess, and so is a DO_NOT_TRACK that is set. The install method takes one
// value, so nobody's own words are ever sent.
func loadUpdateCheck(get func(string) string) (mode, method string) {
	if get("CADENZA_INSTALL_METHOD") == "compose" {
		method = "compose"
	}
	mode = strings.ToLower(get("CADENZA_UPDATE_CHECK"))
	if mode != account.UpdateCheckOn && mode != account.UpdateCheckLog {
		mode = account.UpdateCheckOff
	}
	switch strings.ToLower(get("DO_NOT_TRACK")) {
	case "", "0", "false":
		return mode, method
	}
	return account.UpdateCheckOff, method
}
