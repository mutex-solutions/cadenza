//go:build linux || darwin

package cli

import (
	"fmt"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/cli/keylocal/launch"
)

// What the agent hears of a word with which it can't be told what starts. Each
// says something that works.
const (
	unsureStart   = "no key: unclear. With %s cadenza can't tell which program starts, or in which folder. Your human was not asked. Go to the folder first and name the program by its whole path. This works: env NAME=VALUE PROGRAM [ARG...]."
	unknownOption = "no key: unclear. With %s after %s cadenza can't tell which file runs: that has to be a script that is there, with no options before it but a few such as sh -eu or python3 -u. Your human was not asked. Leave it out, or put the command into a script of its own and start that."
	loadedByName  = "no key: unclear. env can't set %[1]s here: that variable can decide what a program loads or starts. Your human was not asked. Set it in a script of its own, with export %[1]s=VALUE, and start that: sh SCRIPT."
	namedLike     = "no key: unclear. %[2]s may have a command of its own called %[1]s, so cadenza can't tell whether the file runs. Your human was not asked. For the file write ./%[1]s. For the command, put it into a script of its own and start that: sh SCRIPT."
	notGiven      = "no key: unclear. No key is given to %s, which may run another file than the one it is given. Your human was not asked. Put the command into a script of its own and start that: sh SCRIPT."
	behindCode    = "no key: unclear. %s can't stand where it does: %s may take it for an option or a command of its own, and run something else. Your human was not asked. Put the command into a script of its own and start that: sh SCRIPT."
	oddPath       = "no key: unclear. node may run another file than %s: a link stands before a \"..\" in this path or in a link on its way, or it, or where a link leads, ends with a blank or a control character or isn't UTF-8. Your human was not asked. Name the script by a plain path."
	bySystem      = "no key: unclear. %s is, or leads to, a file of the system's in /proc, /sys or /dev, which may say something else at each look. Your human was not asked. Give a file of your own instead."
	codeImports   = "no key: unclear. With %s after %s a module that the code needs may come from the folder or the home. Your human was not asked. Write -Ic instead, as in python3 -Ic CODE. For a package of pip --user, which -I hides, put it into a script of its own and start that: sh SCRIPT."
	fromFolder    = "no key: unclear. With %s after %s the module may come from the folder or the home. Your human was not asked. Write -Im instead, as in python3 -Im NAME. For a package of pip --user, which -I hides, put it into a script of its own and start that: sh SCRIPT."
)

func unsureWord(reply keyReply) string {
	switch reply.Why {
	case launch.SetsLoaded:
		name, _, _ := strings.Cut(reply.Script, "=")
		return fmt.Sprintf(loadedByName, name)
	case launch.NamedLike:
		return fmt.Sprintf(namedLike, reply.Script, reply.By)
	case launch.NotGiven:
		return fmt.Sprintf(notGiven, reply.By)
	case launch.BehindCode:
		return fmt.Sprintf(behindCode, reply.Script, reply.By)
	case launch.BySystem:
		return fmt.Sprintf(bySystem, reply.Script)
	case launch.OddPath:
		return fmt.Sprintf(oddPath, reply.Script)
	case launch.CodeImports:
		return fmt.Sprintf(codeImports, reply.Script, reply.By)
	case launch.FromFolder:
		return fmt.Sprintf(fromFolder, reply.Script, reply.By)
	}
	if reply.By != "" {
		return fmt.Sprintf(unknownOption, reply.Script, reply.By)
	}
	return fmt.Sprintf(unsureStart, reply.Script)
}
