package store

import (
	"context"
	"encoding/json"

	"github.com/mutex-solutions/cadenza/internal/domain/keydomain"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/store/db"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

// KeyHelper is the program that uses keys on one computer.
func (r *repo) KeyHelper(ctx context.Context, owner kernel.OwnerID, machineID string) (*keydomain.Helper, error) {
	h, err := r.q.GetKeyHelper(ctx, db.GetKeyHelperParams{OwnerID: string(owner), MachineID: machineID})
	if err := notFound(err, "helper for keys"); err != nil {
		return nil, err
	}
	return toKeyHelper(h)
}

// KeyHelpers are those of all of an account's computers, the oldest first.
func (r *repo) KeyHelpers(ctx context.Context, owner kernel.OwnerID) ([]*keydomain.Helper, error) {
	rows, err := r.q.ListKeyHelpers(ctx, string(owner))
	if err != nil {
		return nil, wrap(err, "list helpers for keys")
	}
	out := make([]*keydomain.Helper, len(rows))
	for i, h := range rows {
		if out[i], err = toKeyHelper(h); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// SaveKeyHelper stores a computer's helper, in place of the one it had.
func (r *repo) SaveKeyHelper(ctx context.Context, h *keydomain.Helper) error {
	signIns := h.ApprovedBy
	if signIns == nil {
		signIns = []string{}
	}
	approved, err := json.Marshal(signIns)
	if err != nil {
		return wrap(err, "write who allowed a helper for keys")
	}
	return wrap(r.q.SaveKeyHelper(ctx, db.SaveKeyHelperParams{OwnerID: string(h.Owner), MachineID: h.MachineID, HelperID: h.ID, VerifyKey: h.Key,
		Statement: h.Statement, Signature: h.Sig, State: string(h.State), Round: int64(h.Round), Warned: string(h.Warned), ApprovedBy: string(approved),
		Unanswered: int64(h.Unanswered), RetryAt: msOrZero(h.RetryAt), CreatedAt: ms(h.CreatedAt), ChangedAt: ms(h.ChangedAt)}), "save a helper for keys")
}

func toKeyHelper(h db.KeyHelper) (*keydomain.Helper, error) {
	out := &keydomain.Helper{Owner: kernel.OwnerID(h.OwnerID), MachineID: h.MachineID, ID: h.HelperID, Key: h.VerifyKey, Statement: h.Statement,
		Sig: h.Signature, State: keydomain.HelperState(h.State), Round: int(h.Round), Warned: keywire.Admin(h.Warned), Unanswered: int(h.Unanswered),
		RetryAt: tmOrZero(h.RetryAt), CreatedAt: tm(h.CreatedAt), ChangedAt: tm(h.ChangedAt)}
	if err := json.Unmarshal([]byte(h.ApprovedBy), &out.ApprovedBy); err != nil {
		return nil, wrap(err, "read who allowed a helper for keys")
	}
	return out, nil
}
