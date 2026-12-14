package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// installRecord is what `cadenza setup` installed and with which CLI
// version, in <config dir>/installed.json. After an upgrade the CLI
// refreshes these copies; `setup --check` inspects them.
type installRecord struct {
	Version  string    `json:"version"`
	Installs []install `json:"installs"`
}

// install is one agent's guide, globally (Dir empty) or in a project.
type install struct {
	Agent string `json:"agent"`
	Dir   string `json:"dir,omitempty"`
}

func (a *App) recordPath() string { return filepath.Join(a.configDir(), "installed.json") }

// loadRecord reads the install record. Without one, copies an older CLI
// installed (it kept no record) are found where it put them, with no version,
// so they count as stale.
func (a *App) loadRecord() (installRecord, error) {
	text, err := readIfExists(a.recordPath())
	if err != nil {
		return installRecord{}, err
	}
	var rec installRecord
	if text != "" {
		if err := json.Unmarshal([]byte(text), &rec); err != nil {
			return rec, kernel.Invalid("%s is damaged", a.recordPath()).WithFix("delete it and run `cadenza setup` again")
		}
		return rec, nil
	}
	return a.olderInstalls()
}

// olderInstalls finds the global copies a CLI without an install record
// wrote: the plain guide and a marked block per agent.
func (a *App) olderInstalls() (installRecord, error) {
	old, err := readIfExists(a.guidePath())
	if err != nil || old == "" {
		return installRecord{}, err
	}
	rec := installRecord{Installs: []install{{Agent: agentPlain}}}
	for _, agent := range setupAgents {
		for _, p := range a.placements(agent, "") {
			text, err := readIfExists(p.Path)
			if err != nil {
				return rec, err
			}
			if _, _, found := findBlock(text); found && !slices.Contains(rec.Installs, install{Agent: agent}) {
				rec.Installs = append(rec.Installs, install{Agent: agent})
			}
		}
	}
	return rec, nil
}

func (a *App) saveRecord(rec installRecord) error {
	b, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')
	if old, err := readIfExists(a.recordPath()); err != nil || old == string(b) {
		return err
	}
	if err := os.MkdirAll(a.configDir(), 0o700); err != nil {
		return err
	}
	return writeFileAtomic(a.recordPath(), b, 0o600)
}

// installAll installs every placement of installs at the CLI's version and
// returns how many files changed.
func (a *App) installAll(installs []install) (int, error) {
	changed := 0
	for _, in := range installs {
		for _, p := range a.placements(in.Agent, in.Dir) {
			ok, err := place(p, a.Version)
			if err != nil {
				return changed, err
			}
			if ok {
				changed++
			}
		}
	}
	return changed, nil
}

// refreshGuides brings installed copies up to this CLI's version after an
// upgrade, saying so in one line. A failure is reported, never fatal: the
// command the agent ran still runs.
func (a *App) refreshGuides() {
	rec, err := a.loadRecord()
	if err == nil && (len(rec.Installs) == 0 || rec.Version == a.Version) {
		return
	}
	if err == nil {
		_, err = a.installAll(rec.Installs)
	}
	if err == nil {
		rec.Version = a.Version
		err = a.saveRecord(rec)
	}
	if err != nil {
		fmt.Fprintf(a.Stderr, "cadenza: could not refresh the agent guide (%v); run `cadenza setup`\n", err)
		return
	}
	fmt.Fprintf(a.Stderr, "cadenza: updated the installed agent guide to %s; see `cadenza setup --check`\n", a.Version)
}

// checkReport is what `setup --check` prints.
type checkReport struct {
	OK      bool        `json:"ok"`
	Version string      `json:"version"`
	Copies  []placement `json:"copies"`
	Fix     string      `json:"fix,omitempty"`
}

// checkGuides inspects every recorded copy. Nothing installed counts as
// missing.
func (a *App) checkGuides() (checkReport, error) {
	rep := checkReport{OK: true, Version: a.Version, Copies: []placement{}}
	rec, err := a.loadRecord()
	if err != nil {
		return rep, err
	}
	if len(rec.Installs) == 0 {
		rep.OK = false
		rep.Copies = append(rep.Copies, placement{Agent: agentPlain, Form: formFile, Path: a.guidePath(), Status: statusMissing})
	}
	for _, in := range rec.Installs {
		for _, p := range a.placements(in.Agent, in.Dir) {
			if p.Status, err = inspect(p, a.Version); err != nil {
				return rep, err
			}
			rep.OK = rep.OK && p.Status == statusOK
			rep.Copies = append(rep.Copies, p)
		}
	}
	if !rep.OK {
		rep.Fix = "cadenza setup"
	}
	return rep, nil
}
