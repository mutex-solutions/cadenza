-- Giving an artifact to somebody by name: their row, and the link an email
-- carries. A mailed link is a row of share_links with sent_to_sealed: only the
-- account with that confirmed address may use it, once.

-- name: GetSharePerson :one
SELECT * FROM share_people WHERE artifact_id = sqlc.arg(artifact_id) AND person_id = sqlc.arg(person_id);

-- name: PutSharePerson :exec
-- The whole row as the owner's giving, or the person's answer, leaves it.
INSERT INTO share_people (owner_id, artifact_id, person_id, role, state, came_by, link_id, sent_to_sealed, ends_at, owner_set, created_at, accepted_at)
VALUES (sqlc.arg(owner_id), sqlc.arg(artifact_id), sqlc.arg(person_id), sqlc.arg(role), sqlc.arg(state), sqlc.arg(came_by), sqlc.arg(link_id),
  sqlc.arg(sent_to_sealed), sqlc.arg(ends_at), sqlc.arg(owner_set), sqlc.arg(created_at), sqlc.arg(accepted_at))
ON CONFLICT (artifact_id, person_id) DO UPDATE SET role = excluded.role, state = excluded.state, came_by = excluded.came_by,
  link_id = excluded.link_id, sent_to_sealed = excluded.sent_to_sealed, ends_at = excluded.ends_at, owner_set = excluded.owner_set,
  created_at = excluded.created_at, accepted_at = excluded.accepted_at
WHERE share_people.owner_id = excluded.owner_id;

-- name: CreateMailedLink :exec
INSERT INTO share_links (id, owner_id, artifact_id, role, one_person, token_hash, address_sealed, sent_to_sealed, ends_at, created_at)
VALUES (sqlc.arg(id), sqlc.arg(owner_id), sqlc.arg(artifact_id), sqlc.arg(role), 1, sqlc.arg(token_hash), sqlc.arg(address_sealed),
  sqlc.arg(sent_to_sealed), sqlc.arg(ends_at), sqlc.arg(created_at));

-- name: GetMailedLink :one
SELECT * FROM share_links WHERE id = sqlc.arg(id) AND sent_to_sealed <> '';

-- name: ListMailedLinks :many
SELECT * FROM share_links
WHERE owner_id = sqlc.arg(owner_id) AND artifact_id = sqlc.arg(artifact_id) AND sent_to_sealed <> '' AND deleted_at = 0
ORDER BY created_at, id;

-- name: SetMailedLinkRole :exec
UPDATE share_links SET role = sqlc.arg(role) WHERE id = sqlc.arg(id) AND sent_to_sealed <> '';

-- name: CloseMailedLink :exec
UPDATE share_links SET deleted_at = sqlc.arg(at) WHERE id = sqlc.arg(id) AND sent_to_sealed <> '' AND deleted_at = 0;

-- name: UseMailedLink :exec
-- The first who comes in by it has it.
UPDATE share_links SET used_by = sqlc.arg(used_by), used_at = sqlc.arg(used_at)
WHERE id = sqlc.arg(id) AND sent_to_sealed <> '' AND used_at = 0;

-- name: CountGivenByHandleSince :one
SELECT COUNT(*) FROM share_people
WHERE owner_id = sqlc.arg(owner_id) AND came_by = 'handle' AND created_at >= sqlc.arg(since);

-- name: CountMailedLinksSince :one
SELECT COUNT(*) FROM share_links
WHERE owner_id = sqlc.arg(owner_id) AND sent_to_sealed <> '' AND created_at >= sqlc.arg(since);
