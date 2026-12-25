package httpapi

import (
	"cmp"
	"context"
	"net/http"

	"github.com/mutex-solutions/cadenza/internal/adapters/specmap"
	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// questionRoutes are the calls for questions sent together: an agent takes
// its own back or waits for a post's answers; the owner sends many at once.
func (a *API) questionRoutes() map[string]handler {
	return map[string]handler{
		"withdraw": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.WithdrawInput
			if err := decode(r, &in); err != nil {
				return err
			}
			out, err := a.d.Library.Withdraw(r.Context(), actor(p), specmap.WithdrawInputFromSpec(in))
			if err != nil {
				return err
			}
			return ok(w, specmap.WithdrawOutputToSpec(out))
		},
		"post-answers": a.postAnswers,
		"send-answers": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.SendAnswersInput
			if err := decode(r, &in); err != nil {
				return err
			}
			out, err := a.d.Library.SendAnswers(r.Context(), p.Owner, r.PathValue("id"), specmap.SendAnswersInputFromSpec(in))
			if err != nil {
				return err
			}
			return ok(w, specmap.SendAnswersOutputToSpec(out))
		},
	}
}

// postAnswers holds the request while one of the session's questions on the
// post is open, until a question of that artifact changes, the timeout
// passes or the client leaves. `cadenza wait p_…` calls it in a loop.
func (a *API) postAnswers(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
	id := r.PathValue("id")
	thread := "" // the last known: a read that fails names none
	changed := func(e eventlogdomain.Event) bool {
		return e.Kind == spec.EventQuestionChanged && thread != "" && e.ThreadID == thread
	}
	return a.holdUntil(w, r, p.Owner, held{}, changed, func(ctx context.Context) (any, bool, error) {
		out, err := a.d.Library.PostAnswers(ctx, actor(p), id)
		thread = cmp.Or(out.ThreadID, thread)
		return specmap.PostAnswersToSpec(out), out.Status == spec.AnswersOpen, err
	})
}

// beforeQuestions says whether the caller is a CLI from before questions
// could be withdrawn, skipped or decided.
func beforeQuestions(r *http.Request) bool {
	v, ok := spec.CLIVersionOf(r.UserAgent())
	return ok && spec.VersionOlder(v, spec.WithdrawSince)
}

// forClient is a question's state as the calling CLI understands it: an older
// one reads "withdrawn" as still open and would wait for ever, so it is told
// the question was dismissed.
func forClient(r *http.Request, out spec.WaitOutput) spec.WaitOutput {
	if !beforeQuestions(r) {
		return out
	}
	if out.Status == spec.QuestionWithdrawn {
		out.Status = spec.QuestionDismissed
	}
	if out.Answer != nil {
		inWords(out.Answer)
	}
	return out
}

// inboxFor is an inbox as the calling CLI understands it.
func inboxFor(r *http.Request, out spec.ResponsesOutput) spec.ResponsesOutput {
	if beforeQuestions(r) {
		for i := range out.Items {
			inWords(&out.Items[i])
		}
	}
	return out
}

// inWords puts a skip or a decision into the answer's text, for an agent
// whose CLI drops the fields that say so: a "no" must not arrive empty.
func inWords(ans *spec.Response) {
	say := ""
	switch {
	case ans.Skipped:
		say = "(skipped: no answer to this question)"
	case ans.Decision == spec.DecisionApprove:
		say = "Approved."
	case ans.Decision == spec.DecisionReject:
		say = "Rejected."
	case ans.Decision == spec.DecisionChange:
		say = "Change it to: " + ans.Text
	default:
		return
	}
	if ans.Note != "" {
		say += "\n\nNote: " + ans.Note
	}
	ans.Text = say
}
