-- name: CreateShareHost :exec
INSERT INTO share_hosts (id, owner_id, name, url, host_key, agents_may_publish, publishes, created_at)
VALUES (sqlc.arg(id), sqlc.arg(owner_id), sqlc.arg(name), sqlc.arg(url), sqlc.arg(host_key), sqlc.arg(agents_may_publish),
  sqlc.arg(publishes), sqlc.arg(created_at));

-- name: GetShareHost :one
SELECT * FROM share_hosts WHERE owner_id = sqlc.arg(owner_id) AND id = sqlc.arg(id);

-- name: UpdateShareHost :exec
UPDATE share_hosts SET name = sqlc.arg(name), host_key = sqlc.arg(host_key), agents_may_publish = sqlc.arg(agents_may_publish),
  publishes = sqlc.arg(publishes)
WHERE owner_id = sqlc.arg(owner_id) AND id = sqlc.arg(id);

-- name: ReplaceShareHost :exec
UPDATE share_hosts SET id = sqlc.arg(new_id), name = sqlc.arg(name), host_key = sqlc.arg(host_key),
  agents_may_publish = sqlc.arg(agents_may_publish), publishes = sqlc.arg(publishes)
WHERE owner_id = sqlc.arg(owner_id) AND id = sqlc.arg(old_id);

-- name: MoveSentCopies :exec
UPDATE sent_copies SET host_id = sqlc.arg(new_id) WHERE owner_id = sqlc.arg(owner_id) AND host_id = sqlc.arg(old_id);

-- name: MovePublishRequests :exec
-- What an agent still asks for names the connection it was shown with, and so
-- does what the owner refused and could reopen. A no without a session stands
-- for the connection it moves to and can't be reopened.
UPDATE publish_requests SET host_id = sqlc.arg(new_id)
WHERE owner_id = sqlc.arg(owner_id) AND host_id = sqlc.arg(old_id) AND status NOT IN ('open', 'publishing')
  AND (status <> 'denied' OR session_id = '');

-- name: ListRefusedOnHost :many
SELECT * FROM publish_requests WHERE owner_id = sqlc.arg(owner_id) AND host_id = sqlc.arg(host_id) AND status = 'denied'
ORDER BY decided_at DESC, id DESC;

-- name: DeleteShareHost :exec
DELETE FROM share_hosts WHERE owner_id = sqlc.arg(owner_id) AND id = sqlc.arg(id);

-- name: CountShareHosts :one
SELECT count(*) FROM (SELECT 1 FROM share_hosts WHERE owner_id = sqlc.arg(owner_id) LIMIT 100) AS entries;

-- name: ListShareHosts :many
SELECT * FROM share_hosts WHERE owner_id = sqlc.arg(owner_id) ORDER BY created_at, id
LIMIT CAST(sqlc.arg(page_size) AS BIGINT) OFFSET CAST(sqlc.arg(skip) AS BIGINT);

-- name: CreateHostKey :exec
INSERT INTO host_keys (id, owner_id, label, key_hash, created_at, last_used_at)
VALUES (sqlc.arg(id), sqlc.arg(owner_id), sqlc.arg(label), sqlc.arg(key_hash), sqlc.arg(created_at), sqlc.arg(last_used_at));

-- name: HostKeyByHash :one
SELECT * FROM host_keys WHERE key_hash = sqlc.arg(key_hash);

-- name: CountHostKeys :one
SELECT count(*) FROM (SELECT 1 FROM host_keys WHERE owner_id = sqlc.arg(owner_id) LIMIT 100) AS entries;

-- name: ListHostKeys :many
SELECT * FROM host_keys WHERE owner_id = sqlc.arg(owner_id) ORDER BY created_at, id
LIMIT CAST(sqlc.arg(page_size) AS BIGINT) OFFSET CAST(sqlc.arg(skip) AS BIGINT);

-- name: DeleteHostKey :exec
DELETE FROM host_keys WHERE owner_id = sqlc.arg(owner_id) AND id = sqlc.arg(id);

-- name: RenameHostKey :execrows
UPDATE host_keys SET label = sqlc.arg(label) WHERE owner_id = sqlc.arg(owner_id) AND id = sqlc.arg(id);

-- name: TouchHostKey :exec
UPDATE host_keys SET last_used_at = sqlc.arg(last_used_at) WHERE id = sqlc.arg(id);

-- name: CreateSent :exec
INSERT INTO sent_copies (id, owner_id, artifact_id, title, audience, host_id, remote_id, copy_id, link, to_person, recipient_id,
  version, sync, sync_set, sent_by, machine_id, created_at, updated_at, removed_at, name, ends_at, sync_paused)
VALUES (sqlc.arg(id), sqlc.arg(owner_id), sqlc.arg(artifact_id), sqlc.arg(title), sqlc.arg(audience), sqlc.arg(host_id),
  sqlc.arg(remote_id), sqlc.arg(copy_id), sqlc.arg(link), sqlc.arg(to_person), sqlc.arg(recipient_id), sqlc.arg(version),
  sqlc.arg(sync), sqlc.arg(sync_set), sqlc.arg(sent_by), sqlc.arg(machine_id), sqlc.arg(created_at), sqlc.arg(updated_at),
  sqlc.narg(removed_at), sqlc.arg(name), sqlc.arg(ends_at), sqlc.arg(sync_paused));

