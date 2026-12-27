package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/store/db"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/pkg/searchtext"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

func toThread(t db.Thread) *library.Thread {
	return &library.Thread{ID: t.ID, Owner: kernel.OwnerID(t.OwnerID), SessionID: t.SessionID, MachineID: t.MachineID,
		Author: t.Author, Kind: t.Kind, Unpublished: t.Unpublished, Title: t.Title, Status: t.Status, NextSeq: int(t.NextSeq),
		OpenQuestions: int(t.OpenQuestions), CreatedAt: tm(t.CreatedAt), UpdatedAt: tm(t.UpdatedAt), ReadAt: tm(t.ReadAt),
		Summary: t.Summary, ClientID: t.ClientID, ClientName: t.ClientName}
}

func toRow(r db.GetThreadRowRow) library.ThreadRow {
	t := toThread(db.Thread{ID: r.ID, OwnerID: r.OwnerID, SessionID: r.SessionID, MachineID: r.MachineID, Title: r.Title,
		Status: r.Status, NextSeq: r.NextSeq, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt, ReadAt: r.ReadAt, Author: r.Author,
		Kind: r.Kind, Unpublished: r.Unpublished, OpenQuestions: r.OpenQuestions, Summary: r.Summary})
	return library.ThreadRow{Thread: *t, MachineName: r.MachineName, Agent: r.Agent, Posts: int(r.PostCount)}
}

// listOnMachine lists a machine's open threads.
func (r *repo) listOnMachine(ctx context.Context, owner kernel.OwnerID, machineID string, limit int) ([]library.ThreadRow, error) {
	rs, err := r.q.ListThreadsOpenOnMachine(ctx, db.ListThreadsOpenOnMachineParams{OwnerID: string(owner), MachineID: machineID, RowLimit: int64(limit)})
	if err != nil {
		return nil, wrap(err, "list threads")
	}
	out := make([]library.ThreadRow, 0, len(rs))
	for _, x := range rs {
		out = append(out, toRow(db.GetThreadRowRow(x)))
	}
	return out, nil
}

func (r *repo) CreateThread(ctx context.Context, t *library.Thread) error {
	if err := r.q.CreateThread(ctx, db.CreateThreadParams{ID: t.ID, OwnerID: string(t.Owner), SessionID: t.SessionID,
		MachineID: t.MachineID, Title: t.Title, Status: t.Status, NextSeq: int64(t.NextSeq), CreatedAt: ms(t.CreatedAt),
		UpdatedAt: ms(t.UpdatedAt), ReadAt: ms(t.ReadAt), Author: t.Author, Kind: t.Kind, Unpublished: t.Unpublished, Summary: t.Summary,
		ClientID: t.ClientID, ClientName: t.ClientName, TitleWords: searchtext.Index(t.Title)}); err != nil {
		return wrap(err, "create thread")
	}
	return wrap(sqlstore.NewThread(ctx, r.write, r.dialect, t.ID), "index the thread")
}

func (r *repo) GetThread(ctx context.Context, owner kernel.OwnerID, id string) (*library.Thread, error) {
	t, err := r.q.GetThread(ctx, db.GetThreadParams{OwnerID: string(owner), ID: id})
	if err := notFound(err, "artifact"); err != nil {
		return nil, err
	}
	return toThread(t), nil
}

// GetThreadForUpdate returns the thread under its row lock. On SQLite the
// transaction has the whole database for its writes from its start.
func (r *repo) GetThreadForUpdate(ctx context.Context, owner kernel.OwnerID, id string) (*library.Thread, error) {
	if r.dialect == sqlstore.SQLite {
		t, err := r.GetThread(ctx, owner, id)
		if kernel.Is(err, kernel.KindNotFound) {
			return nil, kernel.NotFound("artifact %s not found", id)
		}
		return t, err
	}
	row, err := r.q.LockAndGetThread(ctx, db.LockAndGetThreadParams{OwnerID: string(owner), ID: id})
	if errors.Is(err, sql.ErrNoRows) {
		return nil, kernel.NotFound("artifact %s not found", id)
	}
	if err != nil {
		return nil, wrap(err, "lock thread")
	}
	return toThread(row), nil
}

