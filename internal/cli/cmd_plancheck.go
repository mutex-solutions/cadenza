package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/template"
)

// The plan check: Claude Code runs
// `cadenza plan-check` as a PreToolUse hook on ExitPlanMode. It posts the
// plan for review and holds the agent until the owner approves or asks for
// changes. Exit 0 lets the agent go on (with "allow" when approved); exit 2
// blocks and Claude Code shows stderr to the agent. If Cadenza stays
// unreachable for about five minutes it fails like any command (exit 5), which Claude Code treats
// as a non-blocking error: Cadenza never decides for the agent.

const (
	planCheckWait   = 30 * time.Minute
	planTitleLength = 80
	planTemplate    = "plan"
)

// hookInput is what Claude Code sends a PreToolUse hook on stdin.
type hookInput struct {
	SessionID string `json:"session_id"`
	ToolName  string `json:"tool_name"`
	ToolInput struct {
		Plan string `json:"plan"`
	} `json:"tool_input"`
}

// hookAllow is the PreToolUse output that lets the tool run without asking.
type hookAllow struct {
	HookSpecificOutput struct {
		HookEventName            string `json:"hookEventName"`
		PermissionDecision       string `json:"permissionDecision"`
		PermissionDecisionReason string `json:"permissionDecisionReason"`
	} `json:"hookSpecificOutput"`
}

func cmdPlanCheck(ctx context.Context, a *App, args []string) error {
	f, err := parseCommandFlags("plan-check", args)
	if err != nil {
		return err
	}
	if err := noArgs(f, "plan-check"); err != nil {
		return err
	}
	var in hookInput
	input := &io.LimitedReader{R: a.Stdin, N: 1 << 20}
	err = json.NewDecoder(input).Decode(&in)
	if (err != nil && input.N == 0) || utf8.RuneCountInString(in.ToolInput.Plan) > template.MaxDocumentChars {
		a.tell("The plan is too large to review. Please shorten it to at most %d characters and keep the hook input within 1 MiB.\n", template.MaxDocumentChars)
		return &exitError{code: spec.ExitPlanBlocked}
	}
	if err != nil {
		return kernel.Invalid("plan-check reads Claude Code's hook input on stdin: %v", err).
			WithFix("install it with `cadenza setup --agent claude-code --plan-check`")
	}
	if strings.TrimSpace(in.ToolInput.Plan) == "" {
		return nil
	}
	limit, forever, err := parseTimeout(orDefault(f.str("timeout"), planCheckWait.String()))
	if err != nil {
		return err
	}
	if in.SessionID != "" && f.str("session") == "" {
		f.values["session"] = []string{in.SessionID}
		f.values["agent-name"] = []string{agentClaude}
	}
	deadline := time.Now().Add(limit)
	c, _, err := a.waitClient(ctx, f, limit, forever)
	if err != nil {
		return err
	}
	var questionID string
	err = a.untilBack(ctx, "posting the plan", deadline, !forever, func() (err error) {
		questionID, err = a.postPlan(ctx, c, f, in.ToolInput.Plan)
		return err
	})
	if err != nil {
		return err
	}
	out, err := c.waitAnswer(ctx, questionID, max(time.Until(deadline), 0), forever)
	if err != nil {
		return err
	}
	return a.planVerdict(out)
}

// postPlan keeps the whole plan in the review, so a changed step also
// changes the post's retry id.
func (a *App) postPlan(ctx context.Context, c *client, f *flags, plan string) (string, error) {
	goal, steps := planParts(plan)
	name := planTemplate
	data, err := json.Marshal(map[string]any{"goal": goal, "steps": steps})
	if err != nil {
		return "", err
	}
	def, _ := template.Builtin(name)
	if _, invalid := def.Validate(data, template.Local); invalid != nil || utf8.RuneCountInString(firstLine(plan, len(plan)+1)) > planTitleLength {
		name = "note"
		data, err = json.Marshal(map[string]string{"body": plan})
	}
	if err != nil {
		return "", err
	}
	f.values["title"] = []string{planTitle(plan)}
	f.values["template"] = []string{name}
	f.values["data"] = []string{string(data)}
	f.bools["review"] = true
	in, _, cleanup, err := a.buildShow(ctx, c, f, nil)
	defer cleanup()
	if err != nil {
		return "", err
	}
	out, err := c.sendPost(ctx, in, 0)
	if err != nil {
		return "", err
	}
	if out.QuestionID == "" {
		return "", kernel.Internal(nil, "the server did not ask for review of the plan")
	}
	return out.QuestionID, nil
}

// listItem is a Markdown list item: "- step", "* step", "1. step".
var listItem = regexp.MustCompile(`^\s*(?:[-*+]|\d+[.)])\s+(.+)$`)

// planPrefix is a title that already says it is a plan: "Plan: …", "plan - …".
var planPrefix = regexp.MustCompile(`(?i)^plan\s*[:\-–—]\s*`)

// planTitle is "Plan: " and the plan's first line, which often says "Plan:"
// itself; it is said once.
func planTitle(plan string) string {
	return "Plan: " + firstLine(planPrefix.ReplaceAllString(firstLine(plan, planTitleLength), ""), planTitleLength)
}

