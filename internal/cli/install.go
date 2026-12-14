package cli

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/mutex-solutions/cadenza/internal/guide"
)

// form is how a copy of the guide is installed.
type form string

const (
	// formSkill is a skill folder the agent loads only when it is relevant
	// (Claude Code, Codex).
	formSkill form = "skill"
	// formBlock is a marked block in an instruction file the agent always
	// reads (Gemini CLI's GEMINI.md).
	formBlock form = "block"
	// formFile is the plain guide, for agents setup does not know.
	formFile form = "file"
	// formRetired is a block an older setup wrote where a skill now
	// replaces it; it must be gone, or the agent loads the guide twice.
	formRetired form = "old block"
)

// Agents `cadenza setup` installs the guide for, and the internal name of
// the plain copy every setup writes.
const (
	agentClaude = "claude-code"
	agentCodex  = "codex"
	agentGemini = "gemini"
	agentPlain  = "plain"
)

// setupAgents are the agents --agent all means, in output order.
var setupAgents = []string{agentClaude, agentCodex, agentGemini}

// skillDir is the folder name of the Cadenza skill.
const skillDir = "cadenza"

// placement is one file setup writes, or cleans, for an agent.
type placement struct {
	Agent  string `json:"agent"`
	Form   form   `json:"form"`
	Path   string `json:"path"`
	Status string `json:"status,omitempty"`
}

// Statuses of an installed copy, as `setup --check` reports them.
const (
	statusOK      = "ok"
	statusStale   = "stale"
	statusMissing = "missing"
)

// placements are the files setup manages for agent, globally (dir empty)
// or in the project at dir. Each agent's own documentation names them.
func (a *App) placements(agent, dir string) []placement {
	base, project := a.Home, dir != ""
	if project {
		base = dir
	}
	// in picks the global or the project path of an instruction file.
	in := func(global, local string) string {
		if project {
			return filepath.Join(dir, local)
		}
		return filepath.Join(a.Home, global, local)
	}
	switch agent {
	case agentClaude:
		return []placement{
			{Agent: agent, Form: formSkill, Path: filepath.Join(base, ".claude", "skills", skillDir, "SKILL.md")},
			{Agent: agent, Form: formRetired, Path: in(".claude", "CLAUDE.md")},
		}
	case agentCodex:
		return []placement{
			{Agent: agent, Form: formSkill, Path: filepath.Join(base, ".agents", "skills", skillDir, "SKILL.md")},
			{Agent: agent, Form: formRetired, Path: in(".codex", "AGENTS.md")},
		}
	case agentGemini:
		return []placement{{Agent: agent, Form: formBlock, Path: in(".gemini", "GEMINI.md")}}
	case agentPlain:
		return []placement{{Agent: agent, Form: formFile, Path: a.guidePath()}}
	}
	return nil
}

// guidePath is the plain copy of the guide, for agents setup does not know.
func (a *App) guidePath() string { return filepath.Join(a.configDir(), "cadenza.md") }

// wanted is what the copy at p should hold, stamped with version.
func wanted(p placement, version string) string {
	if p.Form == formSkill {
		return guide.SkillFile(version)
	}
	return guide.File(version)
}

// place writes or cleans p. It reports whether it changed the file, so a
// second setup changes nothing.
func place(p placement, version string) (bool, error) {
	switch p.Form {
	case formBlock:
		return upsertBlock(p.Path, wanted(p, version))
	case formRetired:
		return removeBlock(p.Path)
	}
	return writeIfChanged(p.Path, wanted(p, version))
}

// inspect reports whether the copy at p is current, stale or missing.
func inspect(p placement, version string) (string, error) {
	text, err := readIfExists(p.Path)
	if err != nil {
		return "", err
	}
	switch p.Form {
	case formRetired:
		if _, _, found := findBlock(text); found {
			return statusStale, nil
		}
		return statusOK, nil
	case formBlock:
		start, end, found := findBlock(text)
		if !found {
			return statusMissing, nil
		}
		text = blockBody(text[start:end])
	default:
		if text == "" {
			return statusMissing, nil
		}
	}
	if text != wanted(p, version) {
		return statusStale, nil
	}
	return statusOK, nil
}

// writeIfChanged writes body to path unless it already holds exactly that.
func writeIfChanged(path, body string) (bool, error) {
	old, err := readIfExists(path)
	if err != nil || old == body {
		return false, err
	}
	// Agent folders such as ~/.claude also hold the agent's credentials: a
	// folder we create is private. One that exists keeps its permissions.
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return false, err
	}
	return true, writeFileAtomic(path, []byte(body), 0o644)
}

// readIfExists reads path; a missing file reads as empty.
func readIfExists(path string) (string, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	return string(b), err
}