-- name: GetSent :one
SELECT * FROM sent_copies WHERE owner_id = sqlc.arg(owner_id) AND id = sqlc.arg(id);

-- name: SendTookUp :exec
INSERT INTO sent_took_up (owner_id, send_id, sent_id) VALUES (sqlc.arg(owner_id), sqlc.arg(send_id), sqlc.arg(sent_id))
ON CONFLICT (owner_id, send_id) DO NOTHING;

-- name: SentTakenUp :one
SELECT s.* FROM sent_took_up u JOIN sent_copies s ON s.owner_id = u.owner_id AND s.id = u.sent_id
WHERE u.owner_id = sqlc.arg(owner_id) AND u.send_id = sqlc.arg(send_id);

-- name: UpdateSent :execrows
-- Version-related columns, and of a copy on a source the handle it names now: an update in flight must not overwrite a
-- sync setting changed meanwhile (SetSentSync owns sync). 0 rows means the
-- copy was removed meanwhile, which is final.
UPDATE sent_copies SET title = sqlc.arg(title), version = sqlc.arg(version), recipient_id = sqlc.arg(recipient_id),
  to_person = CASE WHEN host_id = '' THEN to_person ELSE CAST(sqlc.arg(to_person) AS TEXT) END, updated_at = sqlc.arg(updated_at)
WHERE owner_id = sqlc.arg(owner_id) AND id = sqlc.arg(id) AND removed_at IS NULL;

-- name: FinishSent :execrows
-- The source answered: where the copy lives there. 0 rows means the copy was
-- removed meanwhile, which is final.
UPDATE sent_copies SET remote_id = sqlc.arg(remote_id), link = sqlc.arg(link), title = sqlc.arg(title), version = sqlc.arg(version),
  to_person = sqlc.arg(to_person), sync = sqlc.arg(sync), sync_paused = sqlc.arg(sync_paused), sent_by = sqlc.arg(sent_by), taken_down = sqlc.arg(taken_down),
  ends_at = sqlc.arg(ends_at), updated_at = sqlc.arg(updated_at)
WHERE owner_id = sqlc.arg(owner_id) AND id = sqlc.arg(id) AND removed_at IS NULL;

-- name: DropUnfinishedSent :exec
-- A copy its source refused: it was never there.
DELETE FROM sent_copies WHERE owner_id = sqlc.arg(owner_id) AND id = sqlc.arg(id) AND host_id <> '' AND remote_id = '';

-- name: SetSentTakenDown :exec
UPDATE sent_copies SET taken_down = sqlc.arg(taken_down) WHERE owner_id = sqlc.arg(owner_id) AND id = sqlc.arg(id);

-- name: RemoveSent :exec
UPDATE sent_copies SET removed_at = CAST(sqlc.arg(removed_at) AS BIGINT), updated_at = CAST(sqlc.arg(removed_at) AS BIGINT)
WHERE owner_id = sqlc.arg(owner_id) AND id = sqlc.arg(id) AND removed_at IS NULL;

-- name: SetSentPage :execrows
-- What the owner set on a public page, and its address. 0 rows means the page
-- was removed meanwhile, which is final.
UPDATE sent_copies SET name = sqlc.arg(name), ends_at = sqlc.arg(ends_at), off_at = sqlc.arg(off_at), link = sqlc.arg(link),
  updated_at = sqlc.arg(updated_at)
WHERE owner_id = sqlc.arg(owner_id) AND id = sqlc.arg(id) AND removed_at IS NULL;

-- name: SetSentSync :execrows
-- The owner's choice, which no agent changes afterwards (sync_set). Only it
-- ends a pause.
UPDATE sent_copies SET sync = sqlc.arg(sync), sync_set = 1, sync_paused = 0, updated_at = sqlc.arg(updated_at)
WHERE owner_id = sqlc.arg(owner_id) AND id = sqlc.arg(id);

-- name: SyncAgentLink :execrows
-- An agent turns Keep up to date on. 0 rows: the owner chose this link's
-- setting, other people could edit the original, or the link was removed.
UPDATE sent_copies SET sync = 'auto', updated_at = sqlc.arg(updated_at)
WHERE owner_id = sqlc.arg(owner_id) AND id = sqlc.arg(id) AND sync_set = 0 AND sync_paused = 0 AND sent_by <> ''
  AND removed_at IS NULL;

-- name: PauseSync :exec
-- Every page and copy of one artifact stops keeping up to date.
UPDATE sent_copies SET sync = 'manual', sync_paused = 1
WHERE owner_id = sqlc.arg(owner_id) AND artifact_id = sqlc.arg(artifact_id) AND removed_at IS NULL;

