package cli

import (
	"slices"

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
		for _, p := range a.placements(in.Agent, in.Dir) {
			status, err := inspect(p, a.Version)
			if err != nil {
				return rep, err
			}
			rep.add(copyStatus{placement: p, Project: in.Dir, Status: status, Fix: fixCommand(in, status)})
		}
	}
	if !rep.OK {
		rep.Remove = removeHint
	}
	return rep, nil
}

// add appends c and collects its fix.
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
func fixCommand(in install, status string) string {
	switch {
	case status == statusOK:
		return ""
	case in.Agent == agentPlain:
		return "cadenza setup"
	case in.Dir != "":
		return "cd " + in.Dir + " && cadenza setup --project --agent " + in.Agent
	}
	return "cadenza setup --agent " + in.Agent
}

// setupCheck prints the state of every installed copy and exits non-zero
// when one is stale or missing, with the commands that fix them.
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
