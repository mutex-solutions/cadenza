-- Accounts, invites, quotas, reports and the admins' log (package account).

-- name: CreateAccount :exec
INSERT INTO accounts (id, email, pending_email, name, role, role_from_sso, created_at, suspended_at)
VALUES (sqlc.arg(id), sqlc.arg(email), sqlc.arg(pending_email), sqlc.arg(name), sqlc.arg(role), sqlc.arg(role_from_sso), sqlc.arg(created_at), NULL);

-- name: GetAccount :one
SELECT * FROM accounts WHERE id = sqlc.arg(id);

-- name: GetTwoAccounts :many
SELECT * FROM accounts WHERE id = sqlc.arg(first) OR id = sqlc.arg(second);

-- name: GetAccountByEmail :one
-- Only verified addresses live in email; a pending address never matches.
SELECT * FROM accounts WHERE email = sqlc.arg(email) AND email <> '';

-- name: ListAccounts :many
SELECT * FROM accounts ORDER BY created_at, id;

-- name: CountAccounts :one
SELECT COUNT(*) FROM accounts;

-- name: ListSuspendedAccounts :many
SELECT id FROM accounts WHERE suspended_at IS NOT NULL;

-- name: SetAccountRole :execrows
UPDATE accounts SET role = sqlc.arg(role), role_from_sso = sqlc.arg(role_from_sso) WHERE id = sqlc.arg(id) AND role <> 'owner';

-- name: SetAccountSuspended :execrows
UPDATE accounts SET suspended_at = sqlc.narg(suspended_at) WHERE id = sqlc.arg(id) AND role <> 'owner';

-- name: OwnersWithoutAccount :many
SELECT o.id, o.created_at FROM owners o LEFT JOIN accounts a ON a.id = o.id WHERE a.id IS NULL ORDER BY o.created_at;

-- name: CountArtifactsByAccount :many
-- Match CountArtifactsAndDrafts: only an unpublished draft reserves a place.
-- Count in each owner index's order. An account can have a row from each.
SELECT owner_id, COUNT(*) AS n FROM threads GROUP BY owner_id
UNION ALL
SELECT owner_id, COUNT(*) AS n FROM drafts WHERE artifact_id = '' GROUP BY owner_id;

-- name: CountMachinesByAccount :many
SELECT owner_id, COUNT(*) AS n FROM machines WHERE removed_at IS NULL GROUP BY owner_id;

-- name: LastActiveByAccount :many
SELECT owner_id, CAST(MAX(at) AS BIGINT) AS n FROM (
  SELECT owner_id, last_used_at AS at FROM signin_devices
  UNION ALL SELECT owner_id, last_seen_at AS at FROM machines
  UNION ALL SELECT owner_id, last_used_at AS at FROM agent_sessions
) AS seen GROUP BY owner_id;

-- name: CountArtifacts :one
SELECT COUNT(*) FROM threads WHERE owner_id = sqlc.arg(owner_id);

-- name: SumStoredBytes :one
-- files are all on record, also those nothing uses (sqlstore/filebytes.go).
SELECT CAST(COALESCE((SELECT SUM(f.size) FROM files f WHERE f.owner_id = sqlc.arg(owner_id)), 0) AS BIGINT) AS files,
  CAST(COALESCE((SELECT SUM(octet_length(t.definition)) FROM templates t WHERE t.owner_id = sqlc.arg(owner_id)), 0)
    + COALESCE((SELECT SUM(octet_length(b.definition)) FROM blocks b WHERE b.owner_id = sqlc.arg(owner_id)), 0) AS BIGINT) AS definitions,
  CAST(COALESCE((SELECT SUM(octet_length(p.summary) + octet_length(p.summary_html)
    + COALESCE((SELECT SUM(octet_length(a.data) + octet_length(a.view)) FROM attachments a WHERE a.post_id = p.id), 0))
    FROM (
      SELECT owner_id, id FROM threads
      UNION ALL SELECT owner_id, artifact_id AS id FROM deleted_artifacts
    ) t JOIN settings s ON s.key = 'file_origin:' || t.owner_id || ':' || t.id JOIN posts p ON p.thread_id = t.id AND p.owner_id = t.owner_id
    WHERE t.owner_id = sqlc.arg(owner_id)), 0) AS BIGINT) AS opened,
  CAST((SELECT COUNT(*) FROM machines m WHERE m.owner_id = sqlc.arg(owner_id) AND m.removed_at IS NULL) AS BIGINT) AS machines;