func (r *repo) UpdateThread(ctx context.Context, t *library.Thread) error {
	n, err := r.q.UpdateThread(ctx, db.UpdateThreadParams{OwnerID: string(t.Owner), ID: t.ID, SessionID: t.SessionID, Title: t.Title,
		TitleWords: searchtext.Index(t.Title), Status: t.Status, NextSeq: int64(t.NextSeq), UpdatedAt: ms(t.UpdatedAt), ReadAt: ms(t.ReadAt), Unpublished: t.Unpublished, Summary: t.Summary})
	return updated(n, err, "artifact", t.ID)
}

func (r *repo) CountThreads(ctx context.Context, owner kernel.OwnerID) (int64, error) {
	n, err := r.q.CountArtifacts(ctx, string(owner))
	return n, wrap(err, "count threads")
}

func (r *repo) CountThreadsAndDrafts(ctx context.Context, owner kernel.OwnerID) (int64, error) {
	n, err := r.q.CountArtifactsAndDrafts(ctx, string(owner))
	return n, wrap(err, "count threads and drafts")
}

func (r *repo) LatestOpenThread(ctx context.Context, owner kernel.OwnerID, sessionID string) (*library.Thread, error) {
	t, err := r.q.LatestOpenThread(ctx, db.LatestOpenThreadParams{OwnerID: string(owner), SessionID: sessionID})
	if err := notFound(err, "artifact"); err != nil {
		return nil, err
	}
	return toThread(t), nil
}

func (r *repo) GetThreadRow(ctx context.Context, owner kernel.OwnerID, id string) (*library.ThreadRow, error) {
	row, err := r.q.GetThreadRow(ctx, db.GetThreadRowParams{OwnerID: string(owner), ID: id})
	if err := notFound(err, "artifact"); err != nil {
		return nil, err
	}
	out := toRow(row)
	return &out, nil
}

func (r *repo) ListThreadsPage(ctx context.Context, owner kernel.OwnerID, offset, limit int) ([]library.ThreadRow, error) {
	rs, err := r.q.ListThreadsPage(ctx, db.ListThreadsPageParams{OwnerID: string(owner), RowLimit: int64(limit), RowOffset: int64(offset)})
	if err != nil {
		return nil, wrap(err, "list threads")
	}
	out := make([]library.ThreadRow, 0, len(rs))
	for _, x := range rs {
		row := toRow(db.GetThreadRowRow{ID: x.ID, OwnerID: x.OwnerID, SessionID: x.SessionID, MachineID: x.MachineID, Title: x.Title,
			Status: x.Status, NextSeq: x.NextSeq, CreatedAt: x.CreatedAt, UpdatedAt: x.UpdatedAt, ReadAt: x.ReadAt, Author: x.Author,
			Kind: x.Kind, Unpublished: x.Unpublished, Summary: x.Summary, MachineName: x.MachineName, Agent: x.Agent, PostCount: x.PostCount, OpenQuestions: x.OpenQuestions})
		row.LatestVersion = int(x.LatestVersion)
		out = append(out, row)
	}
	return out, nil
}

func (r *repo) ListThreads(ctx context.Context, owner kernel.OwnerID, machineID string, includeArchived bool, limit int) ([]library.ThreadRow, error) {
	if machineID != "" {
		return r.listOnMachine(ctx, owner, machineID, limit)
	}
	var rows []db.GetThreadRowRow
	switch {
	case includeArchived:
		rs, err := r.q.ListThreadsAll(ctx, db.ListThreadsAllParams{OwnerID: string(owner), RowLimit: int64(limit)})
		if err != nil {
			return nil, wrap(err, "list threads")
		}
		for _, x := range rs {
			rows = append(rows, db.GetThreadRowRow(x))
		}
	default:
		rs, err := r.q.ListThreadsOpen(ctx, db.ListThreadsOpenParams{OwnerID: string(owner), RowLimit: int64(limit)})
		if err != nil {
			return nil, wrap(err, "list threads")
		}
		for _, x := range rs {
			rows = append(rows, db.GetThreadRowRow(x))
		}
	}
	out := make([]library.ThreadRow, 0, len(rows))
	for _, x := range rows {
		out = append(out, toRow(x))
	}
	return out, nil
}

func toPost(p db.Post) library.Post {
	return library.Post{ID: p.ID, Owner: kernel.OwnerID(p.OwnerID), ThreadID: p.ThreadID, Seq: int(p.Seq), Title: p.Title,
		Lang: p.Lang, Summary: p.Summary, SummaryHTML: p.SummaryHtml, SessionID: p.SessionID, RetryID: p.RetryID, CreatedAt: tm(p.CreatedAt), Question: p.Question,
		BaseSeq: int(p.BaseSeq), ByGrant: p.ByGrant, ByAgent: p.ByAgent, ByMachine: p.ByMachine, RestoredFrom: int(p.RestoredFrom), Author: kernel.OwnerID(p.AuthorID), AuthorAgent: p.AuthorAgent}
}