-- name: ListAgentLinks :many
-- Every public link agents made that is still there: no limit, so none that
-- can still be removed is left out.
SELECT * FROM sent_copies
WHERE owner_id = sqlc.arg(owner_id) AND audience = 'public' AND sent_by <> '' AND removed_at IS NULL
ORDER BY created_at DESC, id DESC;

-- name: CountAgentLinksSince :one
-- The public links one computer's agents made, removed ones too.
SELECT COUNT(*) FROM sent_copies
WHERE owner_id = sqlc.arg(owner_id) AND audience = 'public' AND sent_by <> '' AND machine_id = sqlc.arg(machine_id)
  AND created_at >= sqlc.arg(since);

-- name: ClearPublishNotice :exec
UPDATE share_hosts SET publish_notice = 0 WHERE owner_id = sqlc.arg(owner_id) AND publish_notice <> 0;

-- name: ListSent :many
-- One artifact's history: copies that were removed too.
SELECT * FROM sent_copies WHERE owner_id = sqlc.arg(owner_id) AND artifact_id = sqlc.arg(artifact_id)
ORDER BY created_at DESC, id DESC
LIMIT 1000;

-- name: ListActiveSent :many
-- The copies still out there, of one artifact or of all: no limit, so none
-- that can still be removed is left out.
SELECT * FROM sent_copies
WHERE owner_id = sqlc.arg(owner_id) AND removed_at IS NULL
  AND (CAST(sqlc.arg(artifact_id) AS TEXT) = '' OR artifact_id = sqlc.arg(artifact_id))
ORDER BY created_at DESC, id DESC;

-- name: ListSentTo :many
SELECT * FROM sent_copies WHERE owner_id = sqlc.arg(owner_id) AND recipient_id = sqlc.arg(recipient_id)
ORDER BY created_at DESC, id DESC;

-- name: ListSyncLanes :many
-- The accounts and hosts that ListAutoSync has copies for.
SELECT DISTINCT sc.owner_id, sc.host_id
FROM sent_copies sc
JOIN threads t ON t.id = sc.artifact_id AND t.owner_id = sc.owner_id
WHERE sc.sync = 'auto' AND sc.removed_at IS NULL AND t.post_count > sc.version
ORDER BY sc.owner_id, sc.host_id;

-- name: ListAutoSync :many
-- One account's copies on one host that are kept in sync and whose original
-- exists and has a newer published version, after (updated_at, id) for
-- paging. Up-to-date copies never take a slot, and failing ones cannot starve
-- the rest.
SELECT sc.id, sc.owner_id, sc.artifact_id, sc.title, sc.audience, sc.host_id, sc.remote_id, sc.copy_id, sc.link,
  sc.to_person, sc.recipient_id, sc.version, sc.sync, sc.sent_by, sc.created_at, sc.updated_at, sc.removed_at,
  sc.machine_id, sc.sync_set, sc.taken_down, sc.name, sc.ends_at, sc.off_at, sc.sync_paused, sc.accepted_at
FROM sent_copies sc
JOIN threads t ON t.id = sc.artifact_id AND t.owner_id = sc.owner_id
WHERE sc.sync = 'auto' AND sc.removed_at IS NULL AND t.post_count > sc.version
  AND sc.owner_id = sqlc.arg(owner_id) AND sc.host_id = sqlc.arg(host_id)
  AND (CAST(sqlc.arg(after_id) AS TEXT) = '' OR sc.updated_at > sqlc.arg(after_updated_at)
    OR (sc.updated_at = sqlc.arg(after_updated_at) AND sc.id > sqlc.arg(after_id)))
ORDER BY sc.updated_at, sc.id LIMIT CAST(sqlc.arg(row_limit) AS BIGINT);

-- name: CountSendsSince :one
-- One count per address, and one per public page. A page's email invite counts instead of the
-- reader it brings; a person copy already counts the email it went to.
SELECT
  CAST((SELECT COUNT(*) FROM copies pc
    WHERE pc.owner_id = sqlc.arg(owner_id) AND pc.audience IN ('person', 'public') AND pc.created_at >= sqlc.arg(since)) AS BIGINT) AS copies_sent,
  CAST((SELECT COUNT(*) FROM shared_pages p
    WHERE p.from_id = sqlc.arg(owner_id) AND p.told_at >= sqlc.arg(since) AND p.told_at > 0) +
    (SELECT COUNT(*) FROM share_invites i JOIN copies c ON c.id = i.copy_id
    WHERE i.sender_id = sqlc.arg(owner_id) AND i.created_at >= sqlc.arg(since) AND i.email_only = 1 AND c.audience = 'public') AS BIGINT) AS told,
  CAST((SELECT COUNT(*) FROM share_people g
    WHERE g.owner_id = sqlc.arg(owner_id) AND g.came_by = 'handle' AND g.created_at >= sqlc.arg(since)) +
    (SELECT COUNT(*) FROM share_links l
    WHERE l.owner_id = sqlc.arg(owner_id) AND l.sent_to_sealed <> '' AND l.created_at >= sqlc.arg(since)) AS BIGINT) AS given;

