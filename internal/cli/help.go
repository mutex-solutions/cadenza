package cli

import (
	"fmt"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/template"
)

// helpCommand handles a help request before any command runs: general help,
// `help <command>` and `--help`/`-h` on any command. done is false when args
// is not a help request.
func (a *App) helpCommand(args []string) (code int, done bool) {
	if args[0] == "help" {
		args = append([]string{"help"}, globalsLast(args[1:])...)
	}
	if args[0] == "help" || args[0] == "--help" || args[0] == "-h" {
		if args[0] == "help" && len(args) > 1 && args[1] != "-h" && args[1] != "--help" {
			if args[1] == "help" {
				a.commandHelp(command{Command: spec.Command{Name: "help", Usage: "help [command]",
					Help: "Show help for cadenza or one of its commands.", Example: "help share"}})
				return 0, true
			}
			cmd, ok := commands()[args[1]]
			if !ok {
				a.unknownCommand(args[1], args)
				return spec.ExitError, true
			}
			a.commandHelp(cmd)
			return 0, true
		}
		a.usage()
		return 0, true
	}
	cmd, ok := commands()[args[0]]
	if !ok {
		a.unknownCommand(args[0], args)
		return spec.ExitError, true
	}
	if helpRequested(cmd.Command, args[1:]) {
		a.commandHelp(cmd)
		return 0, true
	}
	return 0, false
}

// unknownCommand refuses name, the command in args, as every other error is
// told: the whole help would cost an agent more than the mistake.
func (a *App) unknownCommand(name string, args []string) {
	_, asked := takeJSONFlag(args)
	a.JSON = a.JSON || asked || a.wantsJSON(name)
	if strings.HasPrefix(name, "-") {
		a.fail(kernel.Invalid("%s is no flag that may come before the command", name).WithFix("only the flags every command takes may, such as --json; write the others after it: `cadenza post --title \"…\"`; `cadenza help` lists the commands"))
		return
	}
	fix := "`cadenza help` lists all commands"
	var names []string
	for _, c := range spec.Commands {
		names = append(names, c.Name)
	}
	if near := kernel.Nearest(name, names); near != "" {
		fix = "did you mean `cadenza " + near + "`? " + fix
	}
	a.fail(kernel.Invalid("unknown command %q", name).WithFix("%s", fix))
}

// helpRequested reports whether args asks for help with -h or --help as a
// flag before any positional argument. It skips the values of value-taking
// flags so a title or text that happens to be "-h" is not help.
func helpRequested(c spec.Command, args []string) bool {
	valued := map[string]bool{}
	for _, f := range spec.GlobalFlags {
		if f.Value {
			valued[f.Name] = true
		}
	}
	for _, f := range c.Flags {
		if f.Value {
			valued[f.Name] = true
		}
	}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" || !strings.HasPrefix(arg, "-") || arg == "-" {
			return false
		}
		if arg == "-h" || arg == "--help" {
			return true
		}
		name := strings.TrimLeft(arg, "-")
		if valued[name] {
			i++ // skip the flag's value
		}
	}
	return false
}

// moreHelp is what a command's help says beyond its one line.
var moreHelp = map[string]string{
	"post": "Pages: for long work, lay out pages with no template. Save this as pages.json and run\n" +
		"  cadenza post --title \"Review\" --data @pages.json\n\n" + template.LayoutExample + "\n\n" +
		"Each page has an id, a title and 1 to 30 blocks; optionally a group, a heading the list of pages shows.\n" +
		"A block has block and value (the blocks and shapes of `cadenza templates <name>`), and optionally\n" +
		"name, label and folded (only the label shows until it is opened; needs a label).\n" +
		"Markdown links go to a page or to a named block on it: [plan](#plan), [risks](#plan/risks).\n" +
		"A link to nothing is refused. Files work as in templates: {\"file\": \"<path>\"}.\n" +
		"At most 64 pages, 96 blocks and 20 files in all; 256 KB of data.",
	"draw": "ID and VERSION are what `cadenza open` shows, with the id of each shape. changes.json holds one or more of\n" +
		"add, set and remove:\n\n" + spec.DrawExample + "\n\n" +
		"add: each shape has its own id and a type: " + spec.DrawTypes + ".\n" +
		"An arrow has from and to, the ids of two shapes; it follows them when they move.\n" +
		"text on a rectangle, ellipse or diamond is its label. Without them, the place is 0,0 and the size 160×80.\n" +
		"set: the id of a shape and the fields that change. remove: ids.\n" +
		"Other fields have Excalidraw's names, such as strokeColor and backgroundColor.\n" +
		"No answer? Run the same command again: it makes one version.",
}