func toAttachment(a db.Attachment) (library.Attachment, error) {
	f, err := fromJSON[*media.FileRef](a.File)
	if err != nil {
		return library.Attachment{}, kernel.Internal(err, "decode attachment file")
	}
	if f != nil {
		f.Name = media.StoredName(f.Name)
	}
	data, view := library.StoredBlockNames(raw(a.Data), raw(a.View))
	return library.Attachment{Index: int(a.Idx), Template: a.Template, Version: int(a.Version), Data: data, View: view, File: f}, nil
}

func (r *repo) CreatePost(ctx context.Context, p *library.Post) error {
	// Older writers omit the language. A restored version has its own, even when unset.
	if p.Seq > 1 && !p.Question && p.RestoredFrom == 0 && p.Lang == "" {
		lang, err := r.q.LatestLanguage(ctx, db.LatestLanguageParams{OwnerID: string(p.Owner), ThreadID: p.ThreadID})
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return wrap(err, "read artifact language")
		}
		p.Lang = lang
	}
	if err := r.q.CreatePost(ctx, db.CreatePostParams{ID: p.ID, OwnerID: string(p.Owner), ThreadID: p.ThreadID, Seq: int64(p.Seq),
		Title: p.Title, Lang: p.Lang, Summary: p.Summary, SummaryHtml: p.SummaryHTML, SessionID: p.SessionID, RetryID: p.RetryID,
		CreatedAt: ms(p.CreatedAt), Question: p.Question, BaseSeq: int64(p.BaseSeq), ByGrant: p.ByGrant, ByAgent: p.ByAgent,
		ByMachine: p.ByMachine, RestoredFrom: int64(p.RestoredFrom), AuthorID: string(p.Author), AuthorAgent: p.AuthorAgent}); err != nil {
		if sqlstore.IsUniqueViolation(err) {
			return kernel.Conflict("a post with retry id %s exists", p.RetryID).WithFix("retry: the first post is returned")
		}
		return wrap(err, "create post")
	}
	for _, a := range p.Attachments {
		if err := r.q.CreateAttachment(ctx, db.CreateAttachmentParams{PostID: p.ID, Idx: int64(a.Index), Template: a.Template,
			Version: int64(a.Version), Data: string(a.Data), View: string(a.View), File: toJSON(a.File)}); err != nil {
			return wrap(err, "create attachment")
		}
	}
	if err := r.addArtifactFiles(ctx, p.Owner, p.ThreadID, p.Files); err != nil {
		return err
	}
	if err := r.addBlockNames(ctx, p); err != nil {
		return err
	}
	return wrap(sqlstore.IndexPost(ctx, r.write, r.dialect, p), "index the post")
}

func (r *repo) SetPostHTML(ctx context.Context, p *library.Post) error {
	err := r.q.SetPostHTML(ctx, db.SetPostHTMLParams{OwnerID: string(p.Owner), ID: p.ID, SummaryHtml: p.SummaryHTML})
	return wrap(err, "store a post's HTML")
}

func (r *repo) withAttachments(ctx context.Context, p db.Post) (*library.Post, error) {
	post := toPost(p)
	atts, err := r.q.ListAttachments(ctx, db.ListAttachmentsParams{OwnerID: p.OwnerID, PostID: p.ID})
	if err != nil {
		return nil, wrap(err, "list attachments")
	}
	for _, a := range atts {
		att, err := toAttachment(a)
		if err != nil {
			return nil, err
		}
		post.Attachments = append(post.Attachments, att)
	}
	return &post, nil
}

func (r *repo) GetPost(ctx context.Context, owner kernel.OwnerID, id string) (*library.Post, error) {
	p, err := r.q.GetPost(ctx, db.GetPostParams{OwnerID: string(owner), ID: id})
	if err := notFound(err, "post"); err != nil {
		return nil, err
	}
	return r.withAttachments(ctx, p)
}

func (r *repo) GetPostByRetry(ctx context.Context, owner kernel.OwnerID, sessionID, retryID string) (*library.Post, error) {
	p, err := r.q.GetPostByRetry(ctx, db.GetPostByRetryParams{OwnerID: string(owner), SessionID: sessionID, RetryID: retryID})
	if err := notFound(err, "post"); err != nil {
		return nil, err
	}
	return r.withAttachments(ctx, p)
}

