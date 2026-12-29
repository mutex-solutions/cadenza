package specmap

import (
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// ShareHostInputFromSpec converts the contract's ShareHostInput to the use case's.
func ShareHostInputFromSpec(v spec.ShareHostInput) sharing.ShareHostInput {
	return sharing.ShareHostInput(v)
}

// ShareHostSettingsFromSpec converts the contract's ShareHostSettings to the use case's.
func ShareHostSettingsFromSpec(v spec.ShareHostSettings) sharing.ShareHostSettings {
	return sharing.ShareHostSettings(v)
}

// ShareHostToSpec converts the use case's ShareHost to the contract's.
func ShareHostToSpec(v sharing.ShareHost) spec.ShareHost {
	return spec.ShareHost{Here: v.Here, ID: v.ID, Name: v.Name, URL: v.URL, AgentsMayPublish: v.AgentsMayPublish, Publishes: v.Publishes,
		Disconnected: v.Disconnected, Copies: mapSlice(v.Copies, SentCopyToSpec), CreatedAt: v.CreatedAt}
}

// ShareHostListToSpec converts the use case's ShareHostList to the contract's.
func ShareHostListToSpec(v sharing.ShareHostList) spec.ShareHostList {
	return spec.ShareHostList{Hosts: mapSlice(v.Hosts, ShareHostToSpec)}
}

// AgentHostListToSpec converts the use case's AgentHostList to the contract's.
func AgentHostListToSpec(v sharing.AgentHostList) spec.AgentHostList {
	return spec.AgentHostList{Hosts: mapSlice(v.Hosts, func(h sharing.AgentHost) spec.AgentHost { return spec.AgentHost(h) })}
}

// HostKeyListToSpec converts the use case's HostKeyList to the contract's.
func HostKeyListToSpec(v sharing.HostKeyList) spec.HostKeyList {
	return spec.HostKeyList{Keys: mapSlice(v.Keys, func(k sharing.HostKeyView) spec.HostKey { return spec.HostKey(k) })}
}

// HostKeyToSpec converts the use case's HostKeyView to the contract's.
func HostKeyToSpec(v sharing.HostKeyView) spec.HostKey { return spec.HostKey(v) }

// HostKeyOutputToSpec converts the use case's HostKeyOutput to the contract's.
func HostKeyOutputToSpec(v sharing.HostKeyOutput) spec.HostKeyOutput {
	return spec.HostKeyOutput(v)
}

// SentCopyToSpec converts the use case's SentCopy to the contract's.
func SentCopyToSpec(v sharing.SentCopy) spec.SentCopy {
	return spec.SentCopy(v)
}

// SentCopyListToSpec converts the use case's SentCopyList to the contract's.
func SentCopyListToSpec(v sharing.SentCopyList) spec.SentCopyList {
	return spec.SentCopyList{Copies: mapSlice(v.Copies, SentCopyToSpec), Left: (*spec.SendsLeft)(v.Left)}
}

// AgentPublishingToSpec converts the use case's AgentPublishing to the contract's.
func AgentPublishingToSpec(v sharing.AgentPublishing) spec.AgentPublishing {
	return spec.AgentPublishing{On: v.On, Notice: v.Notice,
		Hosts: mapSlice(v.Hosts, func(h sharing.AgentPublishingHost) spec.AgentPublishingHost { return spec.AgentPublishingHost(h) })}
}

// PublishInputFromSpec converts the contract's PublishInput to the use case's.
func PublishInputFromSpec(v spec.PublishInput) sharing.PublishInput {
	return sharing.PublishInput(v)
}

// CopySetInputFromSpec converts the contract's CopySetInput to the use case's.
func CopySetInputFromSpec(v spec.CopySetInput) sharing.CopySetInput { return sharing.CopySetInput(v) }

// IncomingCopySetFromSpec converts the contract's IncomingCopySet to the use case's.
func IncomingCopySetFromSpec(v spec.IncomingCopySet) sharing.IncomingCopySet {
	return sharing.IncomingCopySet(v)
}

// PageTellInputFromSpec converts the contract's PageTellInput to the use case's.
func PageTellInputFromSpec(v spec.PageTellInput) sharing.PageTellInput {
	return sharing.PageTellInput(v)
}

// PageToldToSpec converts the use case's PageTold to the contract's.
func PageToldToSpec(v sharing.PageTold) spec.PageTold {
	return spec.PageTold{To: v.To, State: v.State, NoMail: v.NoMail}
}

// SendInputFromSpec converts the contract's SendInput to the use case's.
func SendInputFromSpec(v spec.SendInput) sharing.SendInput {
	return sharing.SendInput(v)
}

// CopyContentToSpec converts the use case's CopyContent to the contract's.
func CopyContentToSpec(v sharing.CopyContent) spec.CopyContent {
	return spec.CopyContent{Title: v.Title, Kind: v.Kind, Version: v.Version, Summary: v.Summary,
		Post: PostViewToSpec(v.Post)}
}

// CopyContentFromSpec converts the contract's CopyContent to the use case's.
func CopyContentFromSpec(v spec.CopyContent) sharing.CopyContent {
	return sharing.CopyContent{Title: v.Title, Kind: v.Kind, Version: v.Version, Summary: v.Summary,
		Post: PostViewFromSpec(v.Post)}
}

// IncomingCopyFromSpec converts the contract's IncomingCopy to the use case's.
func IncomingCopyFromSpec(v spec.IncomingCopy) sharing.IncomingCopy {
	return sharing.IncomingCopy{ID: v.ID, Audience: v.Audience, To: v.To, Content: CopyContentFromSpec(v.Content),
		Origin: sharing.CopyOrigin{Source: v.Origin.Source, ArtifactID: v.Origin.ArtifactID, Version: v.Origin.Version, At: v.Origin.At}, EndsAt: v.EndsAt, EndsInDays: v.EndsInDays, As: v.As, OnePerson: v.OnePerson}
}

// IncomingUploadToSpec converts the use case's IncomingUploadOutput to the contract's.
func IncomingUploadToSpec(v sharing.IncomingUploadOutput) spec.UploadResponse {
	out := UploadResponseToSpec(v.UploadResponse)
	out.KeepsIDs, out.SetsPages, out.TellsPeople, out.MatchesEmail = v.KeepsIDs, v.Can.SetPages, v.Can.Tell, v.Can.MatchEmail
	out.Templates = v.Can.Templates
	out.Drawings = v.Can.Drawings
	out.NoMail, out.CopyLinks = v.Can.NoMail, v.Can.CopyLinks
	return out
}

// IncomingCopyOutputToSpec converts the use case's IncomingCopyOutput to the contract's.
func IncomingCopyOutputToSpec(v sharing.IncomingCopyOutput) spec.IncomingCopyOutput {
	return spec.IncomingCopyOutput(v)
}

// PersonToSpec converts the use case's Person to the contract's.
func PersonToSpec(v sharing.Person) spec.Person {
	return spec.Person(v)
}

// SharedItemToSpec converts the use case's SharedItem to the contract's.
func SharedItemToSpec(v sharing.SharedItem) spec.SharedItem {
	return spec.SharedItem{What: v.What, ID: v.ID, From: PersonToSpec(v.From), State: v.State, Kind: v.Kind, Role: v.Role, LinkRole: v.LinkRole, Title: v.Title, Version: v.Version,
		Link: v.Link, CreatedAt: v.CreatedAt, UpdatedAt: v.UpdatedAt}
}

// SharedListToSpec converts the use case's SharedList to the contract's.
func SharedListToSpec(v sharing.SharedList) spec.SharedList {
	return spec.SharedList{Items: mapSlice(v.Items, SharedItemToSpec)}
}

// SharedCopyToSpec converts the use case's SharedCopy to the contract's.
func SharedCopyToSpec(v sharing.SharedCopy) spec.SharedCopy {
	return spec.SharedCopy{Item: SharedItemToSpec(v.Item), Content: CopyContentToSpec(v.Content), Origin: spec.CopyOrigin{Source: v.Origin.Source, ArtifactID: v.Origin.ArtifactID, Version: v.Origin.Version, At: v.Origin.At}}
}

// ShareTitleToSpec converts the use case's ShareTitle to the contract's.
func ShareTitleToSpec(v sharing.ShareTitle) spec.ShareTitle {
	return spec.ShareTitle(v)
}

// PeopleSettingsToSpec converts the use case's PeopleSettings to the contract's.
func PeopleSettingsToSpec(v sharing.PeopleSettings) spec.PeopleSettings {
	return spec.PeopleSettings{Handle: v.Handle, Name: v.Name, Email: v.Email, WhoCanSend: v.WhoCanSend,
		Contacts: mapSlice(v.Contacts, PersonToSpec), Blocked: mapSlice(v.Blocked, PersonToSpec), SentTo: mapSlice(v.SentTo, PersonToSpec),
		PeopleField: v.PeopleField, Suggested: v.Suggested, SuggestedFrom: v.SuggestedFrom, AskHandle: v.AskHandle, HandleChangeAt: v.HandleChangeAt,
		OldHandles: mapSlice(v.OldHandles, func(o sharing.OldHandle) spec.OldHandle { return spec.OldHandle(o) }), HandleTaken: v.HandleTaken}
}

// PeopleInputFromSpec converts the contract's PeopleInput to the use case's.
func PeopleInputFromSpec(v spec.PeopleInput) sharing.PeopleInput {
	return sharing.PeopleInput(v)
}

// PersonPageToSpec converts the use case's PersonPage to the contract's.
func PersonPageToSpec(v sharing.PersonPage) spec.PersonPage {
	return spec.PersonPage{Person: PersonToSpec(v.Person), Sent: mapSlice(v.Sent, SentCopyToSpec),
		Received: mapSlice(v.Received, SharedItemToSpec), Always: v.Always, Blocked: v.Blocked}
}

// AgentShareInputFromSpec converts the contract's AgentShareInput to the use case's.
func AgentShareInputFromSpec(v spec.AgentShareInput) sharing.AgentShareInput {
	return sharing.AgentShareInput(v)
}

// AgentShareOutputToSpec converts the use case's AgentShareOutput to the contract's.
func AgentShareOutputToSpec(v sharing.AgentShareOutput) spec.AgentShareOutput {
	return spec.AgentShareOutput(v)
}

// PublishRequestListToSpec converts the use case's PublishRequestList to the contract's.
func PublishRequestListToSpec(v sharing.PublishRequestList) spec.PublishRequestList {
	return spec.PublishRequestList{Requests: mapSlice(v.Requests,
		func(r sharing.PublishRequestView) spec.PublishRequest { return spec.PublishRequest(r) })}
}

// PeopleFoundToSpec converts the use case's PeopleFound to the contract's.
func PeopleFoundToSpec(v sharing.PeopleFound) spec.PeopleFound {
	return spec.PeopleFound{People: mapSlice(v.People, func(p sharing.FoundPerson) spec.FoundPerson { return spec.FoundPerson(p) })}
}

// SourceHandleToSpec converts the use case's SourceHandle to the contract's.
func SourceHandleToSpec(v sharing.SourceHandle) spec.SourceHandle { return spec.SourceHandle(v) }