// commandHelp prints one command's usage, flags, examples and exit codes.
func (a *App) commandHelp(c command) {
	if summary := strings.TrimSpace(c.Summary()); summary != "" {
		fmt.Fprintf(a.Stdout, "cadenza %s: %s\n\n", c.Name, summary)
	} else {
		fmt.Fprintf(a.Stdout, "cadenza %s\n\n", c.Name)
	}
	fmt.Fprintf(a.Stdout, "Usage:\n  cadenza %s\n", c.Usage)
	if c.Example != "" {
		fmt.Fprintf(a.Stdout, "\nExample:\n  cadenza %s\n", c.Example)
	}
	if more := moreHelp[c.Name]; more != "" {
		fmt.Fprintf(a.Stdout, "\n%s\n", more)
	}
	fmt.Fprintln(a.Stdout, "\nFlags:")
	flags := c.CurrentFlags()
	if len(flags) == 0 {
		fmt.Fprintln(a.Stdout, "  (none)")
	}
	for _, f := range flags {
		a.printFlag(c.Name, f)
	}
	fmt.Fprintln(a.Stdout, "\nGlobal flags (before or after the command):")
	for _, f := range spec.GlobalFlags {
		a.printFlag(c.Name, f)
	}
	if notes := commandNotes[c.Name]; len(notes) > 0 {
		fmt.Fprintln(a.Stdout, "\nNotes:")
		for _, n := range notes {
			fmt.Fprintf(a.Stdout, "  %s\n", n)
		}
	}
	fmt.Fprintln(a.Stdout, "\nExit codes:")
	for _, e := range commandExits(c.Command) {
		fmt.Fprintf(a.Stdout, "  %d  %s\n", e.Code, e.Meaning)
	}
}

// flagHelp says what the flags a person types do; agents read the guide.
var flagHelp = map[string]string{
	"name":       "the name this computer shows under Settings → Devices (default: its hostname)",
	"no-browser": "print the approval link instead of opening it",
	"session":    "the agent session to act for, if your agent's environment sets none; always pass --agent-name with it, the same each time",
	"agent-name": "the agent's name, shown with what it posts; it is part of the session: the same --session under another name is another session",
	"server":     "use this paired server instead of the default one",
	"json":       "print one line of JSON instead of text; errors are JSON on stderr",
	"help":       "show this help",
	"why":        "why you ask: what the answer decides (a question needs --why, --if-yes and --if-no, or --about)",
	"if-yes":     "what happens if your human says yes",
	"if-no":      "what happens if your human says no",
	"about":      "the id of the post the question is about (p_…, from post), instead of --why, --if-yes and --if-no",
	"choice":     "one answer your human can pick; repeat for each",
	"ask":        "questions sent with the post, as JSON or @file: '" + askExample + "'. Each may also have " + askOptional + `. Or put the list in --data under "$questions". Ask at the page or block it's about. Set its place with "at": "part", "2:part" (part of the second file or template), "file:2", "page", or "page/block" when the post has pages; without it the question shows at the top`,
	"at":         "Ask at the page or block it's about: part, 2:part, file:2, page, or page/block on pages (needs --about)",
	"recommend":  "the choice you recommend; it is marked, never picked for your human",
	"reason":     "one line on why you recommend it",
	"proposal":   "what you propose, in Markdown; your human approves, changes or rejects it",
}

func (a *App) printFlag(command string, f spec.Flag) {
	name := "--" + f.Name
	if f.Value {
		name += " VALUE"
	}
	if h := flagText(command, f.Name); h != "" {
		fmt.Fprintf(a.Stdout, "  %-20s %s\n", name, h)
		return
	}
	fmt.Fprintf(a.Stdout, "  %s\n", name)
}

// commandExits is the command's own exit codes plus the common ones, with
// the command's meaning winning for a code it lists as well.
func commandExits(c spec.Command) []spec.ExitCode {
	seen := map[int]bool{}
	var out []spec.ExitCode
	for _, e := range c.Exits {
		if !seen[e.Code] {
			seen[e.Code] = true
			out = append(out, e)
		}
	}
	for _, e := range spec.CommonExits {
		if !seen[e.Code] {
			seen[e.Code] = true
			out = append(out, e)
		}
	}
	return out
}