func (r *repo) LatestPost(ctx context.Context, owner kernel.OwnerID, threadID string) (*library.Post, error) {
	p, err := r.q.LatestPost(ctx, db.LatestPostParams{OwnerID: string(owner), ThreadID: threadID})
	if err := notFound(err, "post"); err != nil {
		return nil, err
	}
	return r.withAttachments(ctx, p)
}

func (r *repo) ListPosts(ctx context.Context, owner kernel.OwnerID, threadID string) ([]library.Post, error) {
	ps, err := r.q.ListPosts(ctx, db.ListPostsParams{OwnerID: string(owner), ThreadID: threadID})
	if err != nil {
		return nil, wrap(err, "list posts")
	}
	atts, err := r.q.ListThreadAttachments(ctx, db.ListThreadAttachmentsParams{OwnerID: string(owner), ThreadID: threadID})
	if err != nil {
		return nil, wrap(err, "list attachments")
	}
	byPost, err := attachmentsByPost(atts)
	if err != nil {
		return nil, err
	}
	out := make([]library.Post, 0, len(ps))
	for _, p := range ps {
		post := toPost(p)
		post.Attachments = byPost[p.ID]
		out = append(out, post)
	}
	return out, nil
}

func attachmentsByPost(atts []db.Attachment) (map[string][]library.Attachment, error) {
	byPost := map[string][]library.Attachment{}
	for _, a := range atts {
		att, err := toAttachment(a)
		if err != nil {
			return nil, err
		}
		byPost[a.PostID] = append(byPost[a.PostID], att)
	}
	return byPost, nil
}

func toReply(x db.Reply) (*library.Reply, error) {
	spot, err := fromJSON[*library.Spot](x.Spot)
	if err != nil {
		return nil, kernel.Internal(err, "decode spot")
	}
	fs, err := fromJSON[[]media.FileRef](x.Files)
	if err != nil {
		return nil, kernel.Internal(err, "decode files")
	}
	arts, err := fromJSON[[]string](x.Artifacts)
	if err != nil {
		return nil, kernel.Internal(err, "decode attached artifacts")
	}
	return &library.Reply{ID: x.ID, Owner: kernel.OwnerID(x.OwnerID), ThreadID: x.ThreadID, PostID: x.PostID, QuestionID: x.QuestionID,
		SessionID: x.SessionID, Kind: x.Kind, Choice: x.Choice, Text: x.Text, Verdict: x.Verdict, Spot: spot, Files: fs,
		Extra: raw(x.Extra), Artifacts: arts, Seq: x.Seq, CreatedAt: tm(x.CreatedAt), DeliveredAt: nullTime(x.DeliveredAt),
		AgentReply: x.AgentReply, AgentReplyAt: nullTime(x.AgentReplyAt), Decision: x.Decision, Note: x.Note, Skipped: x.Skipped, SendID: x.SendID,
		Author: kernel.OwnerID(x.AuthorID), AuthorAgent: x.AuthorAgent}, nil
}

func toReplies(xs []db.Reply) ([]library.Reply, error) {
	out := make([]library.Reply, 0, len(xs))
	for _, x := range xs {
		rr, err := toReply(x)
		if err != nil {
			return nil, err
		}
		out = append(out, *rr)
	}
	return out, nil
}

func (r *repo) CreateReply(ctx context.Context, x *library.Reply) error {
	if err := r.q.CreateReply(ctx, db.CreateReplyParams{ID: x.ID, OwnerID: string(x.Owner), ThreadID: x.ThreadID, PostID: x.PostID,
		QuestionID: x.QuestionID, SessionID: x.SessionID, Kind: x.Kind, Choice: x.Choice, Text: x.Text, Verdict: x.Verdict,
		Spot: toJSON(x.Spot), Files: toJSON(x.Files), Extra: string(x.Extra), Seq: x.Seq, CreatedAt: ms(x.CreatedAt),
		DeliveredAt: nullMS(x.DeliveredAt), AgentReply: x.AgentReply, AgentReplyAt: nullMS(x.AgentReplyAt),
		Artifacts: toJSON(x.Artifacts), Decision: x.Decision, Note: x.Note, Skipped: x.Skipped, SendID: x.SendID, AuthorID: string(x.Author), AuthorAgent: x.AuthorAgent}); err != nil {
		return wrap(err, "create reply")
	}
	var hashes []string
	for _, f := range x.Files {
		hashes = append(hashes, f.SHA256, f.PreviewSHA256)
	}
	if err := r.addArtifactFiles(ctx, x.Owner, x.ThreadID, hashes); err != nil {
		return err
	}
	parts := append(sqlstore.ReplyParts(x), sqlstore.AgentReplyParts(x.ID, x.AgentReply)...)
	return wrap(sqlstore.AddSearchParts(ctx, r.write, r.dialect, x.Owner, x.ThreadID, parts), "index the reply")
}

