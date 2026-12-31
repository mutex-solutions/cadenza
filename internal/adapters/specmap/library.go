package specmap

import (
	"slices"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// AckInputFromSpec converts the contract's AckInput to the use case's.
func AckInputFromSpec(v spec.AckInput) library.AckInput {
	return library.AckInput{
		Cursor:   v.Cursor,
		ReplyIDs: v.ReplyIDs,
		Versions: mapSlice(v.Versions, ArtifactVersionFromSpec),
	}
}

// AnswerInputFromSpec converts the contract's AnswerInput to the use case's.
func AnswerInputFromSpec(v spec.AnswerInput) library.AnswerInput {
	return library.AnswerInput{
		Choice:    v.Choice,
		Text:      v.Text,
		Verdict:   v.Verdict,
		PostID:    v.PostID,
		Spot:      mapPtr(v.Spot, SpotFromSpec),
		Files:     v.Files,
		Artifacts: v.Artifacts,
		Again:     v.Again,
		Decision:  v.Decision,
		Note:      v.Note,
		Skip:      v.Skip,
		SessionID: v.SessionID,
	}
}

// ThreadStatusInputFromSpec converts the contract's ThreadStatusInput to the use case's.
func ThreadStatusInputFromSpec(v spec.ThreadStatusInput) library.ThreadStatusInput {
	return library.ThreadStatusInput(v)
}

// ArtifactContentToSpec converts the use case's ArtifactContent to the contract's.
func ArtifactContentToSpec(v library.ArtifactContent) spec.ArtifactContent {
	return spec.ArtifactContent{
		Artifact:        ArtifactEntryToSpec(v.Artifact),
		Version:         v.Version,
		Posts:           mapSlice(v.Posts, PostViewToSpec),
		CanEdit:         v.CanEdit,
		Archived:        v.Archived,
		CanSaveNote:     v.CanSaveNote,
		Decisions:       mapSlice(v.Decisions, func(d library.Decision) spec.Decision { return spec.Decision(d) }),
		DecisionsBefore: v.DecisionsBefore,
	}
}

// ArtifactEntryToSpec converts the use case's ArtifactEntry to the contract's.
func ArtifactEntryToSpec(v library.ArtifactEntry) spec.ArtifactEntry {
	return spec.ArtifactEntry(v)
}

// ArtifactListToSpec converts the use case's ArtifactList to the contract's.
func ArtifactListToSpec(v library.ArtifactList) spec.ArtifactList {
	return spec.ArtifactList{
		Artifacts: mapSlice(v.Artifacts, ArtifactEntryToSpec),
		Next:      v.Next,
	}
}

// ArtifactUpdateToSpec converts the use case's ArtifactUpdate to the contract's.
func ArtifactUpdateToSpec(v library.ArtifactUpdate) spec.ArtifactUpdate {
	return spec.ArtifactUpdate{
		ArtifactVersion: ArtifactVersionToSpec(v.ArtifactVersion),
		Title:           v.Title,
		Text:            v.Text,
	}
}

// ArtifactVersionFromSpec converts the contract's ArtifactVersion to the use case's.
func ArtifactVersionFromSpec(v spec.ArtifactVersion) library.ArtifactVersion {
	return library.ArtifactVersion(v)
}

// ArtifactVersionToSpec converts the use case's ArtifactVersion to the contract's.
func ArtifactVersionToSpec(v library.ArtifactVersion) spec.ArtifactVersion {
	return spec.ArtifactVersion(v)
}

// AskInputFromSpec converts the contract's AskInput to the use case's.
func AskInputFromSpec(v spec.AskInput) library.AskInput {
	in := library.AskInput{ThreadID: v.ThreadID, PostID: v.PostID, Text: v.Text, Choices: v.Choices, Waiting: v.Waiting,
		Replaces: v.Replaces, Notify: v.Notify, RetryID: v.RetryID, NewThread: v.NewThread, Title: v.Title, Review: v.Review,
		Why: v.Why, IfYes: v.IfYes, IfNo: v.IfNo,
		At: v.At, Recommend: v.Recommend, Reason: v.Reason, Proposal: v.Proposal, Key: v.Key, Group: v.Group}
	// Every agent asks through here (HTTP, MCP, CLI): a question on its own
	// must say why and what happens on each answer.
	in.RequireContext = true
	return in
}

// AskOutputToSpec converts the use case's AskOutput to the contract's.
func AskOutputToSpec(v library.AskOutput) spec.AskOutput {
	return spec.AskOutput(v)
}

// AttachmentFromSpec converts the contract's Attachment to the use case's.
func AttachmentFromSpec(v spec.Attachment) library.AttachmentInput {
	return library.AttachmentInput(v)
}

// AttachmentViewToSpec converts the use case's AttachmentView to the contract's.
func AttachmentViewToSpec(v library.AttachmentView) spec.AttachmentView {
	return spec.AttachmentView(v)
}

// AttachmentViewFromSpec converts the contract's AttachmentView to the use case's.
func AttachmentViewFromSpec(v spec.AttachmentView) library.AttachmentView {
	return library.AttachmentView(v)
}

// DraftToSpec converts the use case's Draft to the contract's.
func DraftToSpec(v library.DraftView) spec.Draft {
	return spec.Draft(v)
}

// DraftInputFromSpec converts the contract's DraftInput to the use case's.
func DraftInputFromSpec(v spec.DraftInput) library.DraftInput {
	return library.DraftInput{ID: v.ID, NewID: v.NewID, ArtifactID: v.ArtifactID, Title: v.Title, Body: v.Body, Files: v.Files,
		Revision: v.Revision, BaseVersion: v.BaseVersion, BaseTitle: v.BaseTitle, Live: v.Live, OnlyYou: v.OnlyYou}
}

// DraftListToSpec converts the use case's DraftList to the contract's.
func DraftListToSpec(v library.DraftList) spec.DraftList {
	return spec.DraftList{
		Drafts:    mapSlice(v.Drafts, DraftSummaryToSpec),
		Revisions: v.Revisions,
		Searched:  v.Searched,
	}
}

// DraftOutputToSpec converts the use case's DraftOutput to the contract's.
func DraftOutputToSpec(v library.DraftOutput) spec.DraftOutput {
	return spec.DraftOutput(v)
}

// DraftSummaryToSpec converts the use case's DraftSummary to the contract's.
func DraftSummaryToSpec(v library.DraftSummary) spec.DraftSummary {
	return spec.DraftSummary(v)
}

// FileOriginToSpec converts the use case's FileOrigin to the contract's.
func FileOriginToSpec(v library.FileOrigin) spec.FileOrigin {
	return spec.FileOrigin(v)
}

// LibraryCountsToSpec converts the use case's LibraryCounts to the contract's.
func LibraryCountsToSpec(v library.Counts) spec.LibraryCounts {
	return spec.LibraryCounts{
		Total:    v.Total,
		Matching: v.Matching,
		NeedsYou: v.NeedsYou,
		Starred:  v.Starred,
		Clients:  mapSlice(v.Clients, LibraryGroupCountToSpec),
		Authors:  mapSlice(v.Authors, LibraryGroupCountToSpec),
		Agents:   v.Agents,
	}
}

// LibraryGroupCountToSpec converts the use case's LibraryGroupCount to the contract's.
func LibraryGroupCountToSpec(v library.GroupCount) spec.LibraryGroupCount {
	return spec.LibraryGroupCount(v)
}

// LibraryGroupsToSpec converts the use case's LibraryGroups to the contract's.
func LibraryGroupsToSpec(v library.GroupKeys) spec.LibraryGroups {
	return spec.LibraryGroups(v)
}

// LibraryItemToSpec converts the use case's LibraryItem to the contract's.
func LibraryItemToSpec(v library.Item) spec.LibraryItem {
	return spec.LibraryItem{
		ThreadSummary:  ThreadSummaryToSpec(v.ThreadSummary),
		MachineID:      v.MachineID,
		SessionID:      v.SessionID,
		ClientID:       v.ClientID,
		ClientName:     v.ClientName,
		Repo:           v.Repo,
		Author:         v.Author,
		Starred:        v.Starred,
		NeedsYou:       v.NeedsYou,
		ReviewMentions: v.ReviewMentions,
		SharedURL:      v.SharedURL,
		Role:           v.Role,
		From:           (*spec.LibrarySharedBy)(v.From),
		Groups:         LibraryGroupsToSpec(v.Groups),
		Found:          (*spec.LibraryFound)(v.Found),
		LibraryRowExtras: spec.LibraryRowExtras{QuestionOnly: v.QuestionOnly, QuestionPosts: v.QuestionPosts, Template: v.Template, TemplateTitle: v.TemplateTitle,
			Files: (*spec.LibraryRowFiles)(v.Files), CanvasVersion: v.CanvasVersion, Access: (*spec.LibraryRowAccess)(v.Access), Public: v.Public, PublicUntil: v.PublicUntil,
			PublishedBy: (*spec.LibraryRowPublished)(v.PublishedBy), ThumbURL: v.ThumbURL, WantsRead: v.WantsRead,
			WantsPublish: v.WantsPublish, WantsOK: v.WantsOK, ArchivedBy: (*spec.ArchivedBy)(v.ArchivedBy), AskedBy: v.AskedBy,
			SharedWith: v.SharedWith, Invited: v.Invited, Links: v.Links, Sent: v.Sent},
	}
}

// LibraryPageToSpec converts the use case's LibraryPage to the contract's.
func LibraryPageToSpec(v library.Page) spec.LibraryPage {
	return spec.LibraryPage{
		Items:        mapSlice(v.Items, LibraryItemToSpec),
		Next:         v.Next,
		Counts:       mapPtr(v.Counts, LibraryCountsToSpec),
		AsOf:         v.AsOf,
		StillReading: v.StillReading,
		Sessions: mapSlice(v.Sessions, func(c library.SessionCount) spec.LibrarySessionCount {
			return spec.LibrarySessionCount(c)
		}),
	}
}

// LibraryQueryFromSpec converts the contract's LibraryQuery to the use case's.
func LibraryQueryFromSpec(v spec.LibraryQuery) library.Query {
	return library.Query(v)
}

// PostViewToSpec converts the use case's PostView to the contract's.
func PostViewToSpec(v library.PostView) spec.PostView {
	return spec.PostView{
		SaveID:       v.SaveID,
		QuestionOnly: v.QuestionOnly,
		ID:           v.ID,
		Seq:          v.Seq,
		Title:        v.Title,
		Summary:      v.Summary,
		Lang:         v.Lang,
		SummaryHTML:  v.SummaryHTML,
		Attachments:  mapSlice(v.Attachments, AttachmentViewToSpec),
		CreatedAt:    v.CreatedAt,
		MadeBy:       mapPtr(v.MadeBy, func(m library.MadeBy) spec.MadeBy { return spec.MadeBy(m) }),
		BaseVersion:  v.BaseVersion,
		RestoredFrom: v.RestoredFrom,
	}
}

// PostViewFromSpec converts the contract's PostView to the use case's: a
// copy another server sent carries one.
func PostViewFromSpec(v spec.PostView) library.PostView {
	return library.PostView{
		QuestionOnly: v.QuestionOnly,
		ID:           v.ID,
		Seq:          v.Seq,
		Title:        v.Title,
		Summary:      v.Summary,
		Lang:         v.Lang,
		SummaryHTML:  v.SummaryHTML,
		Attachments:  mapSlice(v.Attachments, AttachmentViewFromSpec),
		CreatedAt:    v.CreatedAt,
		RestoredFrom: v.RestoredFrom,
	}
}

// PublishOutputToSpec converts the use case's PublishOutput to the contract's.
func PublishOutputToSpec(v library.PublishOutput) spec.PublishOutput {
	return spec.PublishOutput{ArtifactID: v.ArtifactID, PostID: v.PostID, Version: v.Version,
		Rule: v.Rule, MachineID: v.MachineID, Hidden: v.Hidden}
}

// QuestionViewToSpec converts the use case's QuestionView to the contract's.
func QuestionViewToSpec(v library.QuestionView) spec.QuestionView {
	return spec.QuestionView{ID: v.ID, PostID: v.PostID, TextHTML: v.TextHTML, Choices: v.Choices, Waiting: v.Waiting,
		Status: v.Status, ReplacedBy: v.ReplacedBy, Review: v.Review, CreatedAt: v.CreatedAt, N: v.N, Key: v.Key, Group: v.Group,
		At: mapPtr(v.At, placeToSpec), Recommend: v.Recommend, Reason: v.Reason, AskHTML: v.AskHTML,
		ProposalHTML: v.ProposalHTML, ClosedAt: v.ClosedAt, AskedBy: mapPtr(v.AskedBy, AgentRefToSpec)}
}

// AgentRefToSpec converts the use case's AgentRef to the contract's.
func AgentRefToSpec(v library.AgentRef) spec.AgentRef {
	return spec.AgentRef(v)
}

// ReplyInputFromSpec converts the contract's ReplyInput to the use case's.
func ReplyInputFromSpec(v spec.ReplyInput) library.ReplyInput {
	return library.ReplyInput{
		PostID:    v.PostID,
		Kind:      v.Kind,
		Text:      v.Text,
		Verdict:   v.Verdict,
		Spot:      mapPtr(v.Spot, SpotFromSpec),
		Files:     v.Files,
		Extra:     v.Extra,
		Artifacts: v.Artifacts,
		SessionID: v.SessionID,
		SendID:    v.SendID,
	}
}

// ReplyOutputToSpec converts the use case's ReplyOutput to the contract's.
func ReplyOutputToSpec(v library.ReplyOutput) spec.ReplyOutput {
	return spec.ReplyOutput{
		ReplyID: v.ReplyID, To: mapPtr(v.To, AgentRefToSpec), TakenBack: v.TakenBack,
		Mentions: mapSlice(v.Mentions, func(h string) spec.MentionResult {
			return spec.MentionResult{Handle: h, State: "pending"}
		}),
	}
}

// ReplyViewToSpec converts the use case's ReplyView to the contract's.
func ReplyViewToSpec(v library.ReplyView) spec.ReplyView {
	return spec.ReplyView{
		Mentions:     replyMentions(v),
		Response:     ResponseToSpec(v.Response),
		AgentReply:   v.AgentReply,
		AgentReplyAt: v.AgentReplyAt,
		Delivered:    v.Delivered,
		SessionEnded: v.SessionEnded,
		To:           mapPtr(v.To, AgentRefToSpec),
	}
}

// ResponseToSpec converts the use case's Response to the contract's.
func ResponseToSpec(v library.Response) spec.Response {
	return spec.Response{
		ID:         v.ID,
		Kind:       v.Kind,
		ThreadID:   v.ThreadID,
		PostID:     v.PostID,
		QuestionID: v.QuestionID,
		Question:   v.Question,
		From:       v.From,
		Correction: v.Correction,
		Choice:     v.Choice,
		Text:       v.Text,
		Verdict:    v.Verdict,
		Decision:   v.Decision,
		Note:       v.Note,
		Skipped:    v.Skipped,
		SendID:     v.SendID,
		Key:        v.Key,
		Spot:       mapPtr(v.Spot, SpotToSpec),
		Files:      mapSlice(v.Files, ResponseFileToSpec),
		Extra:      v.Extra,
		Artifacts:  v.Artifacts,
		CreatedAt:  v.CreatedAt,
	}
}

// ResponseFileToSpec converts the use case's ResponseFile to the contract's.
func ResponseFileToSpec(v library.ResponseFile) spec.ResponseFile {
	return spec.ResponseFile(v)
}

// ReplyFilesToSpec converts the use case's ReplyFiles to the contract's.
func ReplyFilesToSpec(v library.ReplyFiles) spec.ReplyFiles {
	return spec.ReplyFiles{ReplyID: v.ReplyID, NextStep: v.NextStep, Files: mapSlice(v.Files, ResponseFileToSpec)}
}

// ResponsesOutputToSpec converts the use case's ResponsesOutput to the contract's.
func ResponsesOutputToSpec(v library.ResponsesOutput) spec.ResponsesOutput {
	return spec.ResponsesOutput{
		NextStep: v.NextStep,
		Items:    mapSlice(v.Items, ResponseToSpec),
		Updates:  mapSlice(v.Updates, ArtifactUpdateToSpec),
		Cursor:   v.Cursor,
	}
}

// SeenArchives converts the rows of Archived the owner saw.
func SeenArchives(rows []spec.ArchivedRow) []library.SeenArchive {
	return mapSlice(rows, func(v spec.ArchivedRow) library.SeenArchive {
		return library.SeenArchive{ID: v.ID, ArchivedAt: kernel.FromMillis(v.At)}
	})
}

// RetentionToSpec converts the use case's Retention to the contract's.
func RetentionToSpec(v library.RetentionSetting) spec.Retention {
	return spec.Retention(v)
}

// ShowInputFromSpec converts the contract's ShowInput to the use case's.
func ShowInputFromSpec(v spec.ShowInput) library.ShowInput {
	return library.ShowInput{
		Lang:        v.Lang,
		ThreadID:    v.ThreadID,
		NewThread:   v.NewThread,
		Title:       v.Title,
		Summary:     v.Summary,
		Notify:      v.Notify,
		RetryID:     v.RetryID,
		Attachments: mapSlice(v.Attachments, AttachmentFromSpec),
		Review:      v.Review,
		Questions:   mapSlice(v.Questions, postQuestionFromSpec),
		BaseVersion: v.BaseVersion,
	}
}

// DoneOutputToSpec converts the use case's DoneOutput to the contract's.
func DoneOutputToSpec(v library.DoneOutput) spec.DoneOutput { return spec.DoneOutput(v) }

// ShowOutputToSpec converts the use case's ShowOutput to the contract's.
// Without mentions the server looks up no names, so none were left out.
func ShowOutputToSpec(v library.ShowOutput, mentions []sharing.MentionResult) spec.ShowOutput {
	if v.NamesLeft != "" && len(mentions) > 0 {
		v.Warnings = append(slices.Clone(v.Warnings), v.NamesLeft)
	}
	return spec.ShowOutput{ThreadID: v.ThreadID, PostID: v.PostID, URL: v.URL, Version: v.Version,
		QuestionID: v.QuestionID, QuestionIDs: v.QuestionIDs, QuestionStatus: v.QuestionStatus, Warnings: v.Warnings,
		Mentions: mapSlice(mentions, func(m sharing.MentionResult) spec.MentionResult {
			return spec.MentionResult{Handle: m.Handle, State: m.State}
		})}
}

// SpotFromSpec converts the contract's Spot to the use case's. The post a
// reply is on says the version, never the app.
func SpotFromSpec(v spec.Spot) library.Spot {
	v.Version = 0
	return library.Spot(v)
}

// SpotToSpec converts the use case's Spot to the contract's.
func SpotToSpec(v library.Spot) spec.Spot {
	return spec.Spot(v)
}

// ThreadListToSpec converts the use case's ThreadList to the contract's.
func ThreadListToSpec(v library.ThreadList) spec.ThreadList {
	return spec.ThreadList{
		Threads: mapSlice(v.Threads, ThreadSummaryToSpec),
		Next:    v.Next,
	}
}

// ThreadSummaryToSpec converts the use case's ThreadSummary to the contract's.
func ThreadSummaryToSpec(v library.ThreadSummary) spec.ThreadSummary {
	return spec.ThreadSummary(v)
}

// ThreadViewToSpec converts the use case's ThreadView to the contract's.
func ThreadViewToSpec(v library.ThreadView) spec.ThreadView {
	return spec.ThreadView{
		Thread:     ThreadSummaryToSpec(v.Thread),
		Posts:      mapSlice(v.Posts, PostViewToSpec),
		Questions:  mapSlice(v.Questions, QuestionViewToSpec),
		Replies:    mapSlice(v.Replies, ReplyViewToSpec),
		Origin:     mapPtr(v.Origin, FileOriginToSpec),
		ArchivedBy: (*spec.ArchivedBy)(v.ArchivedBy),
		Draft:      mapPtr(v.Draft, func(d library.NoteDraft) spec.NoteDraft { return spec.NoteDraft(d) }),
		Titled:     v.Titled,
	}
}

// UploadArtifactInputFromSpec converts the contract's UploadArtifactInput to the use case's.
func UploadArtifactInputFromSpec(v spec.UploadArtifactInput) library.UploadArtifactInput {
	return library.UploadArtifactInput{Title: v.Title, Files: v.Files, RetryID: v.RetryID,
		Rule: v.Rule, MachineID: v.MachineID, Hidden: v.Hidden}
}

// WaitOutputToSpec converts the use case's WaitOutput to the contract's.
func WaitOutputToSpec(v library.WaitOutput) spec.WaitOutput {
	return spec.WaitOutput{
		QuestionID: v.QuestionID,
		Status:     v.Status,
		Answer:     mapPtr(v.Answer, ResponseToSpec),
		ReplacedBy: v.ReplacedBy, NextStep: v.NextStep,
	}
}
