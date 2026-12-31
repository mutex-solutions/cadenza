package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/store/db"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
)

func (r *repo) GetOwner(ctx context.Context) (*accessdomain.Owner, error) {
	o, err := r.q.GetOwner(ctx)
	if err := notFound(err, "owner"); err != nil {
		return nil, err
	}
	return &accessdomain.Owner{ID: kernel.OwnerID(o.ID), PasswordHash: o.PasswordHash, CreatedAt: tm(o.CreatedAt), EmailSetup: o.EmailSetup != 0}, nil
}

func (r *repo) CreateOwner(ctx context.Context, o *accessdomain.Owner) error {
	emailSetup := int64(0)
	if o.EmailSetup {
		emailSetup = 1
	}
	err := r.q.CreateOwner(ctx, db.CreateOwnerParams{ID: string(o.ID), PasswordHash: o.PasswordHash, CreatedAt: ms(o.CreatedAt), EmailSetup: emailSetup})
	if sqlstore.IsUniqueViolation(err) {
		return access.OwnerAlreadySet()
	}
	return wrap(err, "create owner")
}

func (r *repo) UpdateOwnerPassword(ctx context.Context, id kernel.OwnerID, passwordHash string) error {
	n, err := r.q.UpdateOwnerPassword(ctx, db.UpdateOwnerPasswordParams{ID: string(id), PasswordHash: passwordHash})
	return oneRow(n, err, "owner", "update owner password")
}

func (r *repo) CreateWebSession(ctx context.Context, s *accessdomain.WebSession) error {
	return wrap(r.q.CreateWebSession(ctx, db.CreateWebSessionParams{TokenHash: s.TokenHash, OwnerID: string(s.Owner),
		CreatedAt: ms(s.CreatedAt), ExpiresAt: ms(s.ExpiresAt), DeviceID: s.DeviceID}), "create web session")
}

func (r *repo) GetWebSession(ctx context.Context, tokenHash string) (*accessdomain.WebSession, error) {
	s, err := r.q.GetWebSession(ctx, tokenHash)
	if err := notFound(err, "web session"); err != nil {
		return nil, err
	}
	return &accessdomain.WebSession{TokenHash: s.TokenHash, Owner: kernel.OwnerID(s.OwnerID), DeviceID: s.DeviceID,
		CreatedAt: tm(s.CreatedAt), ExpiresAt: tm(s.ExpiresAt)}, nil
}

func (r *repo) DeleteWebSession(ctx context.Context, tokenHash string, at time.Time) error {
	ended, err := r.q.DeleteWebSession(ctx, tokenHash)
	r.returned(err, 1)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err := r.ended(err); err != nil {
		return wrap(err, "delete web session")
	}
	return r.webSessionsEnded(ctx, kernel.OwnerID(ended.OwnerID), at, []string{tokenHash}, ended.DeviceID)
}

func toMachine(m db.Machine) *accessdomain.Machine {
	return &accessdomain.Machine{ID: m.ID, Owner: kernel.OwnerID(m.OwnerID), Name: m.Name, KeyHash: m.KeyHash,
		CreatedAt: tm(m.CreatedAt), LastSeenAt: tm(m.LastSeenAt), RemovedAt: nullTime(m.RemovedAt), ApprovedBy: m.ApprovedBy}
}

func (r *repo) CreateMachine(ctx context.Context, m *accessdomain.Machine) error {
	return wrap(r.q.CreateMachine(ctx, db.CreateMachineParams{ID: m.ID, OwnerID: string(m.Owner), Name: m.Name, KeyHash: m.KeyHash,
		CreatedAt: ms(m.CreatedAt), LastSeenAt: ms(m.LastSeenAt), RemovedAt: nullMS(m.RemovedAt), ApprovedBy: m.ApprovedBy}), "create machine")
}

func (r *repo) GetMachine(ctx context.Context, owner kernel.OwnerID, id string) (*accessdomain.Machine, error) {
	m, err := r.q.GetMachine(ctx, db.GetMachineParams{OwnerID: string(owner), ID: id})
	if err := notFound(err, "machine"); err != nil {
		return nil, err
	}
	return toMachine(m), nil
}

func (r *repo) GetMachineByKeyHash(ctx context.Context, keyHash string) (*accessdomain.Machine, error) {
	m, err := r.q.GetMachineByKeyHash(ctx, keyHash)
	if err := notFound(err, "machine"); err != nil {
		return nil, err
	}
	return toMachine(m), nil
}

func (r *repo) TouchMachine(ctx context.Context, id string, at time.Time) error {
	return wrap(r.q.TouchMachine(ctx, db.TouchMachineParams{ID: id, LastSeenAt: ms(at)}), "touch machine")
}