// addArtifactFiles records that the files belong to the thread, so agents
// that can read the thread can download them (empty hashes are skipped).
func (r *repo) addArtifactFiles(ctx context.Context, owner kernel.OwnerID, threadID string, hashes []string) error {
	for _, h := range hashes {
		if h == "" {
			continue
		}
		if err := r.q.AddArtifactFile(ctx, db.AddArtifactFileParams{OwnerID: string(owner), Sha256: h, ThreadID: threadID}); err != nil {
			return wrap(err, "record a thread's file")
		}
	}
	return nil
}

func (r *repo) GetReply(ctx context.Context, owner kernel.OwnerID, id string) (*library.Reply, error) {
	x, err := r.q.GetReply(ctx, db.GetReplyParams{OwnerID: string(owner), ID: id})
	if err := notFound(err, "reply"); err != nil {
		return nil, err
	}
	return toReply(x)
}

func (r *repo) SetAgentReply(ctx context.Context, owner kernel.OwnerID, id, text string, at time.Time) error {
	n, err := r.q.SetAgentReply(ctx, db.SetAgentReplyParams{OwnerID: string(owner), ID: id, AgentReply: text, AgentReplyAt: nullMS(&at)})
	if err := updated(n, err, "reply", id); err != nil {
		return err
	}
	return wrap(sqlstore.IndexAgentReply(ctx, r.write, r.dialect, owner, id, text), "index the agent's reply")
}

func (r *repo) ListReplies(ctx context.Context, owner kernel.OwnerID, threadID string) ([]library.Reply, error) {
	xs, err := r.q.ListReplies(ctx, db.ListRepliesParams{OwnerID: string(owner), ThreadID: threadID})
	if err != nil {
		return nil, wrap(err, "list replies")
	}
	return toReplies(xs)
}

// PickedUp lists the latest limit replies of an artifact their agent picked
// up, oldest first, or of those before the reply with the id before.
func (r *repo) PickedUp(ctx context.Context, owner kernel.OwnerID, threadID, before string, limit int) ([]library.PickedUp, error) {
	arg := db.PickedUpRepliesParams{OwnerID: string(owner), ThreadID: threadID, RowLimit: int64(limit)}
	if before != "" {
		at, err := r.q.GetReply(ctx, db.GetReplyParams{OwnerID: string(owner), ID: before})
		if err := notFound(err, "reply"); err != nil {
			return nil, err
		}
		if at.ThreadID != threadID || !at.DeliveredAt.Valid {
			return nil, kernel.NotFound("reply %s was not picked up in this artifact", before)
		}
		arg.BeforeID, arg.BeforeSeq, arg.BeforeAt = at.ID, at.Seq, at.CreatedAt
	}
	xs, err := r.q.PickedUpReplies(ctx, arg)
	if err != nil {
		return nil, wrap(err, "list picked-up replies")
	}
	out := make([]library.PickedUp, len(xs))
	for i, x := range xs {
		rep, err := toReply(x.Reply)
		if err != nil {
			return nil, err
		}
		detail, err := fromJSON[library.QuestionDetail](x.QuestionDetails)
		if err != nil {
			return nil, kernel.Internal(err, "decode question details")
		}
		out[len(xs)-1-i] = library.PickedUp{Reply: *rep, Asked: x.Asked, Question: x.QuestionText, Key: detail.Key,
			ForAgent: x.ForAgent, ForMachine: x.ForMachine}
	}
	return out, nil
}

func (r *repo) ThreadSessions(ctx context.Context, owner kernel.OwnerID, threadID string) ([]library.SessionName, error) {
	xs, err := r.q.ThreadSessions(ctx, db.ThreadSessionsParams{OwnerID: string(owner), ThreadID: threadID})
	if err != nil {
		return nil, wrap(err, "list the thread's sessions")
	}
	out := make([]library.SessionName, 0, len(xs))
	for _, x := range xs {
		out = append(out, library.SessionName{ID: x.ID, Agent: x.Agent, Machine: x.MachineName,
			LastUsedAt: tm(x.LastUsedAt), RevokedAt: nullTime(x.RevokedAt)})
	}
	return out, nil
}