-- name: CreateCopy :exec
INSERT INTO copies (id, owner_id, slug, audience, content, origin, sent_by, key_id, created_at, updated_at, removed_at, ends_at)
VALUES (sqlc.arg(id), sqlc.arg(owner_id), sqlc.arg(slug), sqlc.arg(audience), sqlc.arg(content), sqlc.arg(origin), sqlc.arg(sent_by),
  sqlc.arg(key_id), sqlc.arg(created_at), sqlc.arg(updated_at), sqlc.narg(removed_at), sqlc.arg(ends_at));

-- name: GetCopy :one
SELECT * FROM copies WHERE id = sqlc.arg(id);

-- name: GetCopyBySlug :one
SELECT * FROM copies WHERE slug = sqlc.arg(slug);

-- name: UpdateCopy :execrows
-- 0 rows means the copy was removed meanwhile, which is final.
UPDATE copies SET content = sqlc.arg(content), origin = sqlc.arg(origin), updated_at = sqlc.arg(updated_at)
WHERE id = sqlc.arg(id) AND removed_at IS NULL;

-- name: SetCopyPage :execrows
-- The end, the switch and the address of a public page. 0 rows means it was
-- removed meanwhile, which is final.
UPDATE copies SET ends_at = sqlc.arg(ends_at), off_at = sqlc.arg(off_at), slug = sqlc.arg(slug)
WHERE id = sqlc.arg(id) AND removed_at IS NULL;

-- name: RemoveCopy :exec
UPDATE copies SET removed_at = CAST(sqlc.arg(removed_at) AS BIGINT) WHERE id = sqlc.arg(id) AND removed_at IS NULL;

-- name: RemovedCopies :many
-- Copies removed at or before a time that still have content, oldest first,
-- after the (removed_at, id) of the last one read. A report that is not settled
-- keeps its copy: one an admin has not closed, and a takedown that can still be
-- answered or undone.
SELECT c.id, c.owner_id, CAST(c.removed_at AS BIGINT) AS removed_at FROM copies c
WHERE c.removed_at <= CAST(sqlc.arg(before) AS BIGINT) AND c.content <> '{}'
  AND (c.removed_at > CAST(sqlc.arg(after_removed_at) AS BIGINT)
    OR (c.removed_at = CAST(sqlc.arg(after_removed_at) AS BIGINT) AND c.id > sqlc.arg(after_id)))
  AND NOT EXISTS (SELECT 1 FROM account_reports a WHERE a.status = 'open' AND a.target_ref = c.id)
  AND NOT EXISTS (SELECT 1 FROM reports r WHERE r.status IN ('received', 'disabled', 'countered') AND r.path LIKE '/_/' || c.slug || '%')
ORDER BY c.removed_at, c.id LIMIT CAST(sqlc.arg(max_rows) AS BIGINT);

-- name: EmptyCopy :exec
UPDATE copies SET content = '{}' WHERE id = sqlc.arg(id) AND removed_at IS NOT NULL;

-- name: CreateRecipient :exec
INSERT INTO copy_recipients (copy_id, person_id, state, prev_state, opened_at, delivered, created_at, updated_at)
VALUES (sqlc.arg(copy_id), sqlc.arg(person_id), sqlc.arg(state), sqlc.arg(prev_state), sqlc.arg(opened_at), sqlc.arg(delivered),
  sqlc.arg(created_at), sqlc.arg(updated_at));

-- name: GetRecipient :one
SELECT * FROM copy_recipients WHERE copy_id = sqlc.arg(copy_id) AND person_id = sqlc.arg(person_id);

-- name: GetOpenRecipient :one
-- No row while the person's account is suspended.
SELECT * FROM copy_recipients WHERE copy_id = sqlc.arg(copy_id) AND person_id = sqlc.arg(person_id)
  AND NOT EXISTS (SELECT 1 FROM accounts a WHERE a.id = copy_recipients.person_id AND a.suspended_at IS NOT NULL);

-- name: ListRecipients :many
SELECT * FROM copy_recipients WHERE copy_id = sqlc.arg(copy_id) ORDER BY person_id;

-- name: ListReached :many
-- Everyone here who still has a copy an account sent, whatever they answered.
SELECT r.* FROM copy_recipients r JOIN copies c ON c.id = r.copy_id
WHERE c.owner_id = sqlc.arg(owner_id) AND c.removed_at IS NULL
ORDER BY r.copy_id, r.person_id;

-- name: UpdateRecipient :exec
UPDATE copy_recipients SET state = sqlc.arg(state), prev_state = sqlc.arg(prev_state), opened_at = sqlc.arg(opened_at),
  delivered = sqlc.arg(delivered), updated_at = sqlc.arg(updated_at)
WHERE copy_id = sqlc.arg(copy_id) AND person_id = sqlc.arg(person_id);