func (r *repo) RenameMachine(ctx context.Context, owner kernel.OwnerID, id, name string) error {
	n, err := r.q.RenameMachine(ctx, db.RenameMachineParams{OwnerID: string(owner), ID: id, Name: name})
	return liveMachine(n, err, id, "rename machine")
}

func (r *repo) SetMachineKey(ctx context.Context, owner kernel.OwnerID, id, keyHash string) error {
	n, err := r.q.SetMachineKey(ctx, db.SetMachineKeyParams{OwnerID: string(owner), ID: id, KeyHash: keyHash})
	return liveMachine(n, err, id, "set machine key")
}

func (r *repo) RemoveMachine(ctx context.Context, owner kernel.OwnerID, id string, at time.Time) error {
	n, err := r.q.RemoveMachine(ctx, db.RemoveMachineParams{OwnerID: string(owner), ID: id, RemovedAt: nullMS(&at)})
	return liveMachine(n, err, id, "remove machine")
}

func (r *repo) RevokeMachineSessions(ctx context.Context, owner kernel.OwnerID, machineID string, at time.Time) error {
	return wrap(r.q.RevokeMachineSessions(ctx, db.RevokeMachineSessionsParams{OwnerID: string(owner), MachineID: machineID,
		RevokedAt: nullMS(&at)}), "revoke the machine's sessions")
}

// liveMachine is the error of a change to a machine that isn't removed: n
// rows changed, NotFound if none.
func liveMachine(n int64, err error, id, what string) error {
	if err != nil {
		return wrap(err, what)
	}
	if n == 0 {
		return kernel.NotFound("machine %s not found or removed", id)
	}
	return nil
}

func (r *repo) ListMachines(ctx context.Context, owner kernel.OwnerID) ([]access.MachineRow, error) {
	rows, err := r.q.ListMachines(ctx, string(owner))
	if err != nil {
		return nil, wrap(err, "list machines")
	}
	out := make([]access.MachineRow, 0, len(rows))
	for _, m := range rows {
		mm := toMachine(db.Machine{ID: m.ID, OwnerID: m.OwnerID, Name: m.Name, KeyHash: m.KeyHash, CreatedAt: m.CreatedAt,
			LastSeenAt: m.LastSeenAt, RemovedAt: m.RemovedAt, ApprovedBy: m.ApprovedBy})
		out = append(out, access.MachineRow{Machine: *mm, Sessions: int(m.SessionCount)})
	}
	return out, nil
}

func (r *repo) openPairing(p db.Pairing) (*accessdomain.Pairing, error) {
	var err error
	p.Code, p.SecretHash, err = r.vault.OpenCode("pairings", p.ID, p.Code, p.SecretHash)
	if err != nil {
		return nil, err
	}
	return &accessdomain.Pairing{ID: p.ID, Code: p.Code, SecretHash: p.SecretHash, Hostname: p.Hostname, Status: p.Status,
		PrivateOrigin: p.PrivateOrigin, Source: p.Source, Owner: kernel.OwnerID(p.OwnerID), MachineID: p.MachineID, MachineName: p.MachineName,
		CreatedAt: tm(p.CreatedAt), ExpiresAt: tm(p.ExpiresAt)}, nil
}

func (r *repo) CreatePairing(ctx context.Context, p *accessdomain.Pairing) error {
	code, hash := r.vault.SealCode("pairings", p.ID, p.Code, p.SecretHash)
	return wrap(r.q.CreatePairing(ctx, db.CreatePairingParams{ID: p.ID, Code: code, SecretHash: hash, Hostname: p.Hostname,
		Status: p.Status, OwnerID: string(p.Owner), MachineID: p.MachineID, MachineName: p.MachineName,
		PrivateOrigin: p.PrivateOrigin, Source: p.Source, CreatedAt: ms(p.CreatedAt), ExpiresAt: ms(p.ExpiresAt)}), "create pairing")
}

func (r *repo) CountLivePairings(ctx context.Context, code string, now time.Time) (int, error) {
	n, err := r.q.CountLivePairings(ctx, db.CountLivePairingsParams{Code: r.vault.CodeTag("pairings", code), Now: ms(now)})
	return int(n), wrap(err, "count live pairings")
}

func (r *repo) CountListedPairingsFrom(ctx context.Context, source string, now time.Time) (int, error) {
	n, err := r.q.CountListedPairingsFrom(ctx, db.CountListedPairingsFromParams{Source: source, Now: ms(now)})
	return int(n), wrap(err, "count listed pairings")
}

func (r *repo) DeleteOldPairings(ctx context.Context, before, uncollectedBefore time.Time) (int, error) {
	n, err := r.q.DeleteOldPairings(ctx, db.DeleteOldPairingsParams{Before: ms(before), UncollectedBefore: ms(uncollectedBefore)})
	if err != nil || n == 0 {
		return 0, wrap(err, "delete old pairings")
	}
	return int(n), wrap(r.q.DeleteUncollectedMachines(ctx), "delete machines that never fetched their key")
}

