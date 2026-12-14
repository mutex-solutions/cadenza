package cli

import (
	"context"
	"slices"

	"github.com/mutex-solutions/cadenza/internal/guide"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// hermesNote tells the owner how to add Cadenza to Hermes, which setup
// cannot do for them.
const hermesNote = "add the guide to Hermes' instructions and pass --session (Hermes has no session id variable)"

// cmdSetup installs the guide for each agent in the form it expects (R98):
// a skill for Claude Code and Codex, a marked block in GEMINI.md for Gemini
// CLI, and the plain file for everything else. It also refreshes every copy
// installed before, so it is the fix for whatever --check reports.
func cmdSetup(_ context.Context, a *App, args []string) error {
	f, err := parseCommandFlags("setup", args)
	if err != nil {
		return err
	}
	if f.bool("print") {
		_, err := a.Stdout.Write([]byte(guide.Markdown))
		return err
	}
	if f.bool("check") {
		return a.setupCheck()
	}
	agents, err := a.setupTargets(orDefault(f.str("agent"), "all"))
	if err != nil {
		return err
	}
	dir := ""
	if f.bool("project") {
		dir = a.Cwd
	}
	rec, err := a.loadRecord()
	if err != nil {
		return err
	}
	rec.Installs = appendNew(rec.Installs, install{Agent: agentPlain})
	for _, agent := range agents {
		rec.Installs = appendNew(rec.Installs, install{Agent: agent, Dir: dir})
	}
	changed, err := a.installAll(rec.Installs)
	if err != nil {
		return err
	}
	rec.Version = a.Version
	if err := a.saveRecord(rec); err != nil {
		return err
	}
	return a.print(setupOutput(a, agents, dir, changed))
}

func appendNew(list []install, in install) []install {
	if slices.Contains(list, in) {
		return list
	}
	return append(list, in)
}

// setupTargets turns --agent into the agents to install for.
func (a *App) setupTargets(which string) ([]string, error) {
	if which == "all" {
		return setupAgents, nil
	}
	if slices.Contains(setupAgents, which) {
		return []string{which}, nil
	}
	return nil, kernel.Invalid("unknown agent %q", which).
		WithFix("use claude-code, codex, gemini or all; for other agents add %s to their instructions", a.guidePath())
}

// setupOutput says where the guide went for the agents asked for.
func setupOutput(a *App, agents []string, dir string, changed int) map[string]any {
	installed := map[string]string{}
	for _, agent := range agents {
		installed[agent] = a.placements(agent, dir)[0].Path
	}
	return map[string]any{"guide": a.guidePath(), "installed": installed, "version": a.Version,
		"changed_files": changed, "hermes": hermesNote}
}

// setupCheck prints the state of every installed copy and exits non-zero
// when one is stale or missing, with the command that fixes it.
func (a *App) setupCheck() error {
	rep, err := a.checkGuides()
	if err != nil {
		return err
	}
	if err := a.print(rep); err != nil {
		return err
	}
	if !rep.OK {
		return &exitError{code: spec.ExitError}
	}
	return nil
}
