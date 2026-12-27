package specmap

import (
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

func postQuestionFromSpec(v spec.PostQuestion) library.PostQuestion { return library.PostQuestion(v) }

func placeToSpec(v library.Place) spec.Place { return spec.Place(v) }

// WithdrawInputFromSpec converts the contract's WithdrawInput to the use case's.
func WithdrawInputFromSpec(v spec.WithdrawInput) library.WithdrawInput {
	return library.WithdrawInput(v)
}

// WithdrawOutputToSpec converts the use case's WithdrawOutput to the contract's.
func WithdrawOutputToSpec(v library.WithdrawOutput) spec.WithdrawOutput {
	return spec.WithdrawOutput(v)
}

// PostAnswersToSpec converts the use case's PostAnswers to the contract's.
func PostAnswersToSpec(v library.PostAnswers) spec.PostAnswers {
	return spec.PostAnswers{PostID: v.PostID, ThreadID: v.ThreadID, Status: v.Status, Open: v.Open,
		NextStep: v.NextStep,
		Items: mapSlice(v.Items, func(it library.PostAnswer) spec.PostAnswer {
			return spec.PostAnswer{QuestionID: it.QuestionID, Key: it.Key, N: it.N, Status: it.Status, Answer: mapPtr(it.Answer, ResponseToSpec), History: it.History, PickedUp: it.PickedUp}
		})}
}

// SendAnswersInputFromSpec converts the contract's SendAnswersInput to the use case's.
func SendAnswersInputFromSpec(v spec.SendAnswersInput) library.SendAnswersInput {
	out := library.SendAnswersInput{SendID: v.SendID,
		Answers: mapSlice(v.Answers, func(a spec.QueuedAnswer) library.QueuedAnswer { return library.QueuedAnswer(a) }),
		Comments: mapSlice(v.Comments, func(c spec.QueuedComment) library.QueuedComment {
			return library.QueuedComment{PostID: c.PostID, Kind: c.Kind, Text: c.Text, Spot: mapPtr(c.Spot, SpotFromSpec), SessionID: c.SessionID, SendID: c.SendID, Files: c.Files}
		})}
	if r := v.Review; r != nil {
		out.Review = &library.QueuedReview{QuestionID: r.QuestionID, Verdict: r.Verdict, Text: r.Text, PostID: r.PostID,
			Spot: mapPtr(r.Spot, SpotFromSpec), SessionID: r.SessionID, Files: r.Files}
	}
	return out
}

// SendAnswersOutputToSpec converts the use case's SendAnswersOutput to the contract's.
func SendAnswersOutputToSpec(v library.SendAnswersOutput) spec.SendAnswersOutput {
	return spec.SendAnswersOutput{SendID: v.SendID, Open: v.Open, Replayed: v.Replayed,
		Replies: mapSlice(v.Replies, func(r library.SentReply) spec.SentReply {
			return spec.SentReply{ReplyID: r.ReplyID, QuestionID: r.QuestionID, To: mapPtr(r.To, AgentRefToSpec)}
		})}
}