func (r *repo) DeleteKeysWithoutAccount(ctx context.Context) (machines, hostKeys int, err error) {
	m, err := r.q.DeleteMachinesWithoutAccount(ctx)
	if err != nil {
		return 0, 0, wrap(err, "delete machines without an account")
	}
	k, err := r.q.DeleteHostKeysWithoutAccount(ctx)
	return int(m), int(k), wrap(err, "delete host keys without an account")
}

func (r *repo) GetPairing(ctx context.Context, id string) (*accessdomain.Pairing, error) {
	p, err := r.q.GetPairing(ctx, id)
	if err := notFound(err, "pairing"); err != nil {
		return nil, err
	}
	return r.openPairing(p)
}

func (r *repo) GetPendingPairingByCode(ctx context.Context, code string) (*accessdomain.Pairing, error) {
	p, err := r.q.GetPendingPairingByCode(ctx, r.vault.CodeTag("pairings", code))
	if err := notFound(err, "pairing"); err != nil {
		return nil, err
	}
	return r.openPairing(p)
}

func (r *repo) ListPendingPairings(ctx context.Context, now time.Time) ([]accessdomain.Pairing, error) {
	rows, err := r.q.ListPendingPairings(ctx, ms(now))
	if err != nil {
		return nil, wrap(err, "list pending pairings")
	}
	return openRows(rows, r.openPairing)
}

func (r *repo) UpdatePairing(ctx context.Context, p *accessdomain.Pairing, from string) error {
	n, err := r.q.UpdatePairing(ctx, db.UpdatePairingParams{ID: p.ID, Status: p.Status, OwnerID: string(p.Owner),
		MachineID: p.MachineID, MachineName: p.MachineName, FromStatus: from})
	if err != nil {
		return wrap(err, "update pairing")
	}
	if n == 0 {
		return kernel.Conflict("this pairing was already used").WithFix("run `cadenza login` again")
	}
	return nil
}

func toSession(s db.AgentSession) *accessdomain.AgentSession {
	return &accessdomain.AgentSession{ID: s.ID, Owner: kernel.OwnerID(s.OwnerID), MachineID: s.MachineID, Agent: s.Agent,
		ExternalID: s.ExternalID, Cwd: s.Cwd, Repo: s.Repo, KeyHash: s.KeyHash, CreatedAt: tm(s.CreatedAt),
		LastUsedAt: tm(s.LastUsedAt), RevokedAt: nullTime(s.RevokedAt)}
}

func (r *repo) GetAgentSessionByExternal(ctx context.Context, machineID, agent, externalID string) (*accessdomain.AgentSession, error) {
	s, err := r.q.GetAgentSessionByExternal(ctx, db.GetAgentSessionByExternalParams{MachineID: machineID, Agent: agent, ExternalID: externalID})
	if err := notFound(err, "agent session"); err != nil {
		return nil, err
	}
	return toSession(s), nil
}

func (r *repo) BeforeNewSession(ctx context.Context, machineID, agent, externalID string, usedSince time.Time) (access.BeforeNewSession, error) {
	n, err := r.q.BeforeNewAgentSession(ctx, db.BeforeNewAgentSessionParams{MachineID: machineID, Agent: agent, ExternalID: externalID,
		UsedSince: ms(usedSince)})
	return access.BeforeNewSession{Revoked: n.Revoked > 0, Live: int(n.Live)}, wrap(err, "count a machine's agent sessions")
}

func (r *repo) GetAgentSessionByKeyHash(ctx context.Context, keyHash string) (*accessdomain.AgentSession, *accessdomain.Machine, error) {
	x, err := r.q.GetAgentSessionByKeyHash(ctx, keyHash)
	if err := notFound(err, "agent session"); err != nil {
		return nil, nil, err
	}
	return toSession(x.AgentSession), toMachine(x.Machine), nil
}

func (r *repo) GetAgentSession(ctx context.Context, owner kernel.OwnerID, id string) (*accessdomain.AgentSession, error) {
	s, err := r.q.GetAgentSession(ctx, db.GetAgentSessionParams{OwnerID: string(owner), ID: id})
	if err := notFound(err, "agent session"); err != nil {
		return nil, err
	}
	return toSession(s), nil
}

func (r *repo) GetAgentSessionNamed(ctx context.Context, owner kernel.OwnerID, id string) (*accessdomain.AgentSession, string, error) {
	row, err := r.q.GetAgentSessionNamed(ctx, db.GetAgentSessionNamedParams{OwnerID: string(owner), ID: id})
	if err := notFound(err, "agent session"); err != nil {
		return nil, "", err
	}
	return toSession(row.AgentSession), row.MachineName, nil
}