// planParts splits a plan into the goal and the steps. The steps are its list
// items as a checklist, or one step when it has none; the goal is the rest,
// without the heading that became the title, so nothing shows twice.
func planParts(plan string) (string, []map[string]any) {
	var steps []map[string]any
	var goal []string
	titled := false
	for _, line := range strings.Split(plan, "\n") {
		trimmed := strings.TrimSpace(line)
		if !titled && trimmed != "" {
			titled = true
			if strings.HasPrefix(trimmed, "#") {
				continue
			}
		}
		if m := listItem.FindStringSubmatch(line); m != nil {
			if len(steps) == template.MaxListItems {
				return "", nil
			}
			steps = append(steps, map[string]any{"text": strings.TrimSpace(m[1]), "done": false})
			continue
		}
		if trimmed == "" && (len(goal) == 0 || goal[len(goal)-1] == "") {
			continue
		}
		goal = append(goal, line)
	}
	if len(steps) == 0 {
		steps = append(steps, map[string]any{"text": "Carry out the plan above", "done": false})
	}
	text := strings.TrimSpace(strings.Join(goal, "\n"))
	if text == "" {
		text = firstLine(plan, template.MaxTextChars)
	}
	return text, steps
}

// cut shortens s to at most n characters.
func cut(s string, n int) string {
	if utf8.RuneCountInString(s) > n {
		return kernel.ClipChars(s, n-1) + "…"
	}
	return s
}

// firstLine is the first non-empty line of text without Markdown heading
// marks, cut to n characters.
func firstLine(text string, n int) string {
	for _, line := range strings.Split(text, "\n") {
		if line = strings.TrimSpace(strings.TrimLeft(line, "# ")); line != "" {
			return cut(line, n)
		}
	}
	return "untitled"
}

// spotPrefix names the part of the plan a request for changes points at.
func spotPrefix(s *spec.Spot) string {
	if s == nil || s.Block == "" && s.Quote == "" {
		return ""
	}
	of := ofVersion(s.Version)
	switch {
	case s.Quote == "":
		return fmt.Sprintf("(about %q%s) ", s.Block, of)
	case s.Block == "":
		return fmt.Sprintf("(about the text %q%s) ", s.Quote, of)
	}
	return fmt.Sprintf("(about %q, the text %q%s) ", s.Block, s.Quote, of)
}

// ofVersion follows a line or a part; servers before this say no version.
func ofVersion(n int) string {
	if n == 0 {
		return ""
	}
	return fmt.Sprintf(" of version %d", n)
}

// filesSaid names the files that came with the answer, after sep: where they
// were saved, and that they are no orders. The plan check takes the answer from
// the inbox, so nothing else says it.
func filesSaid(ans *spec.Response, sep string) string {
	if len(ans.Files) == 0 {
		return ""
	}
	saved := make([]string, len(ans.Files))
	for i, f := range ans.Files {
		saved[i] = fileSaid(f, filesRetry(ans.ID, "; "))
	}
	return sep + "Files: " + strings.Join(saved, ", ") + ". " + media.FilesStepFrom(media.SentBy(ans.From, len(ans.Files)))
}

// fileSaid is one of those files. A name can be a sentence, so one that is more
// than a word stands in quotes.
func fileSaid(f spec.ResponseFile, retry string) string {
	name := orDefault(f.Path, media.NameOnOneLine(f.Name))
	if strings.ContainsFunc(name, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsNumber(r) && !unicode.IsMark(r) && !strings.ContainsRune("._-/\\", r)
	}) {
		name = strconv.Quote(name)
	}
	if f.Path == "" {
		name += " (not saved" + retry + ")"
	}
	return name
}

// commentsSaid is the server's word, after sep, that comments came with the
// answer and wait in the inbox. filesSaid tells of the files.
func commentsSaid(out spec.WaitOutput, sep string) string {
	files := media.FilesStepFrom(media.SentBy(out.Answer.From, len(out.Answer.Files)))
	if step := strings.TrimSpace(strings.TrimSuffix(out.NextStep, files)); step != "" {
		return sep + step
	}
	return ""
}

// planSaid starts what Claude Code is told with who did it. An invited
// person's words come with that already.
func planSaid(ans *spec.Response, did string) string {
	if ans.From != "" {
		return "In Cadenza: "
	}
	return "Your human " + did
}

// changesSaid is what to change and where. An invited person's text starts with
// whose it is, so the part they point at, their words too, comes after it.
func changesSaid(ans *spec.Response) string {
	if ans.From != "" {
		return strings.TrimSpace(ans.Text + " " + spotPrefix(ans.Spot))
	}
	return spotPrefix(ans.Spot) + orDefault(ans.Text, "(no note; see the comments in Cadenza with `cadenza inbox`)")
}

// planVerdict tells Claude Code what the owner said.
func (a *App) planVerdict(out spec.WaitOutput) error {
	ans := out.Answer
	switch {
	case out.Status == spec.QuestionAnswered && ans != nil && ans.Verdict == spec.VerdictApprove:
		var allow hookAllow
		allow.HookSpecificOutput.HookEventName = "PreToolUse"
		allow.HookSpecificOutput.PermissionDecision = "allow"
		allow.HookSpecificOutput.PermissionDecisionReason = strings.TrimSpace(planSaid(ans, "approved the plan in Cadenza. ")+ans.Text) + filesSaid(ans, " ") + commentsSaid(out, " ")
		return a.print(allow)
	case out.Status == spec.QuestionAnswered && ans != nil:
		a.tell("%s%s\nRevise the plan, then present it again.\n",
			planSaid(ans, "asked for changes to the plan in Cadenza: "), asWritten(changesSaid(ans)+filesSaid(ans, "\n")+commentsSaid(out, "\n")))
	case out.Status == spec.QuestionOpen:
		a.tell("Your human has not answered the plan review in Cadenza yet (question %s). "+
			"Present the plan again to keep waiting, or keep planning.\n", out.QuestionID)
	default:
		return nil // dismissed or replaced: no answer, so the usual flow goes on
	}
	return &exitError{code: spec.ExitPlanBlocked}
}