func (r *repo) AnswerFor(ctx context.Context, owner kernel.OwnerID, questionID string) (*library.Reply, error) {
	x, err := r.q.AnswerFor(ctx, db.AnswerForParams{OwnerID: string(owner), QuestionID: questionID})
	if err := notFound(err, "answer"); err != nil {
		return nil, err
	}
	return toReply(x)
}

func (r *repo) WaitedAnswer(ctx context.Context, owner kernel.OwnerID, questionID string, usedSince time.Time) (*library.WaitedAnswer, error) {
	x, err := r.q.WaitedAnswer(ctx, db.WaitedAnswerParams{OwnerID: string(owner), QuestionID: questionID, UsedSince: ms(usedSince)})
	if err := notFound(err, "answer"); err != nil {
		return nil, err
	}
	rep, err := toReply(x.Reply)
	if err != nil {
		return nil, err
	}
	return &library.WaitedAnswer{Reply: *rep, FirstSeq: x.FirstSeq, Made: x.Made > 0, Live: x.Live > 0}, nil
}

func (r *repo) AnswerBefore(ctx context.Context, rep *library.Reply) (*library.Reply, error) {
	x, err := r.q.AnswerBefore(ctx, db.AnswerBeforeParams{OwnerID: string(rep.Owner), QuestionID: rep.QuestionID, BeforeSeq: rep.Seq})
	if err := notFound(err, "earlier answer"); err != nil {
		return nil, err
	}
	return toReply(x)
}

func (r *repo) Undelivered(ctx context.Context, owner kernel.OwnerID, sessionID string, after int64, limit int) ([]library.Reply, error) {
	xs, err := r.q.Undelivered(ctx, db.UndeliveredParams{OwnerID: string(owner), SessionID: sessionID, AfterSeq: after, RowLimit: int64(limit)})
	if err != nil {
		return nil, wrap(err, "list undelivered")
	}
	return toReplies(xs)
}

func (r *repo) MarkDelivered(ctx context.Context, owner kernel.OwnerID, sessionID string, upTo int64, at time.Time) (int, error) {
	n, err := r.q.MarkDelivered(ctx, db.MarkDeliveredParams{OwnerID: string(owner), SessionID: sessionID, UpTo: upTo,
		DeliveredAt: sql.NullInt64{Int64: ms(at), Valid: true}})
	return int(n), wrap(err, "mark delivered")
}

func (r *repo) StatusChangesBetween(ctx context.Context, earlier, later *library.Reply) (int, error) {
	n, err := r.q.StatusChangesBetween(ctx, db.StatusChangesBetweenParams{OwnerID: string(later.Owner), ThreadID: later.ThreadID,
		EarlierID: earlier.ID, LaterID: later.ID})
	return int(n), wrap(err, "count status changes")
}

// VersionsSeen is the artifact's latest version, the latest the session made
// itself and the latest somebody else made.
func (r *repo) VersionsSeen(ctx context.Context, owner kernel.OwnerID, threadID, sessionID string) (library.VersionsSeen, error) {
	x, err := r.q.VersionsSeen(ctx, db.VersionsSeenParams{OwnerID: string(owner), ThreadID: threadID, SessionID: sessionID})
	return library.VersionsSeen{Latest: int(x.LatestSeq), Own: int(x.OwnSeq), Others: int(x.OthersSeq)}, wrap(err, "read the artifact's versions")
}

// SentToOthers is whether only replies to other sessions have the file.
func (r *repo) SentToOthers(ctx context.Context, owner kernel.OwnerID, f library.FileFor) (bool, error) {
	return sqlstore.SentToOthers(ctx, r.read, r.dialect, owner, f)
}

func (r *repo) GetCursor(ctx context.Context, sessionID string) (int64, error) {
	v, err := r.q.GetCursor(ctx, sessionID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return v, wrap(err, "get cursor")
}

func (r *repo) SetCursor(ctx context.Context, sessionID string, seq int64) error {
	return wrap(r.q.SetCursor(ctx, db.SetCursorParams{SessionID: sessionID, AckedSeq: seq}), "set cursor")
}
