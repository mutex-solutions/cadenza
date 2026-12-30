-- Links that let people into an artifact.

-- name: CreateShareLink :exec
INSERT INTO share_links (id, owner_id, artifact_id, name, role, one_person, token_hash, address_sealed, sent_to_sealed, ends_at, created_at, sender_name)
VALUES (sqlc.arg(id), sqlc.arg(owner_id), sqlc.arg(artifact_id), sqlc.arg(name), sqlc.arg(role), sqlc.arg(one_person), sqlc.arg(token_hash),
  sqlc.arg(address_sealed), sqlc.arg(sent_to_sealed), sqlc.arg(ends_at), sqlc.arg(created_at),
  COALESCE((SELECT p.name FROM share_profiles p WHERE p.owner_id = sqlc.arg(owner_id)), ''));

-- name: GetShareLink :one
-- Deleted ones too.
SELECT * FROM share_links WHERE id = sqlc.arg(id);

-- name: ListShareLinks :many
-- Without the links in emailed invitations (ListMailedLinks).
SELECT * FROM share_links WHERE owner_id = sqlc.arg(owner_id) AND artifact_id = sqlc.arg(artifact_id) AND sent_to_sealed = '' AND deleted_at = 0
ORDER BY created_at DESC, id DESC;

-- name: FindShareLink :one
-- The link with a token, and what it leads to; no row when that is closed to
-- everybody but its owner. Who asks is not looked at here.
SELECT sqlc.embed(l), t.title, t.kind, t.updated_at FROM share_links l
JOIN threads t ON t.id = l.artifact_id AND t.owner_id = l.owner_id
JOIN accounts o ON o.id = l.owner_id AND o.suspended_at IS NULL
WHERE l.token_hash = sqlc.arg(token_hash) AND l.deleted_at = 0
  AND NOT EXISTS (SELECT 1 FROM artifact_takedowns d WHERE d.artifact_id = l.artifact_id);

-- name: UpdateShareLink :execrows
UPDATE share_links SET name = sqlc.arg(name), token_hash = sqlc.arg(token_hash), address_sealed = sqlc.arg(address_sealed),
  ends_at = sqlc.arg(ends_at), off_at = sqlc.arg(off_at), deleted_at = sqlc.arg(deleted_at),
  used_by = sqlc.arg(used_by), used_at = sqlc.arg(used_at)
WHERE id = sqlc.arg(id) AND owner_id = sqlc.arg(owner_id) AND deleted_at = 0;

-- name: UseShareLink :execrows
-- One row for the first who accepts a link for one person, none for everybody after.
UPDATE share_links SET used_by = sqlc.arg(used_by), used_at = sqlc.arg(at)
WHERE id = sqlc.arg(id) AND token_hash = sqlc.arg(token_hash) AND one_person = 1 AND used_at = 0
  AND deleted_at = 0 AND off_at = 0 AND (ends_at = 0 OR ends_at > sqlc.arg(at));

-- name: AcceptShareLink :execrows
-- Never over a row that says removed or in: a link brings nobody back whom the
-- owner put out, and changes nothing for who is in.
INSERT INTO share_people (owner_id, artifact_id, person_id, role, state, came_by, link_id, created_at, accepted_at)
VALUES (sqlc.arg(owner_id), sqlc.arg(artifact_id), sqlc.arg(person_id), sqlc.arg(role), 'in', 'link', sqlc.arg(link_id), sqlc.arg(at), sqlc.arg(at))
ON CONFLICT (artifact_id, person_id) DO UPDATE SET role = excluded.role, state = 'in', came_by = 'link', link_id = excluded.link_id,
  sent_to_sealed = '', ends_at = 0, accepted_at = excluded.accepted_at
WHERE share_people.owner_id = excluded.owner_id AND share_people.state IN ('invited', 'declined', 'left');