-- name: ListReceived :many
-- Every copy a sender sent person that is not removed, whatever the answer,
-- without its content.
SELECT c.key_id, c.origin, r.copy_id, r.person_id, r.state, r.prev_state, r.opened_at, r.delivered, r.created_at, r.updated_at
FROM copy_recipients r JOIN copies c ON c.id = r.copy_id
WHERE r.person_id = sqlc.arg(person_id) AND c.owner_id = sqlc.arg(owner_id) AND c.removed_at IS NULL
ORDER BY r.created_at, c.id;

-- name: GetProfile :one
SELECT * FROM share_profiles WHERE owner_id = sqlc.arg(owner_id);

-- name: SaveProfile :exec
INSERT INTO share_profiles (owner_id, handle, name, email, who_can_send, kept, kept_from, handle_key, asked, changed_at, taken, search_words)
VALUES (sqlc.arg(owner_id), sqlc.arg(handle), sqlc.arg(name), sqlc.arg(email), sqlc.arg(who_can_send), sqlc.arg(kept),
  sqlc.arg(kept_from), sqlc.arg(handle_key), sqlc.arg(asked), sqlc.arg(changed_at), sqlc.arg(taken), sqlc.arg(search_words))
ON CONFLICT (owner_id) DO UPDATE SET handle = excluded.handle, name = excluded.name, email = excluded.email,
  who_can_send = excluded.who_can_send, kept = excluded.kept, kept_from = excluded.kept_from, handle_key = excluded.handle_key,
  asked = excluded.asked, changed_at = excluded.changed_at, taken = excluded.taken, search_words = excluded.search_words;

-- name: CountHandlesLike :one
-- The other accounts whose live or kept handle has this look-alike form.
SELECT COUNT(*) FROM share_profiles
WHERE handle_key = sqlc.arg(handle_key) AND handle_key <> '' AND owner_id <> sqlc.arg(except_owner);

-- name: LiveHandles :many
SELECT * FROM share_profiles WHERE handle <> '' ORDER BY handle;

-- name: KnownPeople :many
-- Whom viewer knows: those they always accept from, sent to by handle, or
-- accepted something from, and who accepted something of theirs that shows them
-- who did: an artifact opened to them or a copy by link. One reached by email is left out, so nobody learns
-- which handle an address has.
SELECT * FROM share_profiles p WHERE p.handle <> '' AND p.owner_id IN (
  SELECT c.person_id FROM share_contacts c WHERE c.owner_id = sqlc.arg(viewer)
  UNION SELECT s.recipient_id FROM sent_copies s WHERE s.owner_id = sqlc.arg(viewer) AND s.recipient_id <> ''
    AND (s.to_person LIKE '@%' OR s.to_person NOT LIKE '%@%')
  UNION SELECT k.owner_id FROM copy_recipients r JOIN copies k ON k.id = r.copy_id
    WHERE r.person_id = sqlc.arg(viewer) AND r.state IN ('accepted', 'removed')
  UNION SELECT g.from_id FROM shared_pages g WHERE g.person_id = sqlc.arg(viewer) AND g.state IN ('accepted', 'removed')
  UNION SELECT a.owner_id FROM share_people a WHERE a.person_id = sqlc.arg(viewer) AND a.state IN ('in', 'left')
  UNION SELECT b.person_id FROM share_people b WHERE b.owner_id = sqlc.arg(viewer) AND (b.came_by = 'handle' OR b.state IN ('in', 'left'))
  UNION SELECT d.person_id FROM copy_recipients d JOIN copies e ON e.id = d.copy_id
    WHERE e.owner_id = sqlc.arg(viewer) AND e.audience = 'link' AND d.state IN ('accepted', 'removed')
) ORDER BY p.handle;

-- name: KnownOldHandles :many
-- The handles those people had, with how each appears today.
SELECT o.*, CAST(CASE WHEN p.name <> '' THEN p.name WHEN p.handle <> '' THEN '@' || p.handle ELSE '' END AS TEXT) AS name FROM share_old_handles o LEFT JOIN share_profiles p ON p.owner_id = o.owner_id
WHERE o.why = 'changed' AND o.owner_id IN (
  SELECT c.person_id FROM share_contacts c WHERE c.owner_id = sqlc.arg(viewer)
  UNION SELECT s.recipient_id FROM sent_copies s WHERE s.owner_id = sqlc.arg(viewer) AND s.recipient_id <> ''
    AND (s.to_person LIKE '@%' OR s.to_person NOT LIKE '%@%')
  UNION SELECT k.owner_id FROM copy_recipients r JOIN copies k ON k.id = r.copy_id
    WHERE r.person_id = sqlc.arg(viewer) AND r.state IN ('accepted', 'removed')
  UNION SELECT g.from_id FROM shared_pages g WHERE g.person_id = sqlc.arg(viewer) AND g.state IN ('accepted', 'removed')
  UNION SELECT a.owner_id FROM share_people a WHERE a.person_id = sqlc.arg(viewer) AND a.state IN ('in', 'left')
  UNION SELECT b.person_id FROM share_people b WHERE b.owner_id = sqlc.arg(viewer) AND (b.came_by = 'handle' OR b.state IN ('in', 'left'))
  UNION SELECT d.person_id FROM copy_recipients d JOIN copies e ON e.id = d.copy_id
    WHERE e.owner_id = sqlc.arg(viewer) AND e.audience = 'link' AND d.state IN ('accepted', 'removed')
) ORDER BY o.ended_at DESC, o.id;

