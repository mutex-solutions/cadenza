package cli

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"

	"github.com/mutex-solutions/cadenza/internal/guide"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// hermesNote tells the owner how to add Cadenza to Hermes, which setup
// cannot do for them.
const hermesNote = "add the guide to Hermes' instructions and pass --session (Hermes has no session id variable)"

// cmdSetup installs the guide for each agent in the form it expects:
// a skill for the agents in setupAgents, replacing the block older versions
// put in their instruction files, and the plain file for every other agent. --check reports stale copies, --remove uninstalls.
func cmdSetup(_ context.Context, a *App, args []string) error {
	f, err := parseCommandFlags("setup", args)
	if err != nil {
		return err
	}
	if len(f.pos) > 0 {
		return kernel.Invalid("setup takes no arguments, got %q", f.pos[0]).WithFix("name an agent with --agent; see `cadenza help setup`")
	}
	if n := countTrue(f.bool("print"), f.bool("check"), f.bool("remove")); n > 1 {
		return kernel.Invalid("--print, --check and --remove each do something else").WithFix("pass one of them")
	}
	which := orDefault(f.str("agent"), "all")
	agents, err := a.setupTargets(which)
	if err != nil {
		return err
	}
	dir := ""
	if f.bool("project") {
		dir = a.Cwd
	}
	switch {
	case f.bool("print"):
		_, err := a.Stdout.Write([]byte(guide.Body()))
		return err
	case f.bool("check"):
		return a.setupCheck()
	}
	hook, err := a.setupPlanHook(f, agents, dir)
	if err != nil {
		return err
	}
	if f.bool("remove") {
		return a.setupRemove(agents, dir, hook)
	}
	if which == agentOpencode && !a.usesOpencode(dir) {
		hook = map[string]any{"opencode_plugin": "not installed, because OpenCode is not set up here: start it once, then run this again"}
	}
	return a.setupInstall(agents, dir, hook)
}

// setupPlanHook adds Claude Code's plan-check hook when --plan-check asks,
// and takes it out with the guide on --remove; it reports where.
func (a *App) setupPlanHook(f *flags, agents []string, dir string) (map[string]any, error) {
	if f.bool("plan-check") || (f.bool("remove") && slices.Contains(agents, agentClaude)) {
		if err := checkProjectFile(dir, a.claudeSettings(dir)); err != nil {
			return nil, err
		}
	}
	if !f.bool("plan-check") {
		if !f.bool("remove") || !slices.Contains(agents, agentClaude) || !hasPlanHook(a.claudeSettings(dir)) {
			return nil, nil
		}
	} else if !slices.Contains(agents, agentClaude) {
		return nil, kernel.Invalid("the plan-check hook is for Claude Code").WithFix("pass --agent claude-code, or leave out --agent")
	}
	path := a.claudeSettings(dir)
	changed, err := setPlanHook(path, !f.bool("remove"))
	if err != nil {
		return nil, kernel.Invalid("%v", err).WithFix("fix %s, then run setup again", path)
	}
	return map[string]any{"plan_check": path, "plan_check_changed": changed}, nil
}

func countTrue(bs ...bool) int {
	n := 0
	for _, b := range bs {
		if b {
			n++
		}
	}
	return n
}

