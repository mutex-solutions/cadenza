-- What an address that stops all invites ends for the account that has it. An
-- invitation to an artifact goes by the id of its mailed link, one to a copy or
-- a page by the copy's id; email_only = 0 are the rows that only hold a stop link.

-- name: EndMailedPeople :many
-- One by email is over, and says no without an answer: its owner reads the same.
-- One by handle keeps waiting, without the link that was mailed as well.
UPDATE share_people SET
  state = CASE WHEN came_by = 'email' THEN 'declined' ELSE state END,
  ends_at = CASE WHEN came_by = 'email' THEN sqlc.arg(now) ELSE ends_at END,
  link_id = CASE WHEN came_by = 'email' THEN link_id ELSE '' END,
  sent_to_sealed = CASE WHEN came_by = 'email' THEN sent_to_sealed ELSE '' END
WHERE state IN ('invited', 'declined') AND (came_by <> 'email' OR ends_at = 0 OR ends_at > sqlc.arg(now))
  AND artifact_id IN (SELECT l.artifact_id FROM share_invites i JOIN share_links l ON l.id = i.copy_id WHERE i.email = sqlc.arg(email) AND i.email_only = 1)
  AND link_id IN (SELECT i.copy_id FROM share_invites i WHERE i.email = sqlc.arg(email) AND i.email_only = 1)
RETURNING person_id, artifact_id;

-- name: EndMailedCopies :many
UPDATE copy_recipients SET state = 'declined', prev_state = '', updated_at = sqlc.arg(now)
WHERE state = 'request' AND copy_id IN (SELECT i.copy_id FROM share_invites i WHERE i.email = sqlc.arg(email) AND i.email_only = 1)
RETURNING person_id, copy_id;

-- name: EndMailedPages :many
-- Others may have been told about the same page, and the person by handle.
UPDATE shared_pages SET state = 'declined', prev_state = '', updated_at = sqlc.arg(now)
WHERE state = 'request' AND told_at = 0
  AND copy_id IN (SELECT i.copy_id FROM share_invites i WHERE i.email = sqlc.arg(email) AND i.email_only = 1)
  AND person_id IN (SELECT a.id FROM accounts a WHERE a.email = sqlc.arg(email))
RETURNING person_id, copy_id;