-- name: ListBlockers :many
-- Who blocked viewer, with the handle and the name they had at that moment,
-- and the handle they have now.
SELECT b.owner_id, b.created_at, b.handle, b.name, COALESCE(p.handle, '') AS handle_now
FROM share_blocks b LEFT JOIN share_profiles p ON p.owner_id = b.owner_id
WHERE b.person_id = sqlc.arg(viewer);

-- name: CountAccount :one
SELECT COUNT(*) FROM accounts WHERE id = sqlc.arg(id);

-- name: ListOldHandles :many
SELECT * FROM share_old_handles WHERE owner_id = sqlc.arg(owner_id) ORDER BY ended_at DESC, id;

-- name: OldHandlesByHash :many
SELECT * FROM share_old_handles WHERE key_hash = sqlc.arg(key_hash) ORDER BY ended_at DESC, id;

-- name: AddOldHandle :exec
INSERT INTO share_old_handles (id, key_hash, owner_id, handle, why, ended_at, held_until)
VALUES (sqlc.arg(id), sqlc.arg(key_hash), sqlc.arg(owner_id), sqlc.arg(handle), sqlc.arg(why), sqlc.arg(ended_at), sqlc.arg(held_until));

-- name: DropOldHandle :exec
-- Its owner has it again.
DELETE FROM share_old_handles WHERE owner_id = sqlc.arg(owner_id) AND key_hash = sqlc.arg(key_hash) AND why = 'changed';

-- name: PurgeOldHandles :execrows
-- Those whose last use is over: a deleted account's once others can have the
-- handle, any other once nobody is told of its last owner. One an admin took
-- away (held_until 0) stays.
DELETE FROM share_old_handles WHERE held_until > 0 AND (held_until <= sqlc.arg(told_until) OR (owner_id = '' AND held_until <= sqlc.arg(now)));

-- name: ProfileByHandle :one
SELECT * FROM share_profiles WHERE handle = sqlc.arg(handle) AND handle <> '';

-- name: AddContact :exec
INSERT INTO share_contacts (owner_id, person_id, created_at) VALUES (sqlc.arg(owner_id), sqlc.arg(person_id), sqlc.arg(created_at))
ON CONFLICT (owner_id, person_id) DO NOTHING;

-- name: RemoveContact :exec
DELETE FROM share_contacts WHERE owner_id = sqlc.arg(owner_id) AND person_id = sqlc.arg(person_id);

-- name: Standing :one
SELECT CAST((SELECT COUNT(*) FROM share_contacts c
    WHERE c.owner_id = sqlc.arg(owner_id) AND c.person_id = sqlc.arg(person_id)) AS BIGINT) AS contact,
  CAST((SELECT COUNT(*) FROM share_blocks b
    WHERE b.owner_id = sqlc.arg(owner_id) AND b.person_id = sqlc.arg(person_id)) AS BIGINT) AS blocked,
  CAST((SELECT COUNT(*) FROM share_blocks b
    WHERE b.owner_id = sqlc.arg(person_id) AND b.person_id = sqlc.arg(owner_id)) AS BIGINT) AS blocked_by;

-- name: ListContacts :many
SELECT c.person_id, COALESCE(p.handle, '') AS handle, COALESCE(p.name, '') AS name,
  COALESCE(p.who_can_send, '') AS who_can_send
FROM share_contacts c LEFT JOIN share_profiles p ON p.owner_id = c.person_id
WHERE c.owner_id = sqlc.arg(owner_id) ORDER BY c.created_at, c.person_id;

-- name: AddBlock :exec
-- The block keeps how its owner is known now: that is what the person they
-- blocked sees from then on.
INSERT INTO share_blocks (owner_id, person_id, created_at, handle, name) VALUES (sqlc.arg(owner_id), sqlc.arg(person_id), sqlc.arg(created_at),
  COALESCE((SELECT p.handle FROM share_profiles p WHERE p.owner_id = sqlc.arg(owner_id)), ''),
  COALESCE((SELECT p.name FROM share_profiles p WHERE p.owner_id = sqlc.arg(owner_id)), ''))
ON CONFLICT (owner_id, person_id) DO NOTHING;

-- name: RemoveBlock :exec
DELETE FROM share_blocks WHERE owner_id = sqlc.arg(owner_id) AND person_id = sqlc.arg(person_id);

-- name: IsBlocked :one
SELECT COUNT(*) FROM share_blocks WHERE owner_id = sqlc.arg(owner_id) AND person_id = sqlc.arg(person_id);

-- name: ListBlocked :many
SELECT b.person_id, COALESCE(p.handle, '') AS handle, COALESCE(p.name, '') AS name,
  COALESCE(p.who_can_send, '') AS who_can_send
