package storetest

import (
	"math"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

func testLibraryMentions(t *testing.T, s Store) {
	withAccounts(t, s)
	machine, session := seed(t, s)
	th := library.NewThread(library.Actor{Owner: owner, MachineID: machine, SessionID: session}, "Plan", t0)
	must(t, s.Library().CreateThread(ctx, th))
	r := s.Sharing()
	must(t, r.SaveProfile(ctx, handled(guest, "eve")))
	word := library.Mention{Owner: owner, ArtifactID: th.ID, By: librarydomain.ByAgent(session, owner), Handle: "eve", At: t0}
	m := sharing.Mention{Mention: word, Person: guest, State: "asked"}
	check := func(want int) {
		t.Helper()
		f := library.Filter{NeedsYou: true}
		rows, err := s.Library().LibraryPage(ctx, owner, library.PageQuery{Filter: f, Limit: 5})
		must(t, err)
		counts, err := s.Library().LibraryCounts(ctx, owner, f)
		must(t, err)
		c := library.FoldCounts(counts)
		sessions, err := s.Library().LibrarySessionCounts(ctx, owner, []string{session}, f)
		must(t, err)
		if len(rows) != want || want == 1 && !rows[0].NeedsYou || c.Matching != want || c.NeedsYou != want ||
			len(sessions) != 1 || sessions[0].NeedsYou != want {
			t.Fatalf("want %d needing review: rows=%d matching=%d needs=%d sessions=%+v", want, len(rows), c.Matching, c.NeedsYou, sessions)
		}
	}
	must(t, r.StoreMention(ctx, m))
	check(1)
	must(t, r.SaveProfile(ctx, handled(guest, "eve2")))
	check(0)
	must(t, r.SaveProfile(ctx, handled(guest, "eve")))
	check(1)
	must(t, r.AddBlock(ctx, guest, owner, t0))
	check(1) // the owner isn't told
	must(t, r.RemoveBlock(ctx, guest, owner))
	must(t, r.AddBlock(ctx, owner, guest, t0))
	check(0)
	must(t, r.RemoveBlock(ctx, owner, guest))
	must(t, r.SaveProfile(ctx, handled("o_third", "chi")))
	other := m
	other.Person, other.Handle = "o_third", "chi"
	must(t, r.StoreMention(ctx, other))
	check(1) // two people, still one artifact
	m.State = "refused"
	must(t, r.StoreMention(ctx, m))
	check(1)
	// An invited address beside the question changes nothing, also once it is
	// taken back; who came in by one is there by name.
	byMail := opened(owner, th.ID, other.Person)
	byMail.CameBy, byMail.LinkID = sharing.CameByEmail, "sl_mail"
	must(t, r.CreateMailedLink(ctx, sharing.MailedLink{ID: byMail.LinkID, Owner: owner, ArtifactID: th.ID, Role: "view", TokenHash: "h", AddressSealed: "a", SentToSealed: "s", CreatedAt: t0}))
	for _, state := range []string{librarydomain.ShareInvited, librarydomain.ShareDeclined, librarydomain.ShareRemoved} {
		byMail.State = state
		must(t, r.PutSharePerson(ctx, byMail))
		check(1)
	}
	must(t, r.UseMailedLink(ctx, byMail.LinkID, other.Person, t0))
	check(0)
	must(t, r.SaveSharePerson(ctx, opened(owner, th.ID, other.Person)))
	check(0)
}

func testMentions(t *testing.T, s Store) {
	withAccounts(t, s)
	w := newAgentWork(t, s, "Plan", false)
	r := s.Sharing()
	checkAgentMentionTrace(t, s, w)
	old, err := s.Library().MentionPreviousPost(ctx, &library.Post{Owner: owner, ThreadID: w.thread, Seq: 2})
	must(t, err)
	if old == nil || old.ID != w.post {
		t.Fatalf("previous version: %+v", old)
	}
	word := library.Mention{Owner: owner, ArtifactID: w.thread, Place: w.post, By: library.ByPerson(owner), Handle: "eve", Excerpt: "Hi @eve", At: t0}
	must(t, s.Library().QueueMention(ctx, word)) // no public name for the owner yet
	must(t, r.SaveProfile(ctx, handled(owner, "ana")))
	must(t, s.Library().QueueMention(ctx, word))
	must(t, r.SaveProfile(ctx, handled(guest, "eve")))
	must(t, s.Library().QueueMention(ctx, word))
	must(t, r.SaveProfile(ctx, handled(guest, "eve"))) // still the same handle
	pending, err := r.PendingMentions(ctx, sharing.MentionTurn{})
	must(t, err)
	if len(pending) != 2 || pending[0].Handle != "eve" {
		t.Fatalf("pending: %+v", pending)
	}
	for i, p := range pending {
		changed, err := r.MentionNameChanged(ctx, guest, p.NameSeq)
		must(t, err)
		if changed != (i == 0) {
			t.Errorf("changed after save %d: %v", i, changed)
		}
	}
	checkMentionOrder(t, r, pending)
	must(t, r.ForgetMention(ctx, pending[0].Seq))
	must(t, r.ExpireMentions(ctx, t0.Add(time.Second)))
	if jobs, err := r.PendingMentions(ctx, sharing.MentionTurn{}); err != nil || len(jobs) != 0 {
		t.Fatalf("expired: %+v %v", jobs, err)
	}
	checkMentionRows(t, s, word, pending[1].NameSeq)
	must(t, r.SaveProfile(ctx, handled(guest, "eve2")))
	if changed, err := r.MentionNameChanged(ctx, guest, pending[1].NameSeq); err != nil || !changed {
		t.Fatalf("renamed handle: %v %v", changed, err)
	}
}

func checkAgentMentionTrace(t *testing.T, s Store, w agentWork) {
	t.Helper()
	r := s.Sharing()
	for _, action := range []string{librarydomain.TraceMentionShared, librarydomain.TraceMentionDropped} {
		must(t, library.WriteTrace(ctx, r, library.TraceLine{Owner: owner, ArtifactID: w.thread, By: library.ByPerson(owner), Action: action, At: t0}))
	}
	lines, err := r.ListAgentTrace(ctx, owner, w.thread, math.MaxInt64, 1)
	must(t, err)
	if len(lines) != 1 || lines[0].Action != librarydomain.TraceMentionShared {
		t.Fatalf("agent trace: %+v", lines)
	}
}

func checkMentionOrder(t *testing.T, r sharing.MentionRepo, pending []sharing.PendingMention) {
	if got, err := r.ClaimMention(ctx, pending[1].Seq); err != nil || got {
		t.Fatalf("claimed a later mention before its predecessor: %v %v", got, err)
	}
	for _, want := range []bool{true, false} {
		got, err := r.ClaimMention(ctx, pending[0].Seq)
		must(t, err)
		if got != want {
			t.Errorf("claim %v want %v", got, want)
		}
	}
}

func checkMentionRows(t *testing.T, s Store, word library.Mention, before int64) {
	r := s.Sharing()
	m := sharing.Mention{Mention: word, Person: guest, State: "asked"}
	must(t, r.StoreMention(ctx, m))
	m.State = "shared"
	m.Excerpt = ""
	m.InvitedAt = t0
	must(t, r.StoreMention(ctx, m))
	rows, err := r.ListMentions(ctx, owner, word.ArtifactID)
	must(t, err)
	if len(rows) != 1 || rows[0].State != "shared" || rows[0].Excerpt != "" || !rows[0].InvitedAt.Equal(t0) {
		t.Fatalf("stored: %+v", rows)
	}
	checkMentionOriginal(t, s, word, before)
	if got, err := r.MentionLevel(ctx, owner); err != nil || got != "view" {
		t.Fatalf("default: %q %v", got, err)
	}
	must(t, r.SetMentionLevel(ctx, owner, "off", t0))
	if got, err := r.MentionLevel(ctx, owner); err != nil || got != "off" {
		t.Fatalf("changed: %q %v", got, err)
	}
}

func testMentionCleanup(t *testing.T, s Store) {
	withAccounts(t, s)
	w := newFileWorld(s)
	id, _ := w.artifact(t, w.stored(t, "a"))
	other, _ := w.artifact(t, w.stored(t, "b"))
	r := s.Sharing()
	must(t, r.SaveProfile(ctx, handled(owner, "ana")))
	must(t, r.SetMentionLevel(ctx, guest, "edit", t0))
	for _, artifact := range []string{id, other} {
		word := library.Mention{Owner: owner, ArtifactID: artifact, Place: "post", By: library.ByPerson(owner), Handle: "eve", At: t0}
		must(t, r.StoreMention(ctx, sharing.Mention{Mention: word, Person: guest, State: "asked"}))
		word.By = library.ByPerson(guest)
		word.Handle = "ana"
		must(t, s.Library().QueueMention(ctx, word))
	}
	must(t, w.lib.Delete(ctx, owner, id))
	jobs, err := r.PendingMentions(ctx, sharing.MentionTurn{})
	must(t, err)
	if len(jobs) != 1 || jobs[0].ArtifactID != other {
		t.Errorf("delete left %d queued mentions, want only the other artifact", len(jobs))
	}
	w.clock.Advance(library.DeleteGrace)
	w.sweep(t, 1)
	check := func(want int) {
		t.Helper()
		rows, err := r.ListMentions(ctx, owner, id)
		must(t, err)
		if len(rows) != 0 {
			t.Fatal("purged artifact kept mentions")
		}
		jobs, err := r.PendingMentions(ctx, sharing.MentionTurn{})
		must(t, err)
		rows, err = r.ListMentions(ctx, owner, other)
		must(t, err)
		if len(jobs) != want || len(rows) != want {
			t.Fatalf("jobs %d, mentions %d; want %d each", len(jobs), len(rows), want)
		}
	}
	check(1)
	_, err = s.Archive().DeleteAccount(ctx, account.Deletion{Owner: guest, Email: "eve@example.com", Role: account.RoleMember, Actor: guest, Log: account.Action{ID: "al_1", At: t0}})
	must(t, err)
	check(0)
	if got, err := r.MentionLevel(ctx, guest); err != nil || got != "view" {
		t.Fatalf("deleted account: %q %v", got, err)
	}
}

func testMentionDraft(t *testing.T, s Store) {
	withAccounts(t, s)
	w := newDraftWorld(t, s)
	r := s.Sharing()
	must(t, r.SaveProfile(ctx, handled(owner, "ana")))
	d, err := w.typed("", "first", 0)
	must(t, err)
	must(t, r.SaveProfile(ctx, handled(guest, "eve")))
	_, err = w.typed(d.ID, "@eve @chi", d.Revision)
	must(t, err)
	must(t, r.SaveProfile(ctx, handled("o_third", "chi")))
	w.restart()
	w.rest(library.KeepAfter)
	jobs, err := r.PendingMentions(ctx, sharing.MentionTurn{})
	must(t, err)
	if len(jobs) != 2 || jobs[0].NameSeq != jobs[1].NameSeq {
		t.Fatalf("draft jobs: %+v", jobs)
	}
	seq := jobs[0].NameSeq
	if changed, err := r.MentionNameChanged(ctx, guest, seq); err != nil || changed {
		t.Fatalf("name taken before edit: %v %v", changed, err)
	}
	if changed, err := r.MentionNameChanged(ctx, "o_third", seq); err != nil || !changed {
		t.Fatalf("name taken after edit: %v %v", changed, err)
	}
}

func testMentionCopy(t *testing.T, s Store) {
	withAccounts(t, s)
	r := s.Sharing()
	must(t, r.SaveProfile(ctx, handled(owner, "ana")))
	c, err := sharing.NewCopy(owner, sharingdomain.AudiencePerson, sharing.CopyContent{Title: "Note", Kind: "post", Version: 1}, sharing.CopyOrigin{ArtifactID: "note", Version: 1}, t0)
	must(t, err)
	must(t, r.CreateCopy(ctx, c))
	rc := sharingdomain.NewRecipient(c.ID, guest, sharingdomain.AsRequest, false, t0)
	must(t, r.CreateRecipient(ctx, rc))
	word := library.Mention{Owner: owner, Handle: "eve", At: t0}
	must(t, s.Library().QueueMention(ctx, word))
	must(t, rc.Decide(sharingdomain.ShareAcceptOnce, t0))
	must(t, r.UpdateRecipient(ctx, rc))
	must(t, s.Library().QueueMention(ctx, word))
	jobs, err := r.PendingMentions(ctx, sharing.MentionTurn{})
	must(t, err)
	if len(jobs) != 2 {
		t.Fatalf("queued %d names", len(jobs))
	}
	for i, job := range jobs {
		known, err := r.MentionStanding(ctx, owner, guest, job.NameSeq)
		must(t, err)
		if known.Known != (i == 1) {
			t.Errorf("known at save %d: %v", i, known)
		}
	}
}

// A copy sent to an address makes nobody known by name; the stop link in the
// email about a copy sent by @name changes nothing.
func testMentionMailedCopy(t *testing.T, s Store) {
	withAccounts(t, s)
	r := s.Sharing()
	must(t, r.SaveProfile(ctx, handled(owner, "ana")))
	must(t, r.SaveProfile(ctx, handled(guest, "eve")))
	for _, tc := range []struct {
		name  string
		known bool
		mail  func(copyID string) *sharingdomain.Invite
	}{
		{"address with an account", false, func(id string) *sharingdomain.Invite { return sharingdomain.NewAsked(owner, "eve@example.com", id, t0) }},
		{"address without one then", false, func(id string) *sharingdomain.Invite {
			i, _ := sharingdomain.NewInvite(owner, "eve@example.com", id, t0)
			return i
		}},
		{"name", true, func(id string) *sharingdomain.Invite {
			i, _ := sharingdomain.NewStopLink(owner, "eve@example.com", id, t0)
			return i
		}},
	} {
		c, err := sharing.NewCopy(owner, sharingdomain.AudiencePerson, sharing.CopyContent{Title: "Note", Kind: "post", Version: 1}, sharing.CopyOrigin{ArtifactID: "note", Version: 1}, t0)
		must(t, err)
		must(t, r.CreateCopy(ctx, c))
		must(t, r.CreateShareInvite(ctx, tc.mail(c.ID)))
		rc := sharingdomain.NewRecipient(c.ID, guest, sharingdomain.AsRequest, false, t0)
		must(t, r.CreateRecipient(ctx, rc))
		must(t, rc.Decide(sharingdomain.ShareAcceptOnce, t0))
		must(t, r.UpdateRecipient(ctx, rc))
		word := library.Mention{Owner: owner, ArtifactID: tc.name, Place: "post", By: librarydomain.ByAgent("writer", owner), Handle: "eve", At: t0}
		must(t, s.Library().QueueMention(ctx, word))
		got, err := r.AgentPostMentions(ctx, library.Actor{Owner: owner, SessionID: "writer"}, library.ShowOutput{ThreadID: tc.name, PostID: "post"})
		must(t, err)
		standing, err := r.MentionStanding(ctx, owner, guest, got[0].NameSeq)
		must(t, err)
		if (got[0].Recipient == guest) != tc.known || standing.Known != tc.known {
			t.Errorf("%s: recipient %q, standing %+v, want known %v", tc.name, got[0].Recipient, standing, tc.known)
		}
	}
	// Withdrawn by name counts more than what they accepted.
	must(t, r.WithdrawMention(ctx, owner, guest))
	if standing, err := r.MentionStanding(ctx, owner, guest, math.MaxInt64); err != nil || standing.Known {
		t.Errorf("withdrawn: %+v %v", standing, err)
	}
}

func checkMentionOriginal(t *testing.T, s Store, word library.Mention, before int64) {
	r := s.Sharing()
	must(t, r.SaveSharePerson(ctx, opened(owner, word.ArtifactID, guest)))
	if yes, err := r.MentionStanding(ctx, owner, guest, before); err != nil || yes.Known {
		t.Fatalf("accepted after save: %v %v", yes, err)
	}
	must(t, s.Library().QueueMention(ctx, word))
	pending, err := r.PendingMentions(ctx, sharing.MentionTurn{})
	must(t, err)
	if len(pending) != 1 {
		t.Fatalf("pending after acceptance: %v", pending)
	}
	word.By = library.TraceActor{Kind: "agent", ID: "writer", ForPerson: owner}
	must(t, s.Library().QueueMention(ctx, word))
	checkMemberReceipt(t, s, word, pending[0].Seq)
	after := pending[0].NameSeq
	if yes, err := r.MentionStanding(ctx, guest, owner, after); err != nil || yes.Known {
		t.Fatalf("received: %v %v", yes, err)
	}
	if yes, err := r.MentionStanding(ctx, owner, guest, after); err != nil || !yes.Known {
		t.Fatalf("given: %v %v", yes, err)
	}
}

func checkMemberReceipt(t *testing.T, s Store, word library.Mention, earlier int64) {
	r := s.Sharing()
	writer := library.Actor{Owner: owner, SessionID: word.By.ID}
	post := library.ShowOutput{ThreadID: word.ArtifactID, PostID: word.Place}
	jobs, err := r.AgentPostMentions(ctx, writer, post)
	must(t, err)
	if len(jobs) != 1 || jobs[0].Recipient != guest || !jobs[0].Pending || jobs[0].AlreadyIn || jobs[0].Decision != "" {
		t.Fatalf("writer's pending tag: %+v", jobs)
	}
	other := library.Actor{Owner: owner, SessionID: "other"}
	got, err := r.AgentPostMentions(ctx, other, post)
	must(t, err)
	if len(got) != 0 {
		t.Fatalf("other session: %+v", got)
	}
	for _, seq := range []int64{earlier, jobs[0].Seq} {
		claimed, err := r.ClaimMention(ctx, seq)
		must(t, err)
		if !claimed {
			t.Fatalf("could not claim mention %d in order", seq)
		}
	}
	// The earlier word belongs to the owner, not the writer of this post.
	checkOwnerPrompt(t, s, word, earlier)
	must(t, r.MarkMentionMember(ctx, jobs[0].Seq))
	jobs, err = r.AgentPostMentions(ctx, writer, post)
	must(t, err)
	if len(jobs) != 1 || !jobs[0].AlreadyIn || jobs[0].Pending || jobs[0].Excerpt != "" {
		t.Fatalf("member receipt: %+v", jobs)
	}
}

func checkOwnerPrompt(t *testing.T, s Store, word library.Mention, seq int64) {
	r := s.Sharing()
	must(t, r.KeepOwnerPrompt(ctx, seq, word.Excerpt))
	prompts, err := r.OwnerPrompts(ctx, owner, word.ArtifactID)
	must(t, err)
	if len(prompts) != 1 || prompts[0].Person != guest || prompts[0].Place != word.Place || prompts[0].Excerpt != word.Excerpt {
		t.Fatalf("owner prompt: %+v", prompts)
	}
	must(t, r.ClearOwnerPrompt(ctx, owner, word.ArtifactID, word.Handle))
	if prompts, err := r.OwnerPrompts(ctx, owner, word.ArtifactID); err != nil || len(prompts) != 0 {
		t.Fatalf("closed prompt: %+v %v", prompts, err)
	}
}

func testMentionPermission(t *testing.T, s Store) {
	withAccounts(t, s)
	r := s.Sharing()
	must(t, r.SaveProfile(ctx, handled(owner, "ana")))
	eve := handled(guest, "eve")
	eve.Name = "Eve Tran"
	must(t, r.SaveProfile(ctx, eve))
	word := library.Mention{Owner: owner, ArtifactID: "one", By: library.TraceActor{Kind: "agent", ID: "writer", ForPerson: owner}, Handle: "eve", At: t0}
	must(t, s.Library().QueueMention(ctx, word))
	row := sharing.Mention{Mention: word, Person: guest, State: "asked"}
	must(t, r.StoreMention(ctx, row))
	row.State = "shared"
	must(t, r.StoreMention(ctx, row))
	if set, err := r.MentionSettings(ctx, owner); err != nil || len(set.Allowed) != 0 {
		t.Fatalf("one invitation is remembered: %+v %v", set, err)
	}
	must(t, r.AllowMentions(ctx, owner, guest))
	word.ArtifactID = "two"
	must(t, s.Library().QueueMention(ctx, word))
	jobs, err := r.PendingMentions(ctx, sharing.MentionTurn{})
	must(t, err)
	if len(jobs) != 2 {
		t.Fatal(len(jobs))
	}
	for i, j := range jobs {
		known, err := r.MentionStanding(ctx, owner, guest, j.NameSeq)
		must(t, err)
		if known.Known != (i == 1) || known.Settled != (i == 0) {
			t.Fatalf("known at save %d: %v", i, known)
		}
	}

	settings, err := r.MentionSettings(ctx, owner)
	must(t, err)
	if len(settings.Allowed) != 1 || settings.Allowed[0].Handle != "eve" || settings.Allowed[0].Name != "Eve Tran" {
		t.Fatalf("allowed: %+v", settings)
	}
	writer := library.Actor{Owner: owner, SessionID: word.By.ID}
	post := library.ShowOutput{ThreadID: word.ArtifactID, PostID: word.Place}
	for _, remembered := range []bool{true, false} {
		receipts, err := r.AgentPostMentions(ctx, writer, post)
		must(t, err)
		if len(receipts) != 1 || (receipts[0].Recipient == guest) != remembered {
			t.Fatalf("remembered %v: %+v", remembered, receipts)
		}
		must(t, r.ForgetMentionPermission(ctx, owner, guest))
	}
}
