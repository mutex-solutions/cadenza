package specmap

import (
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// ArtifactSharingToSpec converts the use case's ArtifactSharing to the contract's.
func ArtifactSharingToSpec(v sharing.ArtifactSharing) spec.ArtifactSharing {
	return spec.ArtifactSharing{AgentsOff: v.AgentsOff, Role: v.Role, Owner: PersonToSpec(v.Owner), Copies: mapSlice(v.Copies, SentCopyToSpec), Links: mapSlice(v.Links, ShareLinkToSpec),
		People: mapSlice(v.People, sharedWithToSpec), TakenDown: v.TakenDown}
}

func sharedWithToSpec(p sharing.SharedWith) spec.SharedWith {
	return spec.SharedWith{Person: (*spec.Person)(p.Person), To: p.To, LinkID: p.LinkID, Role: p.Role, State: p.State, CameBy: p.CameBy, At: p.At,
		Closed: p.Closed, TakenDown: p.TakenDown}
}

// GiveInputFromSpec converts the contract's ShareGiveInput to the use case's.
func GiveInputFromSpec(v spec.ShareGiveInput) sharing.GiveInput { return sharing.GiveInput(v) }

// GivenToSpec converts the use case's Given to the contract's.
func GivenToSpec(v sharing.Given) spec.ShareGiven {
	return spec.ShareGiven{With: sharedWithToSpec(v.With), NoMail: v.NoMail}
}

// NoteTextToSpec converts the use case's NoteText to the contract's.
func NoteTextToSpec(v library.NoteText) spec.NoteText {
	files := v.Files
	if files == nil {
		files = []media.FileRef{}
	}
	return spec.NoteText{ArtifactID: v.ArtifactID, Version: v.Version, Title: v.Title, Body: v.Body, Files: files, CreatedAt: v.CreatedAt}
}

// NoteSaveFromSpec converts the contract's NoteSaveInput to the use case's.
func NoteSaveFromSpec(v spec.NoteSaveInput) library.NoteSave { return library.NoteSave(v) }

// NoteSavedToSpec converts the use case's NoteSaved to the contract's.
func NoteSavedToSpec(v library.NoteSaved) spec.NoteSaved { return spec.NoteSaved(v) }

// FirstShareToSpec converts the use case's FirstShare to the contract's.
func FirstShareToSpec(v library.FirstShare) spec.FirstShare {
	return spec.FirstShare{Versions: v.Versions, Files: v.Files, Comments: v.Comments, Pages: v.Pages, Check: spec.SecretCheck(v.Check)}
}

// TraceToSpec converts the use case's TracePage to the contract's.
func TraceToSpec(v sharing.TracePage) spec.Trace {
	return spec.Trace{Next: v.Next, Lines: mapSlice(v.Lines, func(l sharing.TraceEntry) spec.TraceLine {
		return spec.TraceLine{Seq: l.Seq, At: l.At, ByKind: l.ByKind, Person: (*spec.Person)(l.Person), Agent: l.Agent, Action: l.Action, Change: l.Change,
			SubjectKind: l.SubjectKind, SubjectID: l.SubjectID, Version: l.Version, Question: l.Question,
			About: (*spec.Person)(l.About), LinkID: l.LinkID, RoleFrom: l.RoleFrom, RoleTo: l.RoleTo}
	})}
}

// ArtifactPeopleToSpec maps only the participants on one artifact.
func ArtifactPeopleToSpec(v []sharing.Participant) spec.ArtifactPeople {
	return spec.ArtifactPeople{People: mapSlice(v, func(p sharing.Participant) spec.ArtifactPerson {
		return spec.ArtifactPerson{Handle: p.Handle, Role: p.Role}
	})}
}