-- name: StoredKeys :many
-- The files, templates and blocks an import finds in the account.
SELECT CAST('file' AS TEXT) AS kind, f.sha256 AS name, CAST(0 AS BIGINT) AS version FROM files f WHERE f.owner_id = sqlc.arg(owner_id)
UNION ALL SELECT 'template', t.name, t.version FROM templates t WHERE t.owner_id = sqlc.arg(owner_id)
UNION ALL SELECT 'block', b.name, b.version FROM blocks b WHERE b.owner_id = sqlc.arg(owner_id);

-- name: SumAllStoredBytes :one
SELECT CAST(COALESCE((SELECT SUM(size) FROM files), 0) + COALESCE((SELECT SUM(octet_length(definition)) FROM templates), 0)
  + COALESCE((SELECT SUM(octet_length(definition)) FROM blocks), 0) AS BIGINT);

-- name: QuotaFor :one
SELECT max_artifacts, max_bytes FROM quotas WHERE owner_id = sqlc.arg(owner_id);

-- name: ListQuotas :many
SELECT * FROM quotas;

-- name: UpsertQuota :exec
INSERT INTO quotas (owner_id, max_artifacts, max_bytes, updated_at)
VALUES (sqlc.arg(owner_id), sqlc.arg(max_artifacts), sqlc.arg(max_bytes), sqlc.arg(updated_at))
ON CONFLICT (owner_id) DO UPDATE SET max_artifacts = excluded.max_artifacts, max_bytes = excluded.max_bytes,
  updated_at = excluded.updated_at;

-- name: DeleteQuota :exec
DELETE FROM quotas WHERE owner_id = sqlc.arg(owner_id);

-- name: CreateInvite :exec
INSERT INTO invites (id, token_hash, email, role, invited_by, created_at, expires_at, accepted_by, closed_at)
VALUES (sqlc.arg(id), sqlc.arg(token_hash), sqlc.arg(email), sqlc.arg(role), sqlc.arg(invited_by), sqlc.arg(created_at),
  sqlc.arg(expires_at), '', NULL);

-- name: GetInviteByToken :one
-- by_admin is 1 while whoever sent it is an admin who isn't suspended.
SELECT sqlc.embed(invites), (SELECT COUNT(*) FROM accounts a WHERE a.id = invites.invited_by
  AND a.role IN ('owner', 'admin') AND a.suspended_at IS NULL) AS by_admin
FROM invites WHERE token_hash = sqlc.arg(token_hash);

-- name: ListOpenInvites :many
SELECT * FROM invites WHERE closed_at IS NULL AND expires_at > sqlc.arg(now) ORDER BY created_at DESC, id;

-- name: CountInvitesSince :one
SELECT COUNT(*) FROM invites WHERE invited_by = sqlc.arg(invited_by) AND created_at >= sqlc.arg(since);

-- name: CloseInvite :execrows
UPDATE invites SET closed_at = sqlc.arg(closed_at) WHERE id = sqlc.arg(id) AND closed_at IS NULL;

-- name: AcceptInvite :execrows
-- Only while whoever sent it is an admin who isn't suspended. PostgreSQL locks
-- the sender's account too (pgstatements).
UPDATE invites SET closed_at = sqlc.arg(closed_at), accepted_by = sqlc.arg(accepted_by)
WHERE invites.id = sqlc.arg(id) AND closed_at IS NULL
  AND EXISTS (SELECT 1 FROM accounts a WHERE a.id = invites.invited_by AND a.role IN ('owner', 'admin') AND a.suspended_at IS NULL);

-- name: CloseInvitesTo :exec
UPDATE invites SET closed_at = sqlc.arg(closed_at) WHERE email = sqlc.arg(email) AND closed_at IS NULL;

-- name: InviteStopped :one
SELECT COUNT(*) FROM invite_stops WHERE email = sqlc.arg(email);

-- name: RemoveInviteStop :exec
DELETE FROM invite_stops WHERE email = sqlc.arg(email);

-- name: AddInviteStop :exec
INSERT INTO invite_stops (email, created_at) VALUES (sqlc.arg(email), sqlc.arg(created_at)) ON CONFLICT (email) DO NOTHING;

-- name: CreateAccountReport :exec
INSERT INTO account_reports (id, kind, account_id, target_ref, title, reason, reporter, snapshot, status, handled_by, note, created_at, closed_at,
  shown_at, seen_version, reporter_id)
