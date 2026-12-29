-- A block keeps the handle and the name its owner had when they made it: the
-- person they blocked sees them so from then on, whatever they change later.
-- Keep in step with schema/sqlite/0083_blocks_keep_names.sql.
ALTER TABLE share_blocks ADD COLUMN handle TEXT NOT NULL DEFAULT '';
ALTER TABLE share_blocks ADD COLUMN name TEXT NOT NULL DEFAULT '';

-- Earlier blocks get what the person blocked sees today: the first handle given
-- up after the block, or the one of now where none was, and the name of now.
UPDATE share_blocks SET
  handle = COALESCE((SELECT CASE WHEN p.changed_at >= share_blocks.created_at OR EXISTS (
      SELECT 1 FROM share_old_handles t WHERE t.owner_id = p.owner_id AND t.ended_at >= share_blocks.created_at)
    THEN COALESCE((SELECT o.handle FROM share_old_handles o WHERE o.owner_id = p.owner_id AND o.ended_at >= share_blocks.created_at
      ORDER BY o.ended_at, o.id LIMIT 1), '')
    ELSE p.handle END FROM share_profiles p WHERE p.owner_id = share_blocks.owner_id), ''),
  name = COALESCE((SELECT p.name FROM share_profiles p WHERE p.owner_id = share_blocks.owner_id), '');

-- Blocking somebody from a copy they sent once left open what else the two
-- shared, hidden until the block was lifted. It ends now, as a block ends it
-- (sharing.endSharedBetween): on their own artifacts the other is removed, on
-- the other's they leave or decline. The trace dates it when the block did it;
-- events are of now, or they would count as pruned.
CREATE TABLE blocked_shares AS
SELECT p.owner_id, p.artifact_id, p.person_id, p.role, p.state AS was,
  CASE WHEN o.owner_id IS NOT NULL THEN 'removed' WHEN p.state = 'in' THEN 'left' ELSE 'declined' END AS becomes,
  CASE WHEN o.owner_id IS NOT NULL THEN p.owner_id ELSE p.person_id END AS blocker,
  COALESCE(o.created_at, w.created_at) AS blocked_at
FROM share_people p JOIN threads t ON t.id = p.artifact_id AND t.owner_id = p.owner_id
LEFT JOIN share_blocks o ON o.owner_id = p.owner_id AND o.person_id = p.person_id
LEFT JOIN share_blocks w ON w.owner_id = p.person_id AND w.person_id = p.owner_id
WHERE (p.state IN ('in', 'invited') AND (o.owner_id IS NOT NULL OR w.owner_id IS NOT NULL))
  OR (p.state IN ('declined', 'left') AND o.owner_id IS NOT NULL);
CREATE INDEX blocked_shares_row ON blocked_shares (artifact_id, person_id);

UPDATE share_people SET accepted_at = CASE WHEN state = 'in' THEN 0 ELSE accepted_at END,
  state = (SELECT b.becomes FROM blocked_shares b WHERE b.artifact_id = share_people.artifact_id AND b.person_id = share_people.person_id)
WHERE EXISTS (SELECT 1 FROM blocked_shares b WHERE b.artifact_id = share_people.artifact_id AND b.person_id = share_people.person_id);

INSERT INTO events (owner_id, kind, thread_id, ref_id, session_id, at)
SELECT person_id, 'shared.changed', '', artifact_id, '', CAST(EXTRACT(EPOCH FROM now()) * 1000 AS BIGINT) FROM blocked_shares;

-- Only who was in did anything there.
DELETE FROM blocked_shares WHERE was <> 'in';

INSERT INTO trace (owner_id, artifact_id, actor_kind, actor_id, action, subject_kind, subject_id, role_from, at)
SELECT owner_id, artifact_id, 'person', blocker, CASE WHEN becomes = 'left' THEN 'person_left' ELSE 'person_removed' END, 'person', person_id, role, blocked_at
FROM blocked_shares;

INSERT INTO events (owner_id, kind, thread_id, ref_id, session_id, at)
SELECT owner_id, 'sharing.changed', artifact_id, person_id, '', CAST(EXTRACT(EPOCH FROM now()) * 1000 AS BIGINT) FROM blocked_shares;

UPDATE access_requests SET status = 'expired' WHERE status = 'open' AND EXISTS (
  SELECT 1 FROM blocked_shares b WHERE b.artifact_id = access_requests.artifact_id AND b.person_id = access_requests.owner_id);

UPDATE replies SET session_id = '' WHERE delivered_at IS NULL AND kind IN ('note', 'comment', 'sketch') AND id IN (
  SELECT r.id FROM blocked_shares b JOIN replies r ON r.owner_id = b.owner_id AND r.thread_id = b.artifact_id AND r.author_id = b.person_id);

-- What their replies alone opened to an agent closes with them.
CREATE TABLE blocked_links AS
SELECT g.owner_id, g.reply_id, g.grant_id, b.blocker, b.blocked_at FROM blocked_shares b
JOIN replies r ON r.owner_id = b.owner_id AND r.thread_id = b.artifact_id AND r.author_id = b.person_id
JOIN reply_grants g ON g.owner_id = r.owner_id AND g.reply_id = r.id;
CREATE INDEX blocked_links_row ON blocked_links (owner_id, reply_id, grant_id);

DELETE FROM reply_grants WHERE EXISTS (SELECT 1 FROM blocked_links l
  WHERE l.owner_id = reply_grants.owner_id AND l.reply_id = reply_grants.reply_id AND l.grant_id = reply_grants.grant_id);

DELETE FROM blocked_links WHERE EXISTS (SELECT 1 FROM reply_grants g WHERE g.owner_id = blocked_links.owner_id AND g.grant_id = blocked_links.grant_id);

INSERT INTO trace (owner_id, artifact_id, actor_kind, actor_id, action, subject_kind, subject_id, at)
SELECT g.owner_id, g.artifact_id, 'person', MAX(l.blocker), 'access_removed', 'grant', g.id, MAX(l.blocked_at)
FROM blocked_links l JOIN grants g ON g.owner_id = l.owner_id AND g.id = l.grant_id GROUP BY g.owner_id, g.artifact_id, g.id;

INSERT INTO events (owner_id, kind, thread_id, ref_id, session_id, at)
SELECT owner_id, 'access.revoked', artifact_id, id, '', CAST(EXTRACT(EPOCH FROM now()) * 1000 AS BIGINT) FROM grants WHERE id IN (SELECT grant_id FROM blocked_links);

DELETE FROM grants WHERE id IN (SELECT grant_id FROM blocked_links);

DROP TABLE blocked_links;
DROP TABLE blocked_shares;
