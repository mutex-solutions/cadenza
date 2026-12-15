package sqlite

// This file is the source of postgres/library.go: `make gen` copies it with
// the package name and import path changed. Edit it here only.

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/mutex-solutions/cadenza/internal/adapter/sqlstore/sqlite/db"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/library"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// ---- library: threads

func toThread(t db.Thread) *library.Thread {
	return &library.Thread{ID: t.ID, Owner: kernel.OwnerID(t.OwnerID), SessionID: t.SessionID, MachineID: t.MachineID,
		Author: t.Author, Title: t.Title, Status: t.Status, NextSeq: int(t.NextSeq), CreatedAt: tm(t.CreatedAt),
		UpdatedAt: tm(t.UpdatedAt), ReadAt: tm(t.ReadAt)}
}

func toRow(r db.GetThreadRowRow) library.ThreadRow {
	t := toThread(db.Thread{ID: r.ID, OwnerID: r.OwnerID, SessionID: r.SessionID, MachineID: r.MachineID, Title: r.Title,
		Status: r.Status, NextSeq: r.NextSeq, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt, ReadAt: r.ReadAt, Author: r.Author})
	return library.ThreadRow{Thread: *t, MachineName: r.MachineName, Agent: r.Agent, Posts: int(r.PostCount), OpenQuestions: int(r.OpenQuestions),
		Holder: library.Holder{Found: r.HolderID != "", Agent: r.Agent, Revoked: r.HolderRevokedAt.Valid, LastUsed: tm(r.HolderLastUsed)}}
}

func (r *repo) CreateThread(ctx context.Context, t *library.Thread) error {
	return wrap(r.q.CreateThread(ctx, db.CreateThreadParams{ID: t.ID, OwnerID: string(t.Owner), SessionID: t.SessionID,
		MachineID: t.MachineID, Title: t.Title, Status: t.Status, NextSeq: int64(t.NextSeq), CreatedAt: ms(t.CreatedAt),
		UpdatedAt: ms(t.UpdatedAt), ReadAt: ms(t.ReadAt), Author: t.Author}), "create thread")
}

func (r *repo) GetThread(ctx context.Context, owner kernel.OwnerID, id string) (*library.Thread, error) {
	t, err := r.q.GetThread(ctx, db.GetThreadParams{OwnerID: string(owner), ID: id})
	if err := notFound(err, "thread"); err != nil {
		return nil, err
	}
	return toThread(t), nil
}

func (r *repo) UpdateThread(ctx context.Context, t *library.Thread) error {
	return wrap(r.q.UpdateThread(ctx, db.UpdateThreadParams{ID: t.ID, SessionID: t.SessionID, Title: t.Title, Status: t.Status,
		NextSeq: int64(t.NextSeq), UpdatedAt: ms(t.UpdatedAt), ReadAt: ms(t.ReadAt)}), "update thread")
}

func (r *repo) LatestOpenThread(ctx context.Context, owner kernel.OwnerID, sessionID string) (*library.Thread, error) {
	t, err := r.q.LatestOpenThread(ctx, db.LatestOpenThreadParams{OwnerID: string(owner), SessionID: sessionID})
	if err := notFound(err, "thread"); err != nil {
		return nil, err
	}
	return toThread(t), nil
}

func (r *repo) GetThreadRow(ctx context.Context, owner kernel.OwnerID, id string) (*library.ThreadRow, error) {
	row, err := r.q.GetThreadRow(ctx, db.GetThreadRowParams{OwnerID: string(owner), ID: id})
	if err := notFound(err, "thread"); err != nil {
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
		out = append(out, toRow(db.GetThreadRowRow(x)))
	}
	return out, nil
}

