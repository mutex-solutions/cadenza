package main

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/mcptools"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// contract is what the guide must cover: the spec's commands, global flags,
// common exit codes and the MCP tools. Tests pass a changed contract to prove
// the check catches an added or removed command.
type contract struct {
	commands []spec.Command
	globals  []spec.Flag
	exits    []spec.ExitCode
	tools    []string
}

// specContract is the contract as the spec and the MCP tools define it today.
func specContract() contract {
	return contract{commands: spec.Commands, globals: spec.GlobalFlags, exits: spec.CommonExits, tools: mcptools.ToolNames(true)}
}

var (
	mentionedCommand = regexp.MustCompile(`cadenza ([a-z][a-z-]*)`)
	// Not a CSS variable, as in var(--cz-text).
	mentionedFlag = regexp.MustCompile(`(?:^|[^(])--([a-z][a-z-]*)`)
)

// coverageProblems lists every agent command, flag, exit code and MCP tool
// the guide does not mention, and every command or flag it mentions that the
// spec no longer has. An empty list means the guide covers the contract.
func coverageProblems(guide string, c contract) []string {
	var problems []string
	commands, flags := map[string]bool{}, map[string]bool{}
	for _, f := range c.globals {
		flags[f.Name] = true
		if !mentions(guide, "--"+f.Name) {
			problems = append(problems, fmt.Sprintf("global flag --%s is not in the guide", f.Name))
		}
	}
	exits := append([]spec.ExitCode(nil), c.exits...)
	for _, cmd := range c.commands {
		commands[cmd.Name] = true
		for _, f := range cmd.CurrentFlags() {
			flags[f.Name] = true
		}
		if cmd.Agent {
			problems = append(problems, commandProblems(guide, cmd)...)
			exits = append(exits, cmd.Exits...)
		}
	}
	for _, e := range exits {
		if !mentions(guide, fmt.Sprintf("%d %s", e.Code, e.Meaning)) {
			problems = append(problems, fmt.Sprintf("exit code %d (%s) is not in the guide", e.Code, e.Meaning))
		}
	}
	problems = append(problems, toolProblems(guide, c.tools)...)
	return append(problems, unknownMentions(guide, commands, flags)...)
}

// commandProblems checks the command has its own row in the guide's command
// list, and that the row names each of its flags.
func commandProblems(guide string, cmd spec.Command) []string {
	row, ok := commandRowIn(guide, cmd.Name)
	if !ok {
		return []string{fmt.Sprintf("command %q has no row in the guide", cmd.Name)}
	}
	var problems []string
	for _, f := range cmd.CurrentFlags() {
		if !mentions(row, "--"+f.Name) {
			problems = append(problems, fmt.Sprintf("flag --%s is not in the guide's row for %s", f.Name, cmd.Name))
		}
	}
	return problems
}

// commandRowIn finds the list item that starts with `cadenza <name>` and
// runs to the next item or blank line.
func commandRowIn(guide, name string) (string, bool) {
	for _, start := range []string{"- `cadenza " + name + " ", "- `cadenza " + name + "`"} {
		if i := strings.Index(guide, start); i >= 0 {
			row := guide[i+len(start):]
			if j := strings.Index(row, "\n- "); j >= 0 {
				row = row[:j]
			}
			if j := strings.Index(row, "\n\n"); j >= 0 {
				row = row[:j]
			}
			return row, true
		}
	}
	return "", false
}

// toolProblems checks the MCP section names every tool.
func toolProblems(guide string, tools []string) []string {
	_, section, _ := strings.Cut(guide, guideMCPHeading)
	if j := strings.Index(section, "\n## "); j >= 0 {
		section = section[:j]
	}
	var problems []string
	for _, t := range tools {
		if !strings.Contains(section, "`"+t+"`") {
			problems = append(problems, fmt.Sprintf("MCP tool %q is not in the guide's %q section", t, guideMCPHeading))
		}
	}
	return problems
}

// unknownMentions finds commands and flags the guide names that the spec
// does not define, such as a removed command.
func unknownMentions(guide string, commands, flags map[string]bool) []string {
	var problems []string
	for _, m := range mentionedCommand.FindAllStringSubmatch(guide, -1) {
		if !commands[m[1]] && m[1] != "key" { // a command only where the server has it on
			problems = append(problems, fmt.Sprintf("the guide names `cadenza %s`, which the spec does not define", m[1]))
		}
	}
	for _, m := range mentionedFlag.FindAllStringSubmatch(guide, -1) {
		if !flags[m[1]] {
			problems = append(problems, fmt.Sprintf("the guide names --%s, which the spec does not define", m[1]))
		}
	}
	return problems
}

// mentions reports whether text contains phrase as whole words: "cadenza
// template" is not mentioned by "cadenza templates".
func mentions(text, phrase string) bool {
	return regexp.MustCompile(regexp.QuoteMeta(phrase) + `($|[^a-z-])`).MatchString(text)
}
