package main

import (
	"strings"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// CLIReference renders docs/reference/cli.md from spec.Commands.
func CLIReference() string {
	var b strings.Builder
	b.WriteString("Every `cadenza` command, its flags and its exit codes. Most commands print readable text by default. " +
		"Use `--json` or `CADENZA_OUTPUT=json` to request JSON on stdout. In JSON mode, errors from recognized commands " +
		"go to stderr as JSON with `error` and `kind`, plus `fix` when a fix is known. " +
		"Unknown commands still print a text error on stderr and usage on stdout.\n\n")
	b.WriteString("Agents learn the same commands from the [agent guide](agent-guide.md). " +
		"Environment variables are in [Configuration](configuration.md#agent-cli).\n\n")
	b.WriteString("## Global flags\n\nThese work with every command that talks to the server.\n\n")
	b.WriteString(table([]string{"Flag", "Takes a value"}, flagRows(spec.GlobalFlags)))
	b.WriteString("\n## Exit codes every command uses\n\n")
	b.WriteString(table([]string{"Code", "Meaning"}, exitRows(spec.CommonExits)))
	b.WriteString("\n## Agent commands\n\nAgents run these; the agent guide covers each one.\n")
	for _, c := range spec.Commands {
		if c.Agent {
			b.WriteString(commandSection(c))
		}
	}
	b.WriteString("\n## Commands you run\n\nYou run these to pair a CLI, install the guide and keep the CLI current.\n")
	for _, c := range spec.Commands {
		if !c.Agent {
			b.WriteString(commandSection(c))
		}
	}
	return page("CLI", "Every cadenza command, flag and exit code, generated from the spec.", b.String())
}

// commandSection is one command: usage, summary, example, flags and exits.
func commandSection(c spec.Command) string {
	var b strings.Builder
	b.WriteString("\n### " + c.Name + "\n\n```sh\ncadenza " + c.Usage + "\n```\n\n" + c.Summary() + "\n")
	if c.Example != "" {
		b.WriteString("\nExample:\n\n```sh\ncadenza " + c.Example + "\n```\n")
	}
	if fl := c.CurrentFlags(); len(fl) > 0 {
		b.WriteString("\n" + table([]string{"Flag", "Takes a value"}, flagRows(fl)))
	}
	if renamed := renamedFlags(c); renamed != "" {
		b.WriteString("\n" + renamed + "\n")
	}
	if len(c.Exits) > 0 {
		b.WriteString("\nExit codes of its own:\n\n" + table([]string{"Code", "Meaning"}, exitRows(c.Exits)))
	}
	return b.String()
}

func flagRows(fl []spec.Flag) [][]string {
	rows := make([][]string, len(fl))
	for i, f := range fl {
		takes := "no"
		if f.Value {
			takes = "yes"
		}
		rows[i] = []string{code("--" + f.Name), takes}
	}
	return rows
}

// renamedFlags names the old flags a command still accepts for one release.
func renamedFlags(c spec.Command) string {
	var parts []string
	for _, f := range c.Flags {
		if f.RenamedTo != "" {
			to := f.RenamedTo
			if !strings.Contains(to, " ") {
				to = code("--" + to)
			}
			parts = append(parts, code("--"+f.Name)+" still works for now; use "+to+".")
		}
	}
	return strings.Join(parts, " ")
}