func (r *repo) ListThreads(ctx context.Context, owner kernel.OwnerID, machineID string, includeArchived bool, limit int) ([]library.ThreadRow, error) {
	var rows []db.GetThreadRowRow
	switch {
	case machineID != "":
		rs, err := r.q.ListThreadsOpenOnMachine(ctx, db.ListThreadsOpenOnMachineParams{OwnerID: string(owner), MachineID: machineID, RowLimit: int64(limit)})
		if err != nil {
			return nil, wrap(err, "list threads")
		}
		for _, x := range rs {
			rows = append(rows, db.GetThreadRowRow(x))
		}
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

// ---- library: posts

func toPost(p db.Post) library.Post {
	return library.Post{ID: p.ID, Owner: kernel.OwnerID(p.OwnerID), ThreadID: p.ThreadID, Seq: int(p.Seq), Title: p.Title,
		Summary: p.Summary, SummaryHTML: p.SummaryHtml, SessionID: p.SessionID, RetryID: p.RetryID, CreatedAt: tm(p.CreatedAt)}
}

func toAttachment(a db.Attachment) (library.Attachment, error) {
	f, err := fromJSON[*media.FileRef](a.File)
	if err != nil {
		return library.Attachment{}, kernel.Internal(err, "decode attachment file")
	}
	return library.Attachment{Index: int(a.Idx), Template: a.Template, Version: int(a.Version), Data: raw(a.Data), View: raw(a.View), File: f}, nil
}

func (r *repo) CreatePost(ctx context.Context, p *library.Post) error {
	if err := r.q.CreatePost(ctx, db.CreatePostParams{ID: p.ID, OwnerID: string(p.Owner), ThreadID: p.ThreadID, Seq: int64(p.Seq),
		Title: p.Title, Summary: p.Summary, SummaryHtml: p.SummaryHTML, SessionID: p.SessionID, RetryID: p.RetryID,
		CreatedAt: ms(p.CreatedAt)}); err != nil {
		return wrap(err, "create post")
	}
	for _, a := range p.Attachments {
		if err := r.q.CreateAttachment(ctx, db.CreateAttachmentParams{PostID: p.ID, Idx: int64(a.Index), Template: a.Template,
			Version: int64(a.Version), Data: string(a.Data), View: string(a.View), File: toJSON(a.File)}); err != nil {
			return wrap(err, "create attachment")
		}
	}
	return r.addArtifactFiles(ctx, p.Owner, p.ThreadID, p.Files)
}

func (r *repo) withAttachments(ctx context.Context, p db.Post) (*library.Post, error) {
	post := toPost(p)
	atts, err := r.q.ListAttachments(ctx, p.ID)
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

func (r *repo) ListPosts(ctx context.Context, owner kernel.OwnerID, threadID string) ([]library.Post, error) {
	ps, err := r.q.ListPosts(ctx, db.ListPostsParams{OwnerID: string(owner), ThreadID: threadID})
	if err != nil {
		return nil, wrap(err, "list posts")
	}
	atts, err := r.q.ListThreadAttachments(ctx, db.ListThreadAttachmentsParams{OwnerID: string(owner), ThreadID: threadID})
	if err != nil {
		return nil, wrap(err, "list attachments")
	}
	byPost := map[string][]library.Attachment{}
	for _, a := range atts {
		att, err := toAttachment(a)
		if err != nil {
			return nil, err
		}
		byPost[a.PostID] = append(byPost[a.PostID], att)
	}
	out := make([]library.Post, 0, len(ps))
	for _, p := range ps {
		post := toPost(p)
		post.Attachments = byPost[p.ID]
		out = append(out, post)
	}
	return out, nil
}

// ---- library: questions

func toQuestion(q db.Question) (*library.Question, error) {
	choices, err := fromJSON[[]string](q.Choices)
	if err != nil {
		return nil, kernel.Internal(err, "decode choices")
	}
	return &library.Question{ID: q.ID, Owner: kernel.OwnerID(q.OwnerID), ThreadID: q.ThreadID, PostID: q.PostID, SessionID: q.SessionID,
		Text: q.Text, TextHTML: q.TextHtml, Choices: choices, Waiting: q.Waiting, NotifyTitle: q.NotifyTitle, Status: q.Status,
		ReplacedBy: q.ReplacedBy, RetryID: q.RetryID, CreatedAt: tm(q.CreatedAt), ClosedAt: nullTime(q.ClosedAt)}, nil
}

func (r *repo) CreateQuestion(ctx context.Context, q *library.Question) error {
	return wrap(r.q.CreateQuestion(ctx, db.CreateQuestionParams{ID: q.ID, OwnerID: string(q.Owner), ThreadID: q.ThreadID, PostID: q.PostID,
		SessionID: q.SessionID, Text: q.Text, TextHtml: q.TextHTML, Choices: toJSON(q.Choices), Waiting: q.Waiting,
		NotifyTitle: q.NotifyTitle, Status: q.Status, ReplacedBy: q.ReplacedBy, RetryID: q.RetryID, CreatedAt: ms(q.CreatedAt),
		ClosedAt: nullMS(q.ClosedAt)}), "create question")
}

func (r *repo) GetQuestion(ctx context.Context, owner kernel.OwnerID, id string) (*library.Question, error) {
	q, err := r.q.GetQuestion(ctx, db.GetQuestionParams{OwnerID: string(owner), ID: id})
	if err := notFound(err, "question"); err != nil {
		return nil, err
	}
	return toQuestion(q)
}

func (r *repo) GetQuestionByRetry(ctx context.Context, owner kernel.OwnerID, sessionID, retryID string) (*library.Question, error) {
	q, err := r.q.GetQuestionByRetry(ctx, db.GetQuestionByRetryParams{OwnerID: string(owner), SessionID: sessionID, RetryID: retryID})
	if err := notFound(err, "question"); err != nil {
		return nil, err
	}
	return toQuestion(q)
}

func (r *repo) UpdateQuestion(ctx context.Context, q *library.Question) error {
	return wrap(r.q.UpdateQuestion(ctx, db.UpdateQuestionParams{ID: q.ID, Status: q.Status, ReplacedBy: q.ReplacedBy,
		ClosedAt: nullMS(q.ClosedAt)}), "update question")
}

func (r *repo) ListQuestions(ctx context.Context, owner kernel.OwnerID, threadID string) ([]library.Question, error) {
	qs, err := r.q.ListQuestions(ctx, db.ListQuestionsParams{OwnerID: string(owner), ThreadID: threadID})
	if err != nil {
		return nil, wrap(err, "list questions")
	}
	out := make([]library.Question, 0, len(qs))
	for _, q := range qs {
		qq, err := toQuestion(q)
		if err != nil {
			return nil, err
		}
		out = append(out, *qq)
	}
	return out, nil
}

// ---- library: replies

func toReply(x db.Reply) (*library.Reply, error) {
	spot, err := fromJSON[*spec.Spot](x.Spot)
	if err != nil {
		return nil, kernel.Internal(err, "decode spot")
	}
	fs, err := fromJSON[[]media.FileRef](x.Files)
	if err != nil {
		return nil, kernel.Internal(err, "decode files")
	}
	return &library.Reply{ID: x.ID, Owner: kernel.OwnerID(x.OwnerID), ThreadID: x.ThreadID, PostID: x.PostID, QuestionID: x.QuestionID,
		SessionID: x.SessionID, Kind: x.Kind, Choice: x.Choice, Text: x.Text, Verdict: x.Verdict, Spot: spot, Files: fs,
		Extra: raw(x.Extra), Seq: x.Seq, CreatedAt: tm(x.CreatedAt), DeliveredAt: nullTime(x.DeliveredAt),
		AgentReply: x.AgentReply, AgentReplyAt: nullTime(x.AgentReplyAt)}, nil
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
		DeliveredAt: nullMS(x.DeliveredAt), AgentReply: x.AgentReply, AgentReplyAt: nullMS(x.AgentReplyAt)}); err != nil {
		return wrap(err, "create reply")
	}
	var hashes []string
	for _, f := range x.Files {
		hashes = append(hashes, f.SHA256, f.PreviewSHA256)
	}
	return r.addArtifactFiles(ctx, x.Owner, x.ThreadID, hashes)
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

func (r *repo) UpdateReply(ctx context.Context, x *library.Reply) error {
	return wrap(r.q.UpdateReply(ctx, db.UpdateReplyParams{ID: x.ID, DeliveredAt: nullMS(x.DeliveredAt), AgentReply: x.AgentReply,
		AgentReplyAt: nullMS(x.AgentReplyAt)}), "update reply")
}

func (r *repo) ListReplies(ctx context.Context, owner kernel.OwnerID, threadID string) ([]library.Reply, error) {
	xs, err := r.q.ListReplies(ctx, db.ListRepliesParams{OwnerID: string(owner), ThreadID: threadID})
	if err != nil {
		return nil, wrap(err, "list replies")
	}
	return toReplies(xs)
}

func (r *repo) AnswerFor(ctx context.Context, owner kernel.OwnerID, questionID string) (*library.Reply, error) {
	x, err := r.q.AnswerFor(ctx, db.AnswerForParams{OwnerID: string(owner), QuestionID: questionID})
	if err := notFound(err, "answer"); err != nil {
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

func (r *repo) MoveUndelivered(ctx context.Context, owner kernel.OwnerID, threadID, toSessionID string) error {
	return wrap(r.q.MoveUndelivered(ctx, db.MoveUndeliveredParams{OwnerID: string(owner), ThreadID: threadID, ToSessionID: toSessionID}), "move replies")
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
