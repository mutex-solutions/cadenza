package cli

import (
	"fmt"
	"io"
	"runtime"
	"slices"

	"github.com/mutex-solutions/cadenza/internal/cli/prepare"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// copyStatus is one installed copy as `setup --check` reports it.
type copyStatus struct {
	placement
	Project string `json:"project,omitempty"`
	Status  string `json:"status"`
	// Fix is the command that brings this copy up to date.
	Fix string `json:"fix,omitempty"`
}

// checkReport is what `setup --check` prints.
type checkReport struct {
	OK      bool         `json:"ok"`
	Version string       `json:"version"`
	Copies  []copyStatus `json:"copies"`
	// Fixes are the commands that fix every copy that is not ok.
	Fixes []string `json:"fixes,omitempty"`
	// Remove says how to stop installing a copy instead.
	Remove string `json:"remove,omitempty"`
}

// removeHint tells the owner how to drop a copy they do not want.
const removeHint = "to stop installing a copy: cadenza setup --remove --agent <agent> [--project]"

// checkGuides inspects every recorded copy, wherever the CLI runs. Nothing
// installed counts as missing.
func (a *App) checkGuides() (checkReport, error) {
	rep := checkReport{OK: true, Version: a.Version, Copies: []copyStatus{}}
	rec, err := a.loadRecord()
	if err != nil {
		return rep, err
	}
	if len(rec.Installs) == 0 {
		rep.add(copyStatus{placement: a.placements(agentPlain, "")[0], Status: statusMissing, Fix: "cadenza setup"})
	}
	for _, in := range rec.Installs {
		if in.Dir != "" && !exists(in.Dir) {
			rep.add(copyStatus{placement: placement{Agent: in.Agent}, Project: in.Dir, Status: statusGone,
				Fix: "cadenza setup (forgets projects that are gone)"})
			continue
		}
		ps, err := a.checkedPlacements(in)
		if err != nil {
			return rep, err
		}
		for _, p := range ps {
			status, err := inspect(p, a.Version)
			if err != nil {
				return rep, err
			}
			rep.add(copyStatus{placement: p, Project: in.Dir, Status: status, Fix: fixCommand(runtime.GOOS, in, p, status)})
		}
	}
	if !rep.OK {
		rep.Remove = removeHint
	}
	return rep, nil
}

func (rep *checkReport) add(c copyStatus) {
	rep.Copies = append(rep.Copies, c)
	if c.Status == statusOK {
		return
	}
	rep.OK = false
	if !slices.Contains(rep.Fixes, c.Fix) {
		rep.Fixes = append(rep.Fixes, c.Fix)
	}
}

// fixCommand is the command that rewrites in, or empty when it is ok.
func fixCommand(goos string, in install, p placement, status string) string {
	switch {
	case status == statusOK:
		return ""
	case status == statusForeign:
		path, ok := prepare.QuotePath(goos, p.Path)
		if !ok { // a shell there would read it as more than a path
			return fixCommand(goos, in, p, statusMissing) + " (first move the file that is in its place somewhere else: " + p.Path + ")"
		}
		return "move " + path + " away, then " + fixCommand(goos, in, p, statusMissing)
	case in.Agent == agentPlain:
		return "cadenza setup"
	case in.Dir != "":
		dir, ok := prepare.QuotePath(goos, in.Dir)
		if !ok { // a shell there would change the folder's name
			return "in the project's folder: cadenza setup --project --agent " + prepare.ShellQuote(in.Agent)
		}
		return "cd " + dir + " && cadenza setup --project --agent " + prepare.ShellQuote(in.Agent)
	}
	return "cadenza setup --agent " + prepare.ShellQuote(in.Agent)
}

// setupCheck prints the state of every installed copy and exits non-zero
// when one is stale or missing, with the commands that fix them.
func (a *App) setupCheck() error {
	rep, err := a.checkGuides()
	if err != nil {
		return err
	}
	if a.JSON {
		if err := a.print(rep); err != nil {
			return err
		}
	} else {
		rep.write(plainText{a.Stdout})
	}
	if !rep.OK {
		return &exitError{code: spec.ExitError}
	}
	return nil
}

// write is the report for a person: one line per copy that exists or should,
// leaving out old instruction blocks that are already gone.
func (rep checkReport) write(w io.Writer) {
	if rep.OK {
		fmt.Fprintf(w, "✓ The Cadenza guide is up to date (%s).\n", rep.Version)
	} else {
		fmt.Fprintf(w, "The Cadenza guide needs updating (%s).\n", rep.Version)
	}
	for _, c := range rep.Copies {
		if c.Form == formRetired && c.Status == statusOK {
			continue
		}
		what := c.Agent
		if c.Form == formRetired || c.Form == formPlugin {
			what += ", " + string(c.Form)
		}
		where := c.Path
		if c.Project != "" && where == "" {
			where = c.Project
		}
		fmt.Fprintf(w, "  %-12s %-22s %s\n", c.Status, what, oneLine(where))
	}
	for _, f := range rep.Fixes {
		fmt.Fprintf(w, "\nFix: %s\n", inside(f))
	}
	if rep.Remove != "" {
		fmt.Fprintf(w, "Or, %s\n", rep.Remove)
	}
}