func (r *repo) CreateAgentSession(ctx context.Context, s *accessdomain.AgentSession) error {
	err := r.q.CreateAgentSession(ctx, db.CreateAgentSessionParams{ID: s.ID, OwnerID: string(s.Owner), MachineID: s.MachineID,
		Agent: s.Agent, ExternalID: s.ExternalID, Cwd: s.Cwd, Repo: s.Repo, KeyHash: s.KeyHash, CreatedAt: ms(s.CreatedAt),
		LastUsedAt: ms(s.LastUsedAt), RevokedAt: nullMS(s.RevokedAt)})
	if sqlstore.IsUniqueViolation(err) {
		return kernel.Conflict("an agent session with this id exists already")
	}
	return wrap(err, "create agent session")
}

func (r *repo) TouchAgentSession(ctx context.Context, id string, at time.Time) error {
	return wrap(r.q.TouchAgentSession(ctx, db.TouchAgentSessionParams{ID: id, LastUsedAt: ms(at)}), "touch agent session")
}

func (r *repo) RekeyAgentSession(ctx context.Context, k access.Rekey) (bool, error) {
	n, err := r.q.RekeyAgentSession(ctx, db.RekeyAgentSessionParams{ID: k.SessionID, KeyHash: k.KeyHash, Cwd: k.Cwd, Repo: k.Repo,
		LastUsedAt: ms(k.At)})
	return n > 0, wrap(err, "rekey agent session")
}

func (r *repo) RevokeAgentSession(ctx context.Context, owner kernel.OwnerID, id string, at time.Time) (bool, error) {
	n, err := r.q.RevokeAgentSession(ctx, db.RevokeAgentSessionParams{OwnerID: string(owner), ID: id, RevokedAt: nullMS(&at)})
	if err != nil || n == 0 {
		return false, wrap(err, "revoke agent session")
	}
	// In the same transaction: no sealed key waits for a session that ended.
	err = r.q.EndSessionKeyRequests(ctx, db.EndSessionKeyRequestsParams{OwnerID: string(owner), SessionID: id, ClosedAt: nullMS(&at)})
	return err == nil, wrap(err, "end the session's requests for keys")
}

func (r *repo) ListAgentSessions(ctx context.Context, owner kernel.OwnerID, limit int) ([]access.SessionRow, error) {
	rows, err := r.q.ListAgentSessions(ctx, db.ListAgentSessionsParams{OwnerID: string(owner), RowLimit: int64(limit)})
	if err != nil {
		return nil, wrap(err, "list agent sessions")
	}
	out := make([]access.SessionRow, 0, len(rows))
	for _, x := range rows {
		s := toSession(db.AgentSession{ID: x.ID, OwnerID: x.OwnerID, MachineID: x.MachineID, Agent: x.Agent, ExternalID: x.ExternalID,
			Cwd: x.Cwd, Repo: x.Repo, KeyHash: x.KeyHash, CreatedAt: x.CreatedAt, LastUsedAt: x.LastUsedAt, RevokedAt: x.RevokedAt})
		out = append(out, access.SessionRow{AgentSession: *s, MachineName: x.MachineName, MachineApprovedBy: x.MachineApprovedBy})
	}
	return out, nil
}

// DeleteUnusedSessions finds the sessions outside the write, which on SQLite
// everybody else would wait for; one used meanwhile stays.
func (r *repo) DeleteUnusedSessions(ctx context.Context, before time.Time, limit int) (int, error) {
	ids, err := r.q.ListUnusedAgentSessions(ctx, db.ListUnusedAgentSessionsParams{Before: ms(before), RowLimit: int64(limit)})
	if err != nil || len(ids) == 0 {
		return 0, wrap(err, "list unused agent sessions")
	}
	query, args := sqlstore.DeleteSessionsSQL(r.dialect, ids, ms(before))
	res, err := r.write.ExecContext(ctx, query, args...)
	if err != nil {
		return 0, wrap(err, "delete unused agent sessions")
	}
	n, err := res.RowsAffected()
	return int(n), wrap(err, "delete unused agent sessions")
}

func (a accessStore) CountActiveSessions(ctx context.Context, owner kernel.OwnerID, since time.Time, readers permissiondomain.ReaderSet) (int, error) {
	query, args := sqlstore.ActiveSessionsSQL(a.s.dialect, string(owner), ms(since), readers)
	var count int
	err := a.s.p.QueryRowContext(ctx, query, args...).Scan(&count)
	return count, wrap(err, "count active sessions")
}

func (r *repo) DeleteOwnerWebSessions(ctx context.Context, owner kernel.OwnerID, at time.Time) error {
	hashes, err := r.q.DeleteOwnerWebSessions(ctx, string(owner))
	r.returned(err, len(hashes))
	if err := r.ended(err); err != nil {
		return wrap(err, "end owner sessions")
	}
	return r.webSessionsEnded(ctx, owner, at, hashes)
}
