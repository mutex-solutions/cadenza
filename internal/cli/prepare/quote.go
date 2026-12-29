package prepare

import "strings"

// ShellQuote quotes s for a POSIX shell when it has special characters.
func ShellQuote(s string) string {
	if s != "" && strings.Trim(s, plainChars+"=,@%") == "" {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// plainChars mean themselves in every shell.
const plainChars = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-_./+:"

// QuotePath is path as one word of a command for the shells of the system
// goos. On Windows that is PowerShell and cmd, which only agree on double
// quotes. ok is false for a path one of them would still change inside those:
// then show no command with it.
func QuotePath(goos, path string) (word string, ok bool) {
	if goos != "windows" {
		return ShellQuote(path), true
	}
	if path != "" && strings.Trim(path, plainChars) == "" {
		return path, true
	}
	// PowerShell also ends a string at a curly double quote.
	changed := strings.ContainsAny(path, "$`%!\"\u201c\u201d\u201e") ||
		strings.IndexFunc(path, func(r rune) bool { return r < ' ' || r == 0x7f }) >= 0
	return `"` + path + `"`, !changed
}
