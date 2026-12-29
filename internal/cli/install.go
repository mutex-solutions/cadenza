package cli

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/guide"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// form is how a copy of the guide is installed.
type form string

const (
	// formSkill is a skill folder the agent loads only when it is relevant.
	formSkill form = "skill"
	// formFile is the plain guide, for agents setup does not know.
	formFile form = "file"
	// formRetired is a block an older setup wrote into an instruction file
	// the agent always reads. The skill replaces it; it must be gone, or the
	// agent loads the guide twice.
	formRetired form = "old block"
	// formPlugin is the OpenCode plugin that names the session.
	formPlugin form = "plugin"
)

// Agents `cadenza setup` installs the guide for, and the internal name of
// the plain copy every setup writes.
const (
	agentClaude   = "claude-code"
	agentCodex    = "codex"
	agentGemini   = "gemini"
	agentOpencode = "opencode"
	agentDSH      = "dsh"
	agentPlain    = "plain"
)

// setupAgents are the agents --agent all means, in output order.
var setupAgents = []string{agentClaude, agentCodex, agentGemini, agentOpencode, agentDSH}

const skillDir = "cadenza"

// placement is one file setup writes, or cleans, for an agent.
type placement struct {
	Agent string `json:"agent"`
	Form  form   `json:"form"`
	Path  string `json:"path"`
}

// placements are the files setup manages for agent, globally (dir empty) or
// in the project at dir, as each agent's documentation names them. Codex,
// Gemini CLI, OpenCode and DeepSeek Harness all read skills from
// .agents/skills (Gemini's alias for .gemini/skills, which it prefers when
// both exist), so they share one copy.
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
	agentsSkill := filepath.Join(base, ".agents", "skills", skillDir, "SKILL.md")
	switch agent {
	case agentClaude:
		return []placement{
			{Agent: agent, Form: formSkill, Path: filepath.Join(base, ".claude", "skills", skillDir, "SKILL.md")},
			{Agent: agent, Form: formRetired, Path: in(".claude", "CLAUDE.md")},
		}
	case agentCodex:
		return []placement{
			{Agent: agent, Form: formSkill, Path: agentsSkill},
			{Agent: agent, Form: formRetired, Path: in(".codex", "AGENTS.md")},
		}
	case agentGemini:
		return []placement{
			{Agent: agent, Form: formSkill, Path: agentsSkill},
			{Agent: agent, Form: formRetired, Path: in(".gemini", "GEMINI.md")},
		}
	case agentOpencode:
		ps := []placement{{Agent: agent, Form: formSkill, Path: agentsSkill}}
		if a.usesOpencode(dir) {
			ps = append(ps, placement{Agent: agent, Form: formPlugin, Path: a.opencodePluginPath(dir)})
		}
		return ps
	case agentDSH:
		return []placement{{Agent: agent, Form: formSkill, Path: agentsSkill}}
	case agentPlain:
		return []placement{{Agent: agent, Form: formFile, Path: a.guidePath()}}
	}
	return nil
}

// guidePath is the plain copy of the guide, for agents setup does not know.
// Commands that write it fail earlier when there is no config directory.
func (a *App) guidePath() string {
	dir, err := a.configDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "cadenza.md")
}

// wanted is what the copy at p should hold, stamped with version.
func wanted(p placement, version string) string {
	switch p.Form {
	case formSkill:
		return guide.SkillFile(version)
	case formPlugin:
		return opencodePlugin
	}
	return guide.File(version)
}

// place writes or cleans p and reports whether it changed a file.
func place(p placement, version string) (bool, error) {
	switch p.Form {
	case formRetired:
		return removeBlock(p.Path)
	case formPlugin:
		return placePlugin(p.Path)
	}
	return writeIfChanged(p.Path, wanted(p, version))
}

// Statuses of an installed copy, as `setup --check` reports them.
const (
	statusOK      = "ok"
	statusStale   = "stale"
	statusMissing = "missing"
	// statusGone is a project install whose folder no longer exists.
	statusGone = "project gone"
	// statusForeign is a file of the plugin's name that setup did not write.
	statusForeign = "not ours"
)

// inspect reports whether the copy at p is current, stale or missing.
func inspect(p placement, version string) (string, error) {
	if p.Form == formRetired {
		found, err := hasBlock(p.Path)
		if err != nil || !found {
			return statusOK, err
		}
		return statusStale, nil
	}
	text, err := readIfExists(p.Path)
	switch {
	case err != nil:
		return "", err
	case text == "":
		return statusMissing, nil
	case p.Form == formPlugin && !isOurPlugin(text):
		return statusForeign, nil
	case text != wanted(p, version):
		return statusStale, nil
	}
	return statusOK, nil
}

// Global installs may use a dotfiles repository. A project manages only its own files,
// also through links that stay inside it.
func (a *App) checkedPlacements(in install) ([]placement, error) {
	ps := a.placements(in.Agent, in.Dir)
	for _, p := range ps {
		if err := checkProjectFile(in.Dir, p.Path); err != nil {
			return nil, err
		}
	}
	return ps, nil
}

func checkProjectFile(dir, path string) error {
	if dir == "" {
		return nil
	}
	rel, err := filepath.Rel(dir, path)
	if err != nil || !filepath.IsAbs(dir) || !filepath.IsLocal(rel) {
		return kernel.Invalid("%s is not in the project", path)
	}
	cur := dir
	for part := range strings.SplitSeq(rel, string(filepath.Separator)) {
		cur = filepath.Join(cur, part)
		st, err := os.Lstat(cur)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if st.Mode()&fs.ModeSymlink != 0 {
			if st, err = linkedInProject(dir, cur); err != nil {
				return err
			}
		}
		if cur != path && st.IsDir() {
			continue
		}
		if cur != path || !st.Mode().IsRegular() {
			return kernel.Invalid("setup needs ordinary files and folders in the project: %s", cur)
		}
		if st.Size() > 16<<20 {
			return kernel.Invalid("%s is too large for setup", path)
		}
	}
	return nil
}

// linkedInProject is the file or folder the link at path leads to. A project
// may name CLAUDE.md by AGENTS.md or share one skills folder between agents;
// a link that leads nowhere or out of the project at dir is refused.
func linkedInProject(dir, path string) (fs.FileInfo, error) {
	root, err := filepath.EvalSymlinks(dir)
	if err == nil {
		var target string
		if target, err = filepath.EvalSymlinks(path); err == nil {
			if rel, rerr := filepath.Rel(root, target); rerr == nil && filepath.IsLocal(rel) {
				return os.Stat(target)
			}
		}
	}
	return nil, kernel.Invalid("setup needs ordinary files and folders in the project: %s", path)
}
