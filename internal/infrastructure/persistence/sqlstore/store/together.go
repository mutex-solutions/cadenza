package store

import (
	"context"

	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/store/db"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

func (r *repo) PartPlace(ctx context.Context, p library.Part) (kernel.OwnerID, string, error) {
	var owner, id string
	var err error
	switch p.Kind {
	case library.PartQuestion:
		var x db.QuestionPlaceRow
		x, err = r.q.QuestionPlace(ctx, p.ID)
		owner, id = x.OwnerID, x.ThreadID
	case library.PartPost:
		var x db.PostPlaceRow
		x, err = r.q.PostPlace(ctx, p.ID)
		owner, id = x.OwnerID, x.ThreadID
	case library.PartReply:
		var x db.ReplyPlaceRow
		x, err = r.q.ReplyPlace(ctx, p.ID)
		owner, id = x.OwnerID, x.ThreadID
	default:
		return "", "", kernel.Internal(nil, "no part of an artifact is a %q", p.Kind)
	}
	return kernel.OwnerID(owner), id, notFound(err, p.Kind)
}

func (r *repo) PersonName(ctx context.Context, reader, person kernel.OwnerID) (library.PersonName, error) {
	p, err := r.GetProfile(ctx, person)
	if err != nil {
		return library.PersonName{}, err
	}
	away, err := r.MovedAway(ctx, reader)
	if old, moved := away[person]; moved {
		p.Handle = old
	}
	return library.PersonName{Handle: p.Handle, Label: p.Label()}, err
}

func (r *repo) DeleteAttachedBy(ctx context.Context, owner kernel.OwnerID, artifactID string, person kernel.OwnerID) ([]permissiondomain.Grant, error) {
	var replies []string
	var err error
	if person == "" {
		replies, err = r.q.AttachedByOthers(ctx, db.AttachedByOthersParams{OwnerID: string(owner), ThreadID: artifactID})
	} else {
		replies, err = r.q.AttachedByPerson(ctx, db.AttachedByPersonParams{OwnerID: string(owner), ThreadID: artifactID, AuthorID: string(person)})
	}
	if err != nil {
		return nil, wrap(err, "list what a person attached")
	}
	var out []permissiondomain.Grant
	for _, id := range replies {
		grants, err := r.DeleteReplyGrants(ctx, owner, id)
		if err != nil {
			return nil, err
		}
		out = append(out, grants...)
	}
	return out, nil
}

func (r *repo) StopWaitingComments(ctx context.Context, owner kernel.OwnerID, artifactID string, person kernel.OwnerID) error {
	return wrap(r.q.StopWaitingComments(ctx, db.StopWaitingCommentsParams{OwnerID: string(owner), ThreadID: artifactID, AuthorID: string(person)}), "stop waiting comments")
}
