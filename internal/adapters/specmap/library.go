package specmap

import (
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// AckInputFromSpec converts the contract's AckInput to the use case's.
func AckInputFromSpec(v spec.AckInput) library.AckInput {
	return library.AckInput{
		Cursor:   v.Cursor,
		ReplyIDs: v.ReplyIDs,
		Versions: mapSlice(v.Versions, ArtifactVersionFromSpec),
	}
}

// AckInputToSpec converts the use case's AckInput to the contract's.
func AckInputToSpec(v library.AckInput) spec.AckInput {
	return spec.AckInput{
		Cursor:   v.Cursor,
		ReplyIDs: v.ReplyIDs,
		Versions: mapSlice(v.Versions, ArtifactVersionToSpec),
	}
}

// AnswerInputFromSpec converts the contract's AnswerInput to the use case's.
func AnswerInputFromSpec(v spec.AnswerInput) library.AnswerInput {
	return library.AnswerInput(v)
}

// AnswerInputToSpec converts the use case's AnswerInput to the contract's.
func AnswerInputToSpec(v library.AnswerInput) spec.AnswerInput {
	return spec.AnswerInput(v)
}

// ArtifactContentFromSpec converts the contract's ArtifactContent to the use case's.
func ArtifactContentFromSpec(v spec.ArtifactContent) library.ArtifactContent {
	return library.ArtifactContent{
		Artifact: ArtifactEntryFromSpec(v.Artifact),
		Version:  v.Version,
		Posts:    mapSlice(v.Posts, PostViewFromSpec),
	}
}

// ArtifactContentToSpec converts the use case's ArtifactContent to the contract's.
func ArtifactContentToSpec(v library.ArtifactContent) spec.ArtifactContent {
	return spec.ArtifactContent{
		Artifact: ArtifactEntryToSpec(v.Artifact),
		Version:  v.Version,
		Posts:    mapSlice(v.Posts, PostViewToSpec),
	}
}

// ArtifactEntryFromSpec converts the contract's ArtifactEntry to the use case's.
func ArtifactEntryFromSpec(v spec.ArtifactEntry) library.ArtifactEntry {
	return library.ArtifactEntry(v)
}

// ArtifactEntryToSpec converts the use case's ArtifactEntry to the contract's.
func ArtifactEntryToSpec(v library.ArtifactEntry) spec.ArtifactEntry {
	return spec.ArtifactEntry(v)
}

// ArtifactListFromSpec converts the contract's ArtifactList to the use case's.
func ArtifactListFromSpec(v spec.ArtifactList) library.ArtifactList {
	return library.ArtifactList{
		Artifacts: mapSlice(v.Artifacts, ArtifactEntryFromSpec),
	}
}

// ArtifactListToSpec converts the use case's ArtifactList to the contract's.
func ArtifactListToSpec(v library.ArtifactList) spec.ArtifactList {
	return spec.ArtifactList{
		Artifacts: mapSlice(v.Artifacts, ArtifactEntryToSpec),
	}
}

// ArtifactUpdateFromSpec converts the contract's ArtifactUpdate to the use case's.
func ArtifactUpdateFromSpec(v spec.ArtifactUpdate) library.ArtifactUpdate {
	return library.ArtifactUpdate{
		ArtifactVersion: ArtifactVersionFromSpec(v.ArtifactVersion),
		Title:           v.Title,
		Text:            v.Text,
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
	return library.AskInput(v)
}

// AskInputToSpec converts the use case's AskInput to the contract's.
func AskInputToSpec(v library.AskInput) spec.AskInput {
	return spec.AskInput(v)
}

// AskOutputFromSpec converts the contract's AskOutput to the use case's.
func AskOutputFromSpec(v spec.AskOutput) library.AskOutput {
	return library.AskOutput(v)
}

// AskOutputToSpec converts the use case's AskOutput to the contract's.
func AskOutputToSpec(v library.AskOutput) spec.AskOutput {
	return spec.AskOutput(v)
}

// AttachmentFromSpec converts the contract's Attachment to the use case's.
func AttachmentFromSpec(v spec.Attachment) library.AttachmentInput {
	return library.AttachmentInput(v)
}

// AttachmentToSpec converts the use case's Attachment to the contract's.
func AttachmentToSpec(v library.AttachmentInput) spec.Attachment {
	return spec.Attachment(v)
}

// AttachmentViewFromSpec converts the contract's AttachmentView to the use case's.
func AttachmentViewFromSpec(v spec.AttachmentView) library.AttachmentView {
	return library.AttachmentView(v)
}

// AttachmentViewToSpec converts the use case's AttachmentView to the contract's.
func AttachmentViewToSpec(v library.AttachmentView) spec.AttachmentView {
	return spec.AttachmentView(v)
}

// DraftFromSpec converts the contract's Draft to the use case's.
func DraftFromSpec(v spec.Draft) library.DraftView {
	return library.DraftView(v)
}

// DraftToSpec converts the use case's Draft to the contract's.
func DraftToSpec(v library.DraftView) spec.Draft {
	return spec.Draft(v)
}

// DraftInputFromSpec converts the contract's DraftInput to the use case's.
func DraftInputFromSpec(v spec.DraftInput) library.DraftInput {
	return library.DraftInput(v)
}

// DraftInputToSpec converts the use case's DraftInput to the contract's.
func DraftInputToSpec(v library.DraftInput) spec.DraftInput {
	return spec.DraftInput(v)
}

// DraftListFromSpec converts the contract's DraftList to the use case's.
func DraftListFromSpec(v spec.DraftList) library.DraftList {
	return library.DraftList{
		Drafts: mapSlice(v.Drafts, DraftSummaryFromSpec),
	}
}

// DraftListToSpec converts the use case's DraftList to the contract's.
func DraftListToSpec(v library.DraftList) spec.DraftList {
	return spec.DraftList{
		Drafts: mapSlice(v.Drafts, DraftSummaryToSpec),
	}
}

// DraftOutputFromSpec converts the contract's DraftOutput to the use case's.
func DraftOutputFromSpec(v spec.DraftOutput) library.DraftOutput {
	return library.DraftOutput(v)
}

// DraftOutputToSpec converts the use case's DraftOutput to the contract's.
func DraftOutputToSpec(v library.DraftOutput) spec.DraftOutput {
	return spec.DraftOutput(v)
}

// DraftSummaryFromSpec converts the contract's DraftSummary to the use case's.
func DraftSummaryFromSpec(v spec.DraftSummary) library.DraftSummary {
	return library.DraftSummary(v)
}

// DraftSummaryToSpec converts the use case's DraftSummary to the contract's.
func DraftSummaryToSpec(v library.DraftSummary) spec.DraftSummary {
	return spec.DraftSummary(v)
}

// FileOriginFromSpec converts the contract's FileOrigin to the use case's.
func FileOriginFromSpec(v spec.FileOrigin) library.FileOrigin {
	return library.FileOrigin(v)
}

// FileOriginToSpec converts the use case's FileOrigin to the contract's.
func FileOriginToSpec(v library.FileOrigin) spec.FileOrigin {
	return spec.FileOrigin(v)
}

// LibraryCountsFromSpec converts the contract's LibraryCounts to the use case's.
func LibraryCountsFromSpec(v spec.LibraryCounts) library.LibraryCounts {
	return library.LibraryCounts{
		Total:    v.Total,
		Matching: v.Matching,
		NeedsYou: v.NeedsYou,
		Starred:  v.Starred,
		Machines: mapSlice(v.Machines, LibraryGroupCountFromSpec),
		Authors:  mapSlice(v.Authors, LibraryGroupCountFromSpec),
	}
}

// LibraryCountsToSpec converts the use case's LibraryCounts to the contract's.
func LibraryCountsToSpec(v library.LibraryCounts) spec.LibraryCounts {
	return spec.LibraryCounts{
		Total:    v.Total,
		Matching: v.Matching,
		NeedsYou: v.NeedsYou,
		Starred:  v.Starred,
		Machines: mapSlice(v.Machines, LibraryGroupCountToSpec),
		Authors:  mapSlice(v.Authors, LibraryGroupCountToSpec),
	}
}

// LibraryGroupCountFromSpec converts the contract's LibraryGroupCount to the use case's.
func LibraryGroupCountFromSpec(v spec.LibraryGroupCount) library.LibraryGroupCount {
	return library.LibraryGroupCount(v)
}

// LibraryGroupCountToSpec converts the use case's LibraryGroupCount to the contract's.
func LibraryGroupCountToSpec(v library.LibraryGroupCount) spec.LibraryGroupCount {
	return spec.LibraryGroupCount(v)
}

// LibraryGroupsFromSpec converts the contract's LibraryGroups to the use case's.
func LibraryGroupsFromSpec(v spec.LibraryGroups) library.LibraryGroups {
	return library.LibraryGroups(v)
}

// LibraryGroupsToSpec converts the use case's LibraryGroups to the contract's.
func LibraryGroupsToSpec(v library.LibraryGroups) spec.LibraryGroups {
	return spec.LibraryGroups(v)
}

// LibraryItemFromSpec converts the contract's LibraryItem to the use case's.
func LibraryItemFromSpec(v spec.LibraryItem) library.LibraryItem {
	return library.LibraryItem{
		ThreadSummary: ThreadSummaryFromSpec(v.ThreadSummary),
		MachineID:     v.MachineID,
		SessionID:     v.SessionID,
		Repo:          v.Repo,
		Author:        v.Author,
		Starred:       v.Starred,
		NeedsYou:      v.NeedsYou,
		Groups:        LibraryGroupsFromSpec(v.Groups),
	}
}

// LibraryItemToSpec converts the use case's LibraryItem to the contract's.
func LibraryItemToSpec(v library.LibraryItem) spec.LibraryItem {
	return spec.LibraryItem{
		ThreadSummary: ThreadSummaryToSpec(v.ThreadSummary),
		MachineID:     v.MachineID,
		SessionID:     v.SessionID,
		Repo:          v.Repo,
		Author:        v.Author,
		Starred:       v.Starred,
		NeedsYou:      v.NeedsYou,
		Groups:        LibraryGroupsToSpec(v.Groups),
	}
}

// LibraryPageFromSpec converts the contract's LibraryPage to the use case's.
func LibraryPageFromSpec(v spec.LibraryPage) library.LibraryPage {
	return library.LibraryPage{
		Items:  mapSlice(v.Items, LibraryItemFromSpec),
		Next:   v.Next,
		Counts: mapPtr(v.Counts, LibraryCountsFromSpec),
		AsOf:   v.AsOf,
	}
}

// LibraryPageToSpec converts the use case's LibraryPage to the contract's.
func LibraryPageToSpec(v library.LibraryPage) spec.LibraryPage {
	return spec.LibraryPage{
		Items:  mapSlice(v.Items, LibraryItemToSpec),
		Next:   v.Next,
		Counts: mapPtr(v.Counts, LibraryCountsToSpec),
		AsOf:   v.AsOf,
	}
}

// LibraryQueryFromSpec converts the contract's LibraryQuery to the use case's.
func LibraryQueryFromSpec(v spec.LibraryQuery) library.LibraryQuery {
	return library.LibraryQuery(v)
}

// LibraryQueryToSpec converts the use case's LibraryQuery to the contract's.
func LibraryQueryToSpec(v library.LibraryQuery) spec.LibraryQuery {
	return spec.LibraryQuery(v)
}

// PostViewFromSpec converts the contract's PostView to the use case's.
func PostViewFromSpec(v spec.PostView) library.PostView {
	return library.PostView{
		ID:          v.ID,
		Seq:         v.Seq,
		Title:       v.Title,
		Summary:     v.Summary,
		SummaryHTML: v.SummaryHTML,
		Attachments: mapSlice(v.Attachments, AttachmentViewFromSpec),
		CreatedAt:   v.CreatedAt,
	}
}

// PostViewToSpec converts the use case's PostView to the contract's.
func PostViewToSpec(v library.PostView) spec.PostView {
	return spec.PostView{
		ID:          v.ID,
		Seq:         v.Seq,
		Title:       v.Title,
		Summary:     v.Summary,
		SummaryHTML: v.SummaryHTML,
		Attachments: mapSlice(v.Attachments, AttachmentViewToSpec),
		CreatedAt:   v.CreatedAt,
	}
}

// PublishOutputFromSpec converts the contract's PublishOutput to the use case's.
func PublishOutputFromSpec(v spec.PublishOutput) library.PublishOutput {
	return library.PublishOutput(v)
}

// PublishOutputToSpec converts the use case's PublishOutput to the contract's.
func PublishOutputToSpec(v library.PublishOutput) spec.PublishOutput {
	return spec.PublishOutput(v)
}

// QuestionViewFromSpec converts the contract's QuestionView to the use case's.
func QuestionViewFromSpec(v spec.QuestionView) library.QuestionView {
	return library.QuestionView(v)
}

// QuestionViewToSpec converts the use case's QuestionView to the contract's.
func QuestionViewToSpec(v library.QuestionView) spec.QuestionView {
	return spec.QuestionView(v)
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
	}
}

// ReplyInputToSpec converts the use case's ReplyInput to the contract's.
func ReplyInputToSpec(v library.ReplyInput) spec.ReplyInput {
	return spec.ReplyInput{
		PostID:    v.PostID,
		Kind:      v.Kind,
		Text:      v.Text,
		Verdict:   v.Verdict,
		Spot:      mapPtr(v.Spot, SpotToSpec),
		Files:     v.Files,
		Extra:     v.Extra,
		Artifacts: v.Artifacts,
	}
}

// ReplyOutputFromSpec converts the contract's ReplyOutput to the use case's.
func ReplyOutputFromSpec(v spec.ReplyOutput) library.ReplyOutput {
	return library.ReplyOutput(v)
}

// ReplyOutputToSpec converts the use case's ReplyOutput to the contract's.
func ReplyOutputToSpec(v library.ReplyOutput) spec.ReplyOutput {
	return spec.ReplyOutput(v)
}

// ReplyViewFromSpec converts the contract's ReplyView to the use case's.
func ReplyViewFromSpec(v spec.ReplyView) library.ReplyView {
	return library.ReplyView{
		Response:     ResponseFromSpec(v.Response),
		AgentReply:   v.AgentReply,
		AgentReplyAt: v.AgentReplyAt,
		Delivered:    v.Delivered,
	}
}

// ReplyViewToSpec converts the use case's ReplyView to the contract's.
func ReplyViewToSpec(v library.ReplyView) spec.ReplyView {
	return spec.ReplyView{
		Response:     ResponseToSpec(v.Response),
		AgentReply:   v.AgentReply,
		AgentReplyAt: v.AgentReplyAt,
		Delivered:    v.Delivered,
	}
}

// ResponseFromSpec converts the contract's Response to the use case's.
func ResponseFromSpec(v spec.Response) library.Response {
	return library.Response{
		ID:         v.ID,
		Kind:       v.Kind,
		ThreadID:   v.ThreadID,
		PostID:     v.PostID,
		QuestionID: v.QuestionID,
		Question:   v.Question,
		Choice:     v.Choice,
		Text:       v.Text,
		Verdict:    v.Verdict,
		Spot:       mapPtr(v.Spot, SpotFromSpec),
		Files:      mapSlice(v.Files, ResponseFileFromSpec),
		Extra:      v.Extra,
		Artifacts:  v.Artifacts,
		CreatedAt:  v.CreatedAt,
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
		Choice:     v.Choice,
		Text:       v.Text,
		Verdict:    v.Verdict,
		Spot:       mapPtr(v.Spot, SpotToSpec),
		Files:      mapSlice(v.Files, ResponseFileToSpec),
		Extra:      v.Extra,
		Artifacts:  v.Artifacts,
		CreatedAt:  v.CreatedAt,
	}
}

// ResponseFileFromSpec converts the contract's ResponseFile to the use case's.
func ResponseFileFromSpec(v spec.ResponseFile) library.ResponseFile {
	return library.ResponseFile(v)
}

// ResponseFileToSpec converts the use case's ResponseFile to the contract's.
func ResponseFileToSpec(v library.ResponseFile) spec.ResponseFile {
	return spec.ResponseFile(v)
}

// ResponsesOutputFromSpec converts the contract's ResponsesOutput to the use case's.
func ResponsesOutputFromSpec(v spec.ResponsesOutput) library.ResponsesOutput {
	return library.ResponsesOutput{
		NextStep: v.NextStep,
		Items:    mapSlice(v.Items, ResponseFromSpec),
		Updates:  mapSlice(v.Updates, ArtifactUpdateFromSpec),
		Cursor:   v.Cursor,
	}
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

// RetentionFromSpec converts the contract's Retention to the use case's.
func RetentionFromSpec(v spec.Retention) library.RetentionSetting {
	return library.RetentionSetting(v)
}

// RetentionToSpec converts the use case's Retention to the contract's.
func RetentionToSpec(v library.RetentionSetting) spec.Retention {
	return spec.Retention(v)
}

// ShowInputFromSpec converts the contract's ShowInput to the use case's.
func ShowInputFromSpec(v spec.ShowInput) library.ShowInput {
	return library.ShowInput{
		ThreadID:    v.ThreadID,
		NewThread:   v.NewThread,
		Title:       v.Title,
		Summary:     v.Summary,
		Notify:      v.Notify,
		RetryID:     v.RetryID,
		Attachments: mapSlice(v.Attachments, AttachmentFromSpec),
		Review:      v.Review,
	}
}

// ShowInputToSpec converts the use case's ShowInput to the contract's.
func ShowInputToSpec(v library.ShowInput) spec.ShowInput {
	return spec.ShowInput{
		ThreadID:    v.ThreadID,
		NewThread:   v.NewThread,
		Title:       v.Title,
		Summary:     v.Summary,
		Notify:      v.Notify,
		RetryID:     v.RetryID,
		Attachments: mapSlice(v.Attachments, AttachmentToSpec),
		Review:      v.Review,
	}
}

// ShowOutputFromSpec converts the contract's ShowOutput to the use case's.
func ShowOutputFromSpec(v spec.ShowOutput) library.ShowOutput {
	return library.ShowOutput(v)
}

// ShowOutputToSpec converts the use case's ShowOutput to the contract's.
func ShowOutputToSpec(v library.ShowOutput) spec.ShowOutput {
	return spec.ShowOutput(v)
}

// SpotFromSpec converts the contract's Spot to the use case's.
func SpotFromSpec(v spec.Spot) library.Spot {
	return library.Spot(v)
}

// SpotToSpec converts the use case's Spot to the contract's.
func SpotToSpec(v library.Spot) spec.Spot {
	return spec.Spot(v)
}

// ThreadListFromSpec converts the contract's ThreadList to the use case's.
func ThreadListFromSpec(v spec.ThreadList) library.ThreadList {
	return library.ThreadList{
		Threads: mapSlice(v.Threads, ThreadSummaryFromSpec),
	}
}

// ThreadListToSpec converts the use case's ThreadList to the contract's.
func ThreadListToSpec(v library.ThreadList) spec.ThreadList {
	return spec.ThreadList{
		Threads: mapSlice(v.Threads, ThreadSummaryToSpec),
	}
}

// ThreadSummaryFromSpec converts the contract's ThreadSummary to the use case's.
func ThreadSummaryFromSpec(v spec.ThreadSummary) library.ThreadSummary {
	return library.ThreadSummary(v)
}

// ThreadSummaryToSpec converts the use case's ThreadSummary to the contract's.
func ThreadSummaryToSpec(v library.ThreadSummary) spec.ThreadSummary {
	return spec.ThreadSummary(v)
}

// ThreadViewFromSpec converts the contract's ThreadView to the use case's.
func ThreadViewFromSpec(v spec.ThreadView) library.ThreadView {
	return library.ThreadView{
		Thread:    ThreadSummaryFromSpec(v.Thread),
		Posts:     mapSlice(v.Posts, PostViewFromSpec),
		Questions: mapSlice(v.Questions, QuestionViewFromSpec),
		Replies:   mapSlice(v.Replies, ReplyViewFromSpec),
		Origin:    mapPtr(v.Origin, FileOriginFromSpec),
	}
}

// ThreadViewToSpec converts the use case's ThreadView to the contract's.
func ThreadViewToSpec(v library.ThreadView) spec.ThreadView {
	return spec.ThreadView{
		Thread:    ThreadSummaryToSpec(v.Thread),
		Posts:     mapSlice(v.Posts, PostViewToSpec),
		Questions: mapSlice(v.Questions, QuestionViewToSpec),
		Replies:   mapSlice(v.Replies, ReplyViewToSpec),
		Origin:    mapPtr(v.Origin, FileOriginToSpec),
	}
}

// UploadArtifactInputFromSpec converts the contract's UploadArtifactInput to the use case's.
func UploadArtifactInputFromSpec(v spec.UploadArtifactInput) library.UploadArtifactInput {
	return library.UploadArtifactInput(v)
}

// UploadArtifactInputToSpec converts the use case's UploadArtifactInput to the contract's.
func UploadArtifactInputToSpec(v library.UploadArtifactInput) spec.UploadArtifactInput {
	return spec.UploadArtifactInput(v)
}

// WaitOutputFromSpec converts the contract's WaitOutput to the use case's.
func WaitOutputFromSpec(v spec.WaitOutput) library.WaitOutput {
	return library.WaitOutput{
		QuestionID: v.QuestionID,
		Status:     v.Status,
		Answer:     mapPtr(v.Answer, ResponseFromSpec),
		ReplacedBy: v.ReplacedBy,
	}
}

// WaitOutputToSpec converts the use case's WaitOutput to the contract's.
func WaitOutputToSpec(v library.WaitOutput) spec.WaitOutput {
	return spec.WaitOutput{
		QuestionID: v.QuestionID,
		Status:     v.Status,
		Answer:     mapPtr(v.Answer, ResponseToSpec),
		ReplacedBy: v.ReplacedBy,
	}
}
