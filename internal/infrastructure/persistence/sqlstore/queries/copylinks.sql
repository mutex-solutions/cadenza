-- name: GetCopyByToken :one
-- The copy a link leads to, by the fingerprint of the link's token.
SELECT * FROM copies WHERE token_hash = sqlc.arg(token_hash) AND token_hash <> '';

-- name: SetCopyDoor :exec
-- A new copy's link: its fingerprint, its sealed address and whether it is for
-- one person.
UPDATE copies SET one_person = sqlc.arg(one_person), token_hash = sqlc.arg(token_hash), address_sealed = sqlc.arg(address_sealed)
WHERE id = sqlc.arg(id) AND removed_at IS NULL;

-- name: RenewCopyDoor :execrows
-- A new address in place of the one with the fingerprint old_hash. Nobody has
-- used it yet; whoever came by the old one keeps the copy. 0 rows means that
-- it was renewed or removed meanwhile.
UPDATE copies SET token_hash = sqlc.arg(token_hash), address_sealed = sqlc.arg(address_sealed), used_by = '', used_at = 0
WHERE id = sqlc.arg(id) AND token_hash = sqlc.arg(old_hash) AND removed_at IS NULL;

-- name: UseCopyDoor :execrows
-- The first who accepts a link for one person. 0 rows means that somebody was
-- first, or that the link got another address.
UPDATE copies SET used_by = sqlc.arg(used_by), used_at = sqlc.arg(used_at)
WHERE id = sqlc.arg(id) AND token_hash = sqlc.arg(token_hash) AND one_person = 1 AND used_at = 0 AND removed_at IS NULL;

-- name: AcceptCopy :execrows
-- Somebody accepted a copy by its link. 0 rows means that its sender took them
-- out, which no link undoes.
INSERT INTO copy_recipients (copy_id, person_id, state, prev_state, opened_at, delivered, created_at, updated_at, accepted_at)
VALUES (sqlc.arg(copy_id), sqlc.arg(person_id), 'accepted', '', 0, 0, sqlc.arg(accepted_at), sqlc.arg(accepted_at), sqlc.arg(accepted_at))
ON CONFLICT (copy_id, person_id) DO UPDATE SET state = excluded.state, prev_state = excluded.prev_state, updated_at = excluded.updated_at
WHERE copy_recipients.state <> 'taken_out';

-- name: ListCopyReaders :many
-- Who accepted a copy by its link and was not taken out, the first first,
-- after the (accepted_at, person_id) of the last one read. Whoever took it out
-- of their own library is there too: its sender isn't told.
SELECT r.person_id, r.accepted_at, COALESCE(p.handle, '') AS handle, COALESCE(p.name, '') AS name
FROM copy_recipients r LEFT JOIN share_profiles p ON p.owner_id = r.person_id
WHERE r.copy_id = sqlc.arg(copy_id) AND r.accepted_at > 0 AND r.state <> 'taken_out'
  AND (r.accepted_at > sqlc.arg(after_at) OR (r.accepted_at = sqlc.arg(after_at) AND r.person_id > sqlc.arg(after_id)))
ORDER BY r.accepted_at, r.person_id LIMIT CAST(sqlc.arg(max_rows) AS BIGINT);