VALUES (sqlc.arg(id), sqlc.arg(kind), sqlc.arg(account_id), sqlc.arg(target_ref), sqlc.arg(title), sqlc.arg(reason),
  sqlc.arg(reporter), sqlc.arg(snapshot), 'open', '', '', sqlc.arg(created_at), NULL,
  sqlc.arg(shown_at), sqlc.arg(seen_version), sqlc.arg(reporter_id));

-- name: GetAccountReport :one
SELECT * FROM account_reports WHERE id = sqlc.arg(id);

-- name: ListAccountReports :many
SELECT id, kind, account_id, target_ref, title, reason, reporter, status, handled_by, note, created_at, closed_at
FROM account_reports ORDER BY CASE WHEN status = 'open' THEN 0 ELSE 1 END, created_at DESC, id LIMIT 200;

-- name: CountOpenAccountReports :one
SELECT COUNT(*) FROM account_reports WHERE status = 'open';

-- name: OpenAccountReportOn :one
SELECT id FROM account_reports WHERE status = 'open' AND kind = sqlc.arg(kind) AND target_ref = sqlc.arg(target_ref)
AND snapshot = sqlc.arg(snapshot) AND reporter_id = sqlc.arg(reporter_id)
ORDER BY created_at, id LIMIT 1;

-- name: AddToAccountReport :execrows
UPDATE account_reports SET reason = sqlc.arg(reason), seen_version = sqlc.arg(seen_version)
WHERE id = sqlc.arg(id) AND status = 'open';

-- name: ClaimAccountReport :execrows
UPDATE account_reports SET handled_by = sqlc.arg(handled_by) WHERE account_reports.id = sqlc.arg(id) AND account_reports.status = 'open'
AND (handled_by = account_id OR NOT EXISTS (SELECT 1 FROM accounts a WHERE a.id = account_reports.handled_by
  AND a.role IN ('owner', 'admin') AND a.suspended_at IS NULL));

-- name: ReleaseAccountReports :exec
UPDATE account_reports SET handled_by = '' WHERE handled_by = sqlc.arg(admin) AND status = 'open';

-- name: CloseAccountReport :execrows
UPDATE account_reports SET status = sqlc.arg(status), note = sqlc.arg(note), closed_at = sqlc.arg(closed_at)
WHERE id = sqlc.arg(id) AND status = 'open' AND handled_by = sqlc.arg(handled_by);

-- name: AddAdminAction :exec
INSERT INTO admin_log (id, at, actor, action, target, detail)
VALUES (sqlc.arg(id), sqlc.arg(at), sqlc.arg(actor), sqlc.arg(action), sqlc.arg(target), sqlc.arg(detail));

-- name: CountAdminActions :one
SELECT COUNT(*) FROM admin_log
WHERE at > sqlc.arg(since) AND actor = sqlc.arg(actor) AND action = sqlc.arg(action) AND target = sqlc.arg(target);

-- name: ListAdminActions :many
-- One page, newest first, with what the server still knows of the accounts
-- and the revoked invites it names.
SELECT l.id, l.at, l.actor, l.action, l.target, l.detail,
  a.id AS actor_id, CAST(COALESCE(a.name, '') AS TEXT) AS actor_name, CAST(COALESCE(a.email, '') AS TEXT) AS actor_email, CAST(COALESCE(a.role, '') AS TEXT) AS actor_role,
  t.id AS target_id, CAST(COALESCE(t.name, '') AS TEXT) AS target_name, CAST(COALESCE(t.email, '') AS TEXT) AS target_email, CAST(COALESCE(t.role, '') AS TEXT) AS target_role,
  CAST(COALESCE(i.email, '') AS TEXT) AS invite_email
FROM admin_log l LEFT JOIN accounts a ON a.id = l.actor LEFT JOIN accounts t ON t.id = l.target
  LEFT JOIN invites i ON i.id = l.target AND l.action = 'invite-revoke'
WHERE l.at <= CAST(sqlc.arg(before_at) AS BIGINT) AND (l.at < CAST(sqlc.arg(before_at) AS BIGINT) OR l.id < CAST(sqlc.arg(before_id) AS TEXT))
ORDER BY l.at DESC, l.id DESC LIMIT CAST(sqlc.arg(row_limit) AS BIGINT);
