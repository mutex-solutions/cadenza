// The owner's way back in, from the server's own computer.
package main

import (
	"context"
	"fmt"
	"io"

	"github.com/mutex-solutions/cadenza/internal/app"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
)

const ownerUsage = "usage: cadenza-server owner reset-password | remove-passkeys"

const ownerHelp = ownerUsage + `

reset-password sets the owner's password, read from standard input. It signs
out all the owner's devices and agents, unpairs computers, cancels recovery codes
and keeps passkeys.

remove-passkeys removes every passkey of the owner, for when they are lost,
signs the owner out on every browser and phone, and says how the owner signs in
now: with the password alone, or with a code sent by email. If the code is the only way left and Email code is off, it turns
Email code on for the whole server. If the owner would have no way in, it
removes nothing and says what to set up first.

Stop the server first, and run this on its computer with the same settings as
the server.
`

func runOwner(cfg app.Config, args []string, stdin io.Reader, out io.Writer) error {
	if len(args) == 1 {
		switch args[0] {
		case "reset-password":
			if err := resetPassword(cfg, args, stdin); err != nil {
				return err
			}
			fmt.Fprintln(out, "All owner devices and agents are signed out. To pair each computer again, run `cadenza login <server address>` on it.")
			fmt.Fprintln(out, "The owner's recovery codes no longer work. Passkeys still work.")
			fmt.Fprintln(out, "Check Settings → Account. If you don't recognize the email address, change it and verify your own address first.")
			fmt.Fprintln(out, "Remove any passkey you don't recognize. To remove all passkeys, stop the server and run `cadenza-server owner remove-passkeys`.")
			fmt.Fprintln(out, "Make new recovery codes in Settings → Account and save them somewhere safe.")
			return nil
		case "remove-passkeys":
			return removePasskeys(cfg, out)
		}
	}
	return fmt.Errorf("%s", ownerUsage)
}

func removePasskeys(cfg app.Config, out io.Writer) error {
	return withOwner(cfg, func(ctx context.Context, s *app.Server, _ kernel.OwnerID) error {
		done, err := s.RemoveOwnerPasskeys(ctx)
		if err != nil {
			return err
		}
		_, err = fmt.Fprint(out, passkeysRemovedText(done))
		return err
	})
}

// passkeysRemovedText says what was removed and how the owner signs in now.
func passkeysRemovedText(r access.OwnerPasskeysRemoved) string {
	var text string
	switch r.Removed {
	case 0:
		text = "The owner has no passkeys.\n"
	case 1:
		text = "Removed the owner's passkey.\n"
	default:
		text = fmt.Sprintf("Removed the owner's %d passkeys.\n", r.Removed)
	}
	if r.EmailCodeTurnedOn {
		text += "Turned Email code on for this server: it is the owner's only way in.\n"
	}
	if r.SignedOut {
		text += "Signed the owner out on every browser and phone.\n"
	}
	text += "Start the server, then "
	if r.BehindSSO {
		text += "press Owner sign-in on the sign-in page and "
	}
	if r.Password {
		text += "sign in with the owner's password. If it is lost too, run `cadenza-server owner reset-password` first.\n"
	} else {
		text += "sign in with the code emailed to " + r.Email + ".\n"
	}
	if r.CanAddPasskey {
		text += "Then add a new passkey in Settings → Account.\n"
	}
	return text
}