// setupInstall writes every copy for the agents asked for, recreating
// deleted ones, and refreshes the other recorded copies that are due. Extra
// is added to what it prints.
func (a *App) setupInstall(agents []string, dir string, extra map[string]any) error {
	rec, err := a.loadRecord()
	if err != nil {
		return err
	}
	rec.forgetGone()
	asked := []install{{Agent: agentPlain}}
	for _, agent := range agents {
		asked = append(asked, install{Agent: agent, Dir: dir})
	}
	changed := 0
	var problems []string
	for _, in := range asked {
		ps, err := a.checkedPlacements(in)
		if err != nil {
			return err
		}
		for _, p := range ps {
			ok, err := place(p, a.Version)
			if errors.Is(err, errNotOurs) {
				problems = append(problems, failureLine(p.Path, err))
				continue
			}
			if err != nil {
				return kernel.Invalid("%s", failureLine(p.Path, err))
			}
			if ok {
				changed++
			}
		}
		rec.add(in)
		rec.setVersion(in, a.Version)
	}
	res := a.refreshRecorded(&rec, asked)
	if err := a.saveRecord(rec); err != nil {
		return err
	}
	installed := map[string]string{}
	for _, agent := range agents {
		installed[agent] = a.placements(agent, dir)[0].Path
	}
	out := map[string]any{"guide": a.guidePath(), "installed": installed, "version": a.Version,
		"changed_files": changed + res.changed, "hermes": hermesNote,
		"next": "start a new agent session, then ask it to post something to Cadenza"}
	if problems = append(problems, res.failures...); len(problems) > 0 {
		out["problems"] = problems
	}
	if slices.Contains(agents, agentOpencode) && a.usesOpencode(dir) {
		out["opencode_plugin"] = a.opencodePluginPath(dir)
		out["next"] = "start a new agent session (quit OpenCode and start it again; the first start takes a minute or two while it gets its plugin package), then ask it to post something to Cadenza"
	}
	maps.Copy(out, extra)
	return a.print(out)
}

// setupTargets turns --agent into the agents to act on.
func (a *App) setupTargets(which string) ([]string, error) {
	if which == "all" {
		return setupAgents, nil
	}
	if slices.Contains(setupAgents, which) {
		return []string{which}, nil
	}
	fix := "use claude-code, codex, gemini, opencode, dsh or all"
	if p := a.guidePath(); p != "" {
		fix += "; for other agents add " + p + " to their instructions"
	}
	return nil, kernel.Invalid("unknown agent %q", which).WithFix("%s", fix)
}

// setupRemove forgets the installs for agents in dir (global when empty)
// and deletes their copies, keeping files another install still uses. With
// no agent left, the plain guide goes too. Extra is added to what it prints.
func (a *App) setupRemove(agents []string, dir string, extra map[string]any) error {
	rec, err := a.loadRecord()
	if err != nil {
		return err
	}
	var gone, kept []install
	for _, in := range rec.Installs {
		if in.Dir == dir && slices.Contains(agents, in.Agent) {
			gone = append(gone, in)
		} else {
			kept = append(kept, in)
		}
	}
	if len(kept) == 1 && kept[0].Agent == agentPlain {
		gone, kept = append(gone, kept[0]), nil
	}
	inUse := map[string]bool{}
	for _, in := range kept {
		for _, p := range a.placements(in.Agent, in.Dir) {
			inUse[p.Path] = true
		}
	}
	removed := []string{}
	for _, in := range gone {
		ps, err := a.checkedPlacements(in)
		if err != nil {
			return err
		}
		for _, p := range ps {
			did, err := removeCopy(p, inUse[p.Path])
			if err != nil {
				return err
			}
			if did {
				removed = append(removed, p.Path)
			}
		}
	}
	rec.Installs = kept
	if err := a.saveRecord(rec); err != nil {
		return err
	}
	out := map[string]any{"removed": removed, "installs_left": len(kept)}
	maps.Copy(out, extra)
	return a.print(out)
}

// removeCopy deletes the copy at p, or the old block in its file, unless
// another install still uses it. An emptied skill folder goes too.
func removeCopy(p placement, inUse bool) (bool, error) {
	if p.Form == formRetired {
		return removeBlock(p.Path)
	}
	if inUse {
		return false, nil
	}
	if p.Form == formPlugin {
		return removePlugin(p.Path)
	}
	if err := os.Remove(p.Path); err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, fmt.Errorf("removing %s: %w", p.Path, err)
	}
	if p.Form == formSkill {
		if entries, err := os.ReadDir(filepath.Dir(p.Path)); err == nil && len(entries) == 0 {
			return true, os.Remove(filepath.Dir(p.Path))
		}
	}
	return true, nil
}
