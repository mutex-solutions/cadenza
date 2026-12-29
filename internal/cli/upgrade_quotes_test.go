package cli

import (
	"strings"
	"testing"
)

// PowerShell ends a 'string' at a curly quote as at a straight one, so the
// command for Windows doubles each of them in the folder's name. This holds
// where no PowerShell is installed to run the command.
func TestTheWindowsCommandDoublesEveryQuoteInTheFolder(t *testing.T) {
	command, program := installOlder("windows", "C:\\it's Mai\u2019s \u2018own\u201a \u201btools", "0.2.0")
	want := "$env:CADENZA_INSTALL_DIR = 'C:\\it''s Mai\u2019\u2019s \u2018\u2018own\u201a\u201a \u201b\u201btools';"
	if !strings.Contains(command, want) || program != "cadenza.exe" {
		t.Errorf("%s: got %s\nwant it to hold %s", program, command, want)
	}
}
