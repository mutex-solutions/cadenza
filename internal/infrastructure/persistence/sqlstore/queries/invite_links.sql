-- name: CreateInviteLink :exec
INSERT INTO invite_links (id, token_hash, invited_by, created_at, expires_at, people)
VALUES (sqlc.arg(id), sqlc.arg(token_hash), sqlc.arg(invited_by), sqlc.arg(created_at), sqlc.arg(expires_at), sqlc.arg(people));

-- name: CountInvitePlaces :one
SELECT CAST(COALESCE(SUM(people), 0) AS BIGINT) FROM invite_links
WHERE invited_by = sqlc.arg(invited_by) AND created_at >= sqlc.arg(since);

-- name: EndInviteLink :execrows
UPDATE invite_links SET ended = 1 WHERE id = sqlc.arg(id) AND ended = 0;

-- name: CountOpenInviteLinks :one
-- A link works while whoever made it is an admin who isn't suspended. used_up
-- is 1 when every place was taken.
SELECT COUNT(CASE WHEN used < people AND ended = 0 AND expires_at > sqlc.arg(now)
  AND EXISTS (SELECT 1 FROM accounts a WHERE a.id = invite_links.invited_by AND a.role IN ('owner', 'admin') AND a.suspended_at IS NULL) THEN 1 END) AS still_open,
  COUNT(CASE WHEN used >= people THEN 1 END) AS used_up
FROM invite_links WHERE token_hash = sqlc.arg(token_hash);

-- name: TakeInvitePlace :execrows
-- Refuses what CountOpenInviteLinks doesn't count. PostgreSQL locks the maker's
-- account too (pgstatements).
UPDATE invite_links SET used = used + 1
WHERE token_hash = sqlc.arg(token_hash) AND used < people AND ended = 0 AND expires_at > sqlc.arg(now)
  AND EXISTS (SELECT 1 FROM accounts a WHERE a.id = invite_links.invited_by AND a.role IN ('owner', 'admin') AND a.suspended_at IS NULL);

-- name: RecordInviteJoin :exec
INSERT INTO invite_joins (link_id, place, member_id)
SELECT id, used, CAST(sqlc.arg(member_id) AS TEXT) FROM invite_links WHERE token_hash = sqlc.arg(token_hash);

-- name: CountInviteJoins :one
-- Whether member joined by the link.
SELECT COUNT(*) FROM invite_joins j JOIN invite_links l ON l.id = j.link_id
WHERE l.token_hash = sqlc.arg(token_hash) AND j.member_id = sqlc.arg(member_id);

-- name: ListInviteLinks :many
SELECT l.id, l.people, l.used, l.ended, l.expires_at, l.invited_by, CAST(COALESCE(j.member_id, '') AS TEXT) AS member_id
FROM invite_links l LEFT JOIN invite_joins j ON l.id = j.link_id
ORDER BY l.created_at DESC, l.id, j.place;