FROM share_blocks b LEFT JOIN share_profiles p ON p.owner_id = b.person_id
WHERE b.owner_id = sqlc.arg(owner_id) ORDER BY b.created_at, b.person_id;

-- name: CreateShareInvite :exec
INSERT INTO share_invites (id, sender_id, email, copy_id, token_hash, created_at, expires_at, claimed_at, email_only, sender_name)
VALUES (sqlc.arg(id), sqlc.arg(sender_id), sqlc.arg(email), sqlc.arg(copy_id), sqlc.arg(token_hash), sqlc.arg(created_at),
  sqlc.arg(expires_at), sqlc.narg(claimed_at), sqlc.arg(email_only),
  COALESCE((SELECT p.name FROM share_profiles p WHERE p.owner_id = sqlc.arg(sender_id)), ''));

-- name: ShareInviteByHash :one
SELECT * FROM share_invites WHERE token_hash = sqlc.arg(token_hash);

-- name: UpdateShareInvite :execrows
-- Only while the invite is unclaimed; 0 rows means another claim won.
UPDATE share_invites SET claimed_at = sqlc.narg(claimed_at) WHERE id = sqlc.arg(id) AND claimed_at IS NULL;

-- name: CountShareInvitesSince :one
-- Without the rows that only hold the stop link of an email to an account.
SELECT COUNT(*) FROM share_invites WHERE sender_id = sqlc.arg(sender_id) AND created_at >= sqlc.arg(since)
  AND (email_only = 1 OR expires_at > created_at);

-- name: OpenShareInviteTo :one
SELECT COUNT(*) FROM share_invites WHERE email = sqlc.arg(email) AND claimed_at IS NULL AND expires_at > sqlc.arg(now);

-- name: ListOpenShareInvitesTo :many
SELECT * FROM share_invites WHERE email = sqlc.arg(email) AND email_only = 1 AND claimed_at IS NULL AND expires_at > sqlc.arg(now)
ORDER BY created_at, id;

-- name: OpenCopyInviteTo :one
SELECT COUNT(*) FROM share_invites
WHERE copy_id = sqlc.arg(copy_id) AND email = sqlc.arg(email) AND claimed_at IS NULL AND expires_at > sqlc.arg(now);

-- name: AskedCopyInvite :one
SELECT COUNT(*) FROM share_invites
WHERE copy_id = sqlc.arg(copy_id) AND email = sqlc.arg(email) AND email_only = 1 AND created_at > sqlc.arg(after);

-- name: SavePageReader :exec
-- Told again, created_at and told_at stay.
INSERT INTO shared_pages (copy_id, person_id, from_id, state, prev_state, created_at, updated_at)
VALUES (sqlc.arg(copy_id), sqlc.arg(person_id), sqlc.arg(from_id), sqlc.arg(state), sqlc.arg(prev_state), sqlc.arg(created_at),
  sqlc.arg(updated_at))
ON CONFLICT (copy_id, person_id) DO UPDATE SET from_id = excluded.from_id, state = excluded.state, prev_state = excluded.prev_state,
  updated_at = excluded.updated_at;

-- name: GetPageReader :one
SELECT * FROM shared_pages WHERE copy_id = sqlc.arg(copy_id) AND person_id = sqlc.arg(person_id);

-- name: GetOpenPageReader :one
-- No row while the person's account is suspended.
SELECT * FROM shared_pages WHERE copy_id = sqlc.arg(copy_id) AND person_id = sqlc.arg(person_id)
  AND NOT EXISTS (SELECT 1 FROM accounts a WHERE a.id = shared_pages.person_id AND a.suspended_at IS NOT NULL);

-- name: UpdatePageReader :exec
UPDATE shared_pages SET state = sqlc.arg(state), prev_state = sqlc.arg(prev_state), updated_at = sqlc.arg(updated_at)
WHERE copy_id = sqlc.arg(copy_id) AND person_id = sqlc.arg(person_id);

-- name: TellByHandle :exec
UPDATE shared_pages SET told_at = sqlc.arg(told_at) WHERE copy_id = sqlc.arg(copy_id) AND person_id = sqlc.arg(person_id) AND told_at = 0;

-- name: ListPageReaders :many
SELECT * FROM shared_pages WHERE copy_id = sqlc.arg(copy_id) ORDER BY person_id;

-- name: ListReadersOf :many
-- Everyone here who was told about a page an account still has, whatever they answered.
SELECT r.* FROM shared_pages r JOIN copies c ON c.id = r.copy_id
WHERE r.from_id = sqlc.arg(from_id) AND c.removed_at IS NULL ORDER BY r.copy_id, r.person_id;

-- name: ListPagesFrom :many
-- Every page a sender told person about that is not removed, whatever the answer.
SELECT r.* FROM shared_pages r JOIN copies c ON c.id = r.copy_id
WHERE r.person_id = sqlc.arg(person_id) AND r.from_id = sqlc.arg(from_id) AND c.removed_at IS NULL ORDER BY r.created_at, r.copy_id;

