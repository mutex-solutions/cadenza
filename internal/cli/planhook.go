package cli

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"time"
)

// The plan-check hook in Claude Code's settings.json: a PreToolUse hook on
// ExitPlanMode that runs `cadenza plan-check`. Setup adds it once and removes
// only its own entry; everything else in the file stays (Go rewrites the
// JSON with its keys sorted).
const (
	planHookCommand = "cadenza plan-check"
	planHookEvent   = "PreToolUse"
	planHookMatcher = "ExitPlanMode"
	// planHookTimeout (seconds) outlasts plan-check's own wait, so Claude
	// Code never stops the hook before it answers.
	planHookTimeout = int((planCheckWait + time.Minute) / time.Second)
)

// claudeSettings is Claude Code's settings file, in the project at dir or,
// with dir empty, the user's.
func (a *App) claudeSettings(dir string) string {
	if dir != "" {
		return filepath.Join(dir, ".claude", "settings.json")
	}
	return filepath.Join(a.Home, ".claude", "settings.json")
}

// hasPlanHook reports whether the settings file at path names the hook.
func hasPlanHook(path string) bool {
	text, err := readIfExists(path)
	return err == nil && strings.Contains(text, planHookCommand)
}

// setPlanHook adds (on) or removes the plan-check hook in the settings file
// at path, and reports whether the file changed.
func setPlanHook(path string, on bool) (bool, error) {
	old, err := readIfExists(path)
	if err != nil {
		return false, err
	}
	settings := map[string]any{}
	if old != "" {
		if err := json.Unmarshal([]byte(old), &settings); err != nil {
			return false, fmt.Errorf("%s is not valid JSON, so its hooks were left alone: %w", path, err)
		}
	}
	hooks, _ := settings["hooks"].(map[string]any)
	if hooks == nil {
		hooks = map[string]any{}
	}
	entries, _ := hooks[planHookEvent].([]any)
	kept, had := withoutPlanHook(entries)
	if on == had {
		return false, nil
	}
	if on {
		kept = append(kept, map[string]any{"matcher": planHookMatcher,
			"hooks": []any{map[string]any{"type": "command", "command": planHookCommand, "timeout": planHookTimeout}}})
	}
	setOrDrop(hooks, planHookEvent, len(kept) > 0, kept)
	setOrDrop(settings, "hooks", len(hooks) > 0, hooks)
	body, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return false, err
	}
	return writeIfChanged(path, string(body)+"\n")
}

// withoutPlanHook returns the event's entries without the plan-check
// command, dropping entries it leaves empty, and whether it was there.
func withoutPlanHook(entries []any) ([]any, bool) {
	var kept []any
	found := false
	for _, e := range entries {
		m, ok := e.(map[string]any)
		inner, _ := m["hooks"].([]any)
		if !ok || len(inner) == 0 {
			kept = append(kept, e)
			continue
		}
		var rest []any
		for _, h := range inner {
			if hm, ok := h.(map[string]any); ok && hm["command"] == planHookCommand {
				found = true
				continue
			}
			rest = append(rest, h)
		}
		if len(rest) > 0 {
			m["hooks"] = rest
			kept = append(kept, m)
		}
	}
	return kept, found
}

func setOrDrop(m map[string]any, key string, keep bool, v any) {
	if keep {
		m[key] = v
		return
	}
	delete(m, key)
}
