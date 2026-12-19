package access

import (
	"fmt"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
)

// The emails' wording. Plain text: the code on a line of its own, easy to
// copy; at most one link, never a button; and what to do if it wasn't you.

// codeEmailText is a code email: what it is for, the code, where to enter
// it, the link when the request came from a browser, and who asked.
func codeEmailText(purpose, server, code, link string, c Client) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Your code to %s Cadenza at %s:\n\n    %s\n\n", purpose, server, code)
	b.WriteString("Enter it on the screen where you asked for it. It works once, for 10 minutes.\n\n")
	if link != "" {
		fmt.Fprintf(&b, "Or, on the computer where you asked, open this link in the same browser:\n\n%s\n\n", link)
	}
	b.WriteString("Never give this code to anyone. Cadenza will never ask you for it.\n\n")
	fmt.Fprintf(&b, "This was asked for from %s (%s). If it wasn't you, ignore this email: nothing changes.\n",
		accessdomain.DeviceName(c.UserAgent), c.IP)
	return b.String()
}

func signinCodeText(code, link, server string, c Client) string {
	return codeEmailText("sign in to", server, code, link, c)
}

func setupCodeText(code, link, server string, c Client) string {
	return codeEmailText("finish setting up", server, code, link, c)
}

func inviteLinkText(link, server string) string {
	return fmt.Sprintf("You were invited to Cadenza at %s.\n\n"+
		"Open this link in the same browser to make your account. It works once, for 10 minutes:\n\n%s\n\n"+
		"If you didn't ask for this, ignore this email: no account is made.\n",
		server, link)
}
