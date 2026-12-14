package main

import (
	"fmt"
	"regexp"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// contract is what the guide must cover: the spec's commands, global flags
// and common exit codes. Tests pass a changed contract to prove the check
// catches an added or removed command.
type contract struct {
	commands []spec.Command
	globals  []spec.Flag
	exits    []spec.ExitCode
}

// specContract is the contract as the spec defines it today.
func specContract() contract {
	return contract{commands: spec.Commands, globals: spec.GlobalFlags, exits: spec.CommonExits}
}

var (
	mentionedCommand = regexp.MustCompile(`cadenza ([a-z][a-z-]*)`)
	mentionedFlag    = regexp.MustCompile(`--([a-z][a-z-]*)`)
)

// coverageProblems lists every agent command, flag and exit code the guide
// does not mention, and every command or flag it mentions that the spec no
// longer has (R97). An empty list means the guide covers the contract.
func coverageProblems(guide string, c contract) []string {
	var problems []string
	commands, flags := map[string]bool{}, map[string]bool{}
	for _, f := range c.globals {
		flags[f.Name] = true
		problems = append(problems, missingFlag(guide, "global", f)...)
	}
	exits := append([]spec.ExitCode(nil), c.exits...)
	for _, cmd := range c.commands {
		commands[cmd.Name] = true
		for _, f := range cmd.CurrentFlags() {
			flags[f.Name] = true
		}
		if !cmd.Agent {
			continue
		}
		if !mentions(guide, "cadenza "+cmd.Name) {
			problems = append(problems, fmt.Sprintf("command %q is not in the guide", cmd.Name))
		}
		for _, f := range cmd.CurrentFlags() {
			problems = append(problems, missingFlag(guide, cmd.Name, f)...)
		}
		exits = append(exits, cmd.Exits...)
	}
	for _, e := range exits {
		if !mentions(guide, fmt.Sprintf("%d %s", e.Code, e.Meaning)) {
			problems = append(problems, fmt.Sprintf("exit code %d (%s) is not in the guide", e.Code, e.Meaning))
		}
	}
	return append(problems, unknownMentions(guide, commands, flags)...)
}

func missingFlag(guide, owner string, f spec.Flag) []string {
	if mentions(guide, "--"+f.Name) {
		return nil
	}
	return []string{fmt.Sprintf("flag --%s (%s) is not in the guide", f.Name, owner)}
}

// unknownMentions finds commands and flags the guide names that the spec
// does not define, such as a removed command.
func unknownMentions(guide string, commands, flags map[string]bool) []string {
	var problems []string
	for _, m := range mentionedCommand.FindAllStringSubmatch(guide, -1) {
		if !commands[m[1]] {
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
