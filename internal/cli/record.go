package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// installRecord is what `cadenza setup` installed, in
// <config dir>/installed.json. The CLI refreshes these copies after an
// upgrade and `setup --check` inspects them.
type installRecord struct {
	Installs []install `json:"installs"`
}

// install is one agent's guide, globally (Dir empty) or in a project, and
// the CLI version that last wrote or tried to refresh it.
type install struct {
	Agent   string `json:"agent"`
	Dir     string `json:"dir,omitempty"`
	Version string `json:"version"`
}

// same reports whether two installs are for the same agent and place.
func (in install) same(other install) bool { return in.Agent == other.Agent && in.Dir == other.Dir }

func (a *App) recordPath() (string, error) {
	dir, err := a.configDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "installed.json"), nil
}

// loadRecord reads the install record. Without one, the global copies an
// older CLI installed (it kept no record) are found where it put them, with
// no version, so they count as stale. Project copies an older CLI installed
// are not found: running `cadenza setup --project` there again replaces them.
func (a *App) loadRecord() (installRecord, error) {
	p, err := a.recordPath()
	if err != nil {
		return installRecord{}, err
	}
	text, err := readIfExists(p)
	if err != nil {
		return installRecord{}, err
	}
	var rec installRecord
	if text != "" {
		if err := json.Unmarshal([]byte(text), &rec); err != nil {
			return rec, kernel.Invalid("%s is damaged", p).WithFix("delete it and run `cadenza setup` again")
		}
		return rec, nil
	}
	return a.olderInstalls()
}

// olderInstalls finds the global copies a CLI without an install record
// wrote: the plain guide and a marked block per agent.
func (a *App) olderInstalls() (installRecord, error) {
	if !exists(a.guidePath()) {
		return installRecord{}, nil
	}
	rec := installRecord{Installs: []install{{Agent: agentPlain}}}
	for _, agent := range setupAgents {
		for _, p := range a.placements(agent, "") {
			if p.Form != formRetired {
				continue
			}
			found, err := hasBlock(p.Path)
			if err != nil {
				return rec, err
			}
			if found {
				rec.Installs = append(rec.Installs, install{Agent: agent})
			}
		}
	}
	return rec, nil
}

// saveRecord writes the record, unless it already says exactly that.
func (a *App) saveRecord(rec installRecord) error {
	p, err := a.recordPath()
	if err != nil {
		return err
	}
	b, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')
	if old, err := readIfExists(p); err != nil || old == string(b) {
		return err
	}
	dir, err := a.configDir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	return writeFileAtomic(p, b, 0o600)
}

// add records in unless the record has it already.
func (rec *installRecord) add(in install) {
	for _, have := range rec.Installs {
		if have.same(in) {
			return
		}
	}
	rec.Installs = append(rec.Installs, in)
}

// setVersion marks in as written or refreshed by version.
func (rec *installRecord) setVersion(in install, version string) {
	for i := range rec.Installs {
		if rec.Installs[i].same(in) {
			rec.Installs[i].Version = version
		}
	}
}

// forgetGone drops project installs whose folder no longer exists; setup
// never recreates a project folder.
func (rec *installRecord) forgetGone() {
	kept := rec.Installs[:0]
	for _, in := range rec.Installs {
		if in.Dir == "" || exists(in.Dir) {
			kept = append(kept, in)
		}
	}
	rec.Installs = kept
}

// isWithin reports whether path is dir or inside it.
func isWithin(path, dir string) bool {
	rel, err := filepath.Rel(dir, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