-- name: CancelShareInvites :exec
UPDATE share_invites SET expires_at = sqlc.arg(now) WHERE email = sqlc.arg(email) AND claimed_at IS NULL AND expires_at > sqlc.arg(now);

-- name: CreatePublishRequest :exec
INSERT INTO publish_requests (id, owner_id, session_id, machine_id, agent, artifact_id, dest, host_id, to_person, sync, status,
  created_at, decided_at, reason, version)
VALUES (sqlc.arg(id), sqlc.arg(owner_id), sqlc.arg(session_id), sqlc.arg(machine_id), sqlc.arg(agent), sqlc.arg(artifact_id),
  sqlc.arg(dest), sqlc.arg(host_id), sqlc.arg(to_person), sqlc.arg(sync), sqlc.arg(status), sqlc.arg(created_at), sqlc.arg(decided_at),
  sqlc.arg(reason), sqlc.arg(version));

-- name: GetPublishRequest :one
SELECT * FROM publish_requests WHERE owner_id = sqlc.arg(owner_id) AND id = sqlc.arg(id);

-- name: UpdatePublishRequest :execrows
UPDATE publish_requests SET status = sqlc.arg(status), decided_at = sqlc.arg(decided_at)
WHERE owner_id = sqlc.arg(owner_id) AND id = sqlc.arg(id) AND status = 'open';

-- name: ClaimPublishRequest :execrows
-- An allow claims the open request before its copy goes out, so a concurrent
-- deny or allow loses the claim. It keeps the version the owner allowed.
UPDATE publish_requests SET status = 'publishing', decided_at = sqlc.arg(decided_at), version = sqlc.arg(version)
WHERE owner_id = sqlc.arg(owner_id) AND id = sqlc.arg(id) AND status = 'open';

-- name: FinishPublishRequest :execrows
-- Completes a claimed allow once its copy is recorded.
UPDATE publish_requests SET status = sqlc.arg(status), decided_at = sqlc.arg(decided_at), version = sqlc.arg(version)
WHERE owner_id = sqlc.arg(owner_id) AND id = sqlc.arg(id) AND status = 'publishing';

-- name: ReleasePublishRequest :execrows
-- Puts a claimed allow whose copy failed back to open for another try, or
-- closes it when the machine that asked was removed, its session revoked or the
-- artifact deleted meanwhile. The caller holds the locks of both.
UPDATE publish_requests SET decided_at = 0, status = CASE WHEN EXISTS (
    SELECT 1 FROM machines m WHERE m.id = publish_requests.machine_id AND m.removed_at IS NOT NULL)
  OR EXISTS (SELECT 1 FROM agent_sessions s WHERE s.id = publish_requests.session_id AND s.revoked_at IS NOT NULL)
  OR NOT EXISTS (SELECT 1 FROM threads t WHERE t.owner_id = publish_requests.owner_id AND t.id = publish_requests.artifact_id)
  THEN 'expired' ELSE 'open' END
WHERE publish_requests.owner_id = sqlc.arg(owner_id) AND publish_requests.id = sqlc.arg(id) AND publish_requests.status = 'publishing';

-- name: ReopenPublishRequest :execrows
-- Takes back a no, unless the machine that asked was removed or its session
-- revoked meanwhile.
UPDATE publish_requests SET status = 'open', decided_at = 0
WHERE publish_requests.owner_id = sqlc.arg(owner_id) AND publish_requests.id = sqlc.arg(id) AND publish_requests.status = 'denied'
  AND NOT EXISTS (SELECT 1 FROM machines m WHERE m.id = publish_requests.machine_id AND m.removed_at IS NOT NULL)
  AND NOT EXISTS (SELECT 1 FROM agent_sessions s WHERE s.id = publish_requests.session_id AND s.revoked_at IS NOT NULL);

-- name: SetPublishRequestReason :execrows
UPDATE publish_requests SET reason = sqlc.arg(reason)
WHERE owner_id = sqlc.arg(owner_id) AND id = sqlc.arg(id) AND status = 'open';

-- name: ExpirePublishRequest :execrows
-- Closes a waiting request nothing can be allowed from any more.
UPDATE publish_requests SET status = 'expired', decided_at = sqlc.arg(decided_at)
WHERE owner_id = sqlc.arg(owner_id) AND id = sqlc.arg(id) AND status = 'open';

-- name: ListArtifactPublishRequests :many
-- Every request about one artifact, newest first, answered ones too.
SELECT * FROM publish_requests WHERE owner_id = sqlc.arg(owner_id) AND artifact_id = sqlc.arg(artifact_id)
ORDER BY created_at DESC, id DESC;

-- name: ListOpenPublishRequests :many
-- Requests waiting for the owner: open, or claimed by an allow whose copy may
-- still be carried out after a crash.
SELECT * FROM publish_requests WHERE owner_id = sqlc.arg(owner_id) AND status IN ('open', 'publishing')
ORDER BY created_at, id;
