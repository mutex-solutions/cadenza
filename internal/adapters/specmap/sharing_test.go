package specmap

import (
	"encoding/json"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// The use case keeps the contract's values: they are stored and sent
// between servers.
func TestSharingValuesMatchTheContract(t *testing.T) {
	pairs := map[string][2]any{
		"audience":   {sharingdomain.AudiencePerson, spec.AudiencePerson},
		"public":     {sharingdomain.AudiencePublic, spec.AudiencePublic},
		"sync":       {sharingdomain.SyncAuto, spec.SyncAuto},
		"opened":     {sharingdomain.CopyOpened, spec.CopyOpened},
		"invited":    {sharingdomain.CopyInvited, spec.CopyInvited},
		"request":    {sharingdomain.ShareRequest, spec.ShareRequest},
		"blocked":    {sharingdomain.ShareBlocked, spec.ShareBlocked},
		"always":     {sharingdomain.ShareAcceptAlways, spec.ShareAcceptAlways},
		"block":      {sharingdomain.ShareBlock, spec.ShareBlock},
		"contacts":   {sharingdomain.SendersContacts, spec.SendersContacts},
		"waiting":    {sharingdomain.ShareWaiting, spec.ShareWaiting},
		"deny":       {sharingdomain.PublishDeny, spec.PublishDeny},
		"dest":       {sharingdomain.DestPerson, spec.DestPerson},
		"per hour":   {sharingdomain.SendsPerHour, spec.SendsPerHour},
		"links":      {sharingdomain.AgentLinksPerHour, spec.AgentLinksPerHour},
		"per day":    {sharingdomain.InvitesPerDay, spec.InvitesPerDay},
		"days":       {sharingdomain.InviteDays, spec.InviteDays},
		"shared":     {eventlogdomain.EventCopyShared, spec.EventCopyShared},
		"requested":  {sharingdomain.EventShareRequested, spec.EventShareRequested},
		"pub asked":  {eventlogdomain.EventPublishRequested, spec.EventPublishRequested},
		"pub answer": {sharingdomain.EventPublishDecided, spec.EventPublishDecided},
		"pub change": {sharingdomain.EventPublishChanged, spec.EventPublishChanged},
		"changed":    {sharingdomain.EventCopyChanged, spec.EventCopyChanged},
		"decided":    {sharingdomain.EventShareDecided, spec.EventShareDecided},
		"taken back": {sharingdomain.EventCopyTakenBack, spec.EventCopyTakenBack},
		"admin":      {sharingdomain.EventSharedChanged, spec.EventSharedChanged},
	}
	for name, p := range pairs {
		if p[0] != p[1] {
			t.Errorf("%s: %v here, %v in the contract", name, p[0], p[1])
		}
	}
}

// A copy another server sends maps to the use case and back unchanged, so
// what one server sends is what the other reads.
func TestIncomingCopyRoundTrips(t *testing.T) {
	in := spec.IncomingCopy{Audience: spec.AudiencePerson, To: "@bao",
		Content: spec.CopyContent{Title: "Plan", Kind: "post", Version: 2, Summary: "**x**",
			Post: spec.PostView{ID: "p", Seq: 2, Summary: "**x**", Lang: "vi", Attachments: []spec.AttachmentView{
				{Index: 0, File: &media.FileRef{SHA256: "ab", Size: 1, Type: "image/png", Name: "a.png"}},
				{Index: 1, Template: "ui-change", Version: 1, Data: json.RawMessage(`{"a":1}`)}}}},
		Origin: spec.CopyOrigin{Source: "https://a.test", ArtifactID: "t_1", Version: 2, At: 5}}
	uc := IncomingCopyFromSpec(in)
	ucJSON, _ := json.Marshal(uc)
	specJSON, _ := json.Marshal(in)
	if string(ucJSON) != string(specJSON) {
		t.Fatalf("the use case's JSON differs:\n%s\n%s", ucJSON, specJSON)
	}
	back := spec.SharedCopy{Content: in.Content, Origin: in.Origin, Item: spec.SharedItem{From: spec.Person{}}}
	got := SharedCopyToSpec(sharing.SharedCopy{Content: uc.Content, Origin: uc.Origin})
	a, _ := json.Marshal(got)
	b, _ := json.Marshal(back)
	if string(a) != string(b) {
		t.Fatalf("back to the contract:\n%s\n%s", a, b)
	}
}

// Lists keep their element fields and stay lists when empty.
func TestSharingListsMap(t *testing.T) {
	if !ShareHostToSpec(sharing.ShareHost{Here: true}).Here {
		t.Fatal("lost the source's own share host")
	}
	hosts := ShareHostListToSpec(sharing.ShareHostList{Hosts: []sharing.ShareHost{{ID: "h", Copies: []sharing.SentCopy{}}}})
	if b, _ := json.Marshal(hosts); string(b) != `{"hosts":[{"id":"h","name":"","url":"","agents_may_publish":false,"publishes":false,"copies":[],"created_at":0}]}` {
		t.Fatalf("hosts %s", b)
	}
	page := PersonPageToSpec(sharing.PersonPage{Person: sharing.Person{ID: "p", Handle: "bao"}, Sent: []sharing.SentCopy{{ID: "s"}},
		Received: []sharing.SharedItem{{ID: "c", From: sharing.Person{Handle: "bao"}}}, Always: true})
	if page.Sent[0].ID != "s" || page.Received[0].From.Handle != "bao" || !page.Always {
		t.Fatalf("person page %+v", page)
	}
	people := PeopleSettingsToSpec(sharing.PeopleSettings{Handle: "mai", Contacts: []sharing.Person{{ID: "b"}}, Blocked: []sharing.Person{}})
	if people.Contacts[0].ID != "b" || people.Blocked == nil {
		t.Fatalf("people %+v", people)
	}
	reqs := PublishRequestListToSpec(sharing.PublishRequestList{Requests: []sharing.PublishRequestView{{ID: "r", Dest: spec.DestHost}}})
	keys := HostKeyListToSpec(sharing.HostKeyList{Keys: []sharing.HostKeyView{{ID: "k"}}})
	agents := AgentHostListToSpec(sharing.AgentHostList{Hosts: []sharing.AgentHost{{Name: "Mutex"}}})
	shared := SharedListToSpec(sharing.SharedList{Items: []sharing.SharedItem{{ID: "c"}}})
	copies := SentCopyListToSpec(sharing.SentCopyList{Copies: []sharing.SentCopy{{ID: "s"}}})
	if reqs.Requests[0].ID != "r" || keys.Keys[0].ID != "k" || agents.Hosts[0].Name != "Mutex" || shared.Items[0].ID != "c" || copies.Copies[0].ID != "s" {
		t.Fatal("a list lost its items")
	}
}
