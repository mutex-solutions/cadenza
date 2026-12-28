package cli

import (
	"errors"
	"fmt"
	"io/fs"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// refreshGuides brings installed copies up to this CLI's version on the
// first run after an upgrade and says so in one line. It respects what the
// user did: a copy they deleted is not recreated, and project copies are
// refreshed only when the CLI runs inside that project. Each failure is
// reported once, with its fix; the command the agent ran still runs.
func (a *App) refreshGuides() {
	if _, err := a.configDir(); err != nil {
		return // no config directory: nothing could have been installed
	}
	rec, err := a.loadRecord()
	if err != nil {
		fmt.Fprintf(a.errText(), "cadenza: could not read which agent guides are installed: %v\n", err)
		return
	}
	res := a.refreshRecorded(&rec, nil)
	if !res.due {
		return
	}
	// The attempt is recorded even when a copy failed, so the failure is
	// reported once per upgrade, not on every command.
	if err := a.saveRecord(rec); err != nil {
		p, _ := a.recordPath()
		res.failures = append(res.failures, failureLine(p, err))
	}
	if res.changed > 0 {
		fmt.Fprintf(a.errText(), "cadenza: updated the installed agent guide to %s (%d files); see `cadenza setup --check`\n",
			a.Version, res.changed)
	}
	for _, f := range res.failures {
		fmt.Fprintln(a.errText(), "cadenza: "+f)
	}
}

// refreshResult is what refreshing the recorded installs did.
type refreshResult struct {
	due      bool // an install was older than this CLI and could be refreshed here
	changed  int
	failures []string
}

// refreshRecorded refreshes every recorded install that is due, except the
// ones in skip (which setup writes in full), and records the attempt.
func (a *App) refreshRecorded(rec *installRecord, skip []install) refreshResult {
	var res refreshResult
	for _, in := range rec.Installs {
		if !a.refreshDue(in) || containsInstall(skip, in) {
			continue
		}
		res.due = true
		n, failures := a.refreshInstall(in)
		res.changed += n
		res.failures = append(res.failures, failures...)
		rec.setVersion(in, a.Version)
	}
	return res
}

// refreshDue reports whether in is older than this CLI (never on a
// downgrade) and, for a project, whether the CLI runs inside it.
func (a *App) refreshDue(in install) bool {
	if !spec.VersionOlder(in.Version, a.Version) {
		return false
	}
	return in.Dir == "" || (exists(in.Dir) && isWithin(a.Cwd, in.Dir))
}

// refreshInstall rewrites the copies of in that still exist. An older
// setup's block is a copy too: it becomes the skill and the block goes.
func (a *App) refreshInstall(in install) (int, []string) {
	ps, err := a.checkedPlacements(in)
	if err != nil {
		return 0, []string{failureLine(in.Dir, err)}
	}
	hadBlock := false
	for _, p := range ps {
		if p.Form == formRetired {
			found, err := hasBlock(p.Path)
			if err != nil {
				return 0, []string{failureLine(p.Path, err)}
			}
			hadBlock = hadBlock || found
		}
	}
	changed := 0
	var failures []string
	for _, p := range ps {
		// A deleted copy stays deleted; an old block becomes the skill.
		if keep := p.Form == formRetired || exists(p.Path) || (hadBlock && p.Form == formSkill); !keep {
			continue
		}
		ok, err := place(p, a.Version)
		if err != nil {
			failures = append(failures, failureLine(p.Path, err))
		} else if ok {
			changed++
		}
	}
	return changed, failures
}

// failureLine says which copy could not be written, why, and how to fix it.
func failureLine(path string, err error) string {
	if errors.Is(err, errNotOurs) {
		return fmt.Sprintf("could not update %s: %v; move it away, then run `%s`", path, err, opencodeSetup)
	}
	var pe *fs.PathError
	if errors.As(err, &pe) {
		err = pe.Err
	}
	fix := "then run `cadenza setup` to try again"
	if errors.Is(err, fs.ErrPermission) {
		fix = "make it and its folder writable (chmod u+w), then run `cadenza setup`"
	}
	return fmt.Sprintf("could not update %s: %v; %s", path, err, fix)
}

func containsInstall(list []install, in install) bool {
	for _, have := range list {
		if have.same(in) {
			return true
		}
	}
	return false
}
