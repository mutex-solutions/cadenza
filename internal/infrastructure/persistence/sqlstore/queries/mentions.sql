-- name: RecordMentionName :exec
INSERT INTO mention_names (owner_id, handle_text) VALUES (sqlc.arg(owner_id), sqlc.arg(handle_text))
ON CONFLICT (owner_id) DO UPDATE SET handle_text = excluded.handle_text
WHERE mention_names.handle_text <> excluded.handle_text;

-- name: MentionPreviousPost :one
SELECT * FROM posts WHERE owner_id = sqlc.arg(owner_id) AND thread_id = sqlc.arg(thread_id)
  AND seq < sqlc.arg(seq) AND NOT question ORDER BY seq DESC LIMIT 1;

-- name: QueueMention :exec
INSERT INTO mention_asks (owner_id, artifact_id, first_place, by_kind, by_id, handle_text, excerpt, created_at, name_seq, level_at_save)
SELECT sqlc.arg(owner_id), sqlc.arg(artifact_id), sqlc.arg(first_place), sqlc.arg(by_kind), sqlc.arg(by_id),
  sqlc.arg(handle_text), sqlc.arg(excerpt), sqlc.arg(created_at),
  COALESCE(NULLIF(CAST(sqlc.arg(draft_seq) AS BIGINT), 0), (SELECT seq FROM mention_clock WHERE id = 1)),
  COALESCE((SELECT level FROM mention_settings s WHERE s.owner_id = sqlc.arg(owner_id)), 'view')
WHERE EXISTS (SELECT 1 FROM share_profiles p WHERE p.owner_id = sqlc.arg(owner_id) AND p.handle <> '');

-- name: MentionsWaiting :one
SELECT COUNT(*) FROM mention_asks WHERE owner_id = sqlc.arg(owner_id) AND pending;

-- name: EarlierMentions :many
-- The same word on the same artifact, saved before this one and still waiting.
SELECT earlier.* FROM mention_asks m JOIN mention_asks earlier
  ON earlier.owner_id = m.owner_id AND earlier.artifact_id = m.artifact_id
  AND earlier.handle_text = m.handle_text AND earlier.pending AND earlier.seq < m.seq
WHERE m.seq = sqlc.arg(seq) ORDER BY earlier.seq;

-- name: ClaimMention :execrows
-- A fast reply or a second worker must not overtake an earlier tag.
UPDATE mention_asks SET pending = FALSE, excerpt = ''
WHERE mention_asks.seq = sqlc.arg(seq) AND pending AND NOT EXISTS (
  SELECT 1 FROM mention_asks earlier
  WHERE earlier.owner_id = mention_asks.owner_id AND earlier.artifact_id = mention_asks.artifact_id
    AND earlier.handle_text = mention_asks.handle_text AND earlier.pending AND earlier.seq < mention_asks.seq
);

-- name: MarkMentionMember :exec
UPDATE mention_asks SET already_in = TRUE WHERE seq = sqlc.arg(seq) AND NOT pending AND by_kind = 'agent';

-- A private prompt is the owner's claimed word with its excerpt retained.
-- Keep it apart from the first decision: retries and daily counts need that row.
-- name: KeepOwnerPrompt :exec
UPDATE mention_asks SET excerpt = sqlc.arg(excerpt)
WHERE seq = sqlc.arg(seq) AND NOT pending AND by_kind = 'person' AND by_id = owner_id;

-- name: OwnerPrompts :many
SELECT sqlc.embed(a), p.owner_id AS person_id FROM mention_asks a
JOIN share_profiles p ON p.handle = a.handle_text
JOIN mention_names n ON n.owner_id = p.owner_id AND n.seq <= a.name_seq
WHERE a.owner_id = sqlc.arg(owner_id) AND a.artifact_id = sqlc.arg(artifact_id)
  AND NOT a.pending AND a.by_kind = 'person' AND a.by_id = a.owner_id AND a.excerpt <> ''
ORDER BY a.seq;

-- name: ClearOwnerPrompt :exec
DELETE FROM mention_asks WHERE owner_id = sqlc.arg(owner_id) AND artifact_id = sqlc.arg(artifact_id)
  AND handle_text = sqlc.arg(handle_text) AND NOT pending AND by_kind = 'person' AND by_id = owner_id AND excerpt <> '';

-- name: ForgetMention :exec
DELETE FROM mention_asks WHERE seq = sqlc.arg(seq);

-- name: ExpireMentions :exec
DELETE FROM mention_asks WHERE created_at <= sqlc.arg(before_at);

-- name: MentionNameChanged :one
SELECT COUNT(*) FROM mention_names WHERE owner_id = sqlc.arg(owner_id) AND seq > sqlc.arg(seq);

-- name: ListMentions :many
SELECT m.*, CAST(COALESCE((SELECT level FROM mention_settings s WHERE s.owner_id = m.owner_id), 'view') AS TEXT) AS agent_level
FROM mentions m WHERE m.owner_id = sqlc.arg(owner_id) AND artifact_id = sqlc.arg(artifact_id) ORDER BY created_at, person_id;

-- name: StoreMention :exec
INSERT INTO mentions (owner_id, artifact_id, person_id, first_place, by_kind, by_id, handle_text, excerpt, state, created_at, invited_at)
VALUES (sqlc.arg(owner_id), sqlc.arg(artifact_id), sqlc.arg(person_id), sqlc.arg(first_place), sqlc.arg(by_kind), sqlc.arg(by_id),
  sqlc.arg(handle_text), sqlc.arg(excerpt), sqlc.arg(state), sqlc.arg(created_at), sqlc.arg(invited_at))
ON CONFLICT (artifact_id, person_id) DO UPDATE SET state = excluded.state, invited_at = excluded.invited_at, excerpt = excluded.excerpt;

-- name: MentionSettings :many
SELECT CAST(COALESCE(s.level, 'view') AS TEXT) AS level, CAST(COALESCE(a.person_id, '') AS TEXT) AS person_id,
  -- As in MovedAway, keep the name the viewer knew before a block.
  CAST(CASE WHEN b.owner_id IS NOT NULL AND (p.changed_at >= b.created_at OR EXISTS (
      SELECT 1 FROM share_old_handles t WHERE t.owner_id = b.owner_id AND t.ended_at >= b.created_at))
    THEN COALESCE((SELECT o.handle FROM share_old_handles o WHERE o.owner_id = b.owner_id AND o.ended_at >= b.created_at
      ORDER BY o.ended_at, o.id LIMIT 1), '') ELSE COALESCE(p.handle, '') END AS TEXT) AS handle,
  CAST(CASE WHEN b.owner_id IS NOT NULL THEN '' ELSE COALESCE(p.name, '') END AS TEXT) AS name
FROM mention_clock c LEFT JOIN mention_settings s ON s.owner_id = sqlc.arg(owner_id)
LEFT JOIN mention_permissions a ON a.owner_id = sqlc.arg(owner_id) AND a.allowed
LEFT JOIN share_profiles p ON p.owner_id = a.person_id
LEFT JOIN share_blocks b ON b.owner_id = a.person_id AND b.person_id = a.owner_id
WHERE c.id = 1 ORDER BY handle, a.person_id;

-- name: ForgetMentionPermission :exec
UPDATE mention_permissions SET allowed = FALSE WHERE owner_id = sqlc.arg(owner_id) AND person_id = sqlc.arg(person_id);

-- name: WithdrawMention :exec
-- Unlike ForgetMentionPermission this also overrides an earlier acceptance.
INSERT INTO mention_permissions (owner_id, person_id, allowed) VALUES (sqlc.arg(owner_id), sqlc.arg(person_id), FALSE)
ON CONFLICT (owner_id, person_id) DO UPDATE SET allowed = FALSE;

-- name: AllowMentions :exec
-- The trigger stamps when: words saved before it are settled.
INSERT INTO mention_permissions (owner_id, person_id, allowed) VALUES (sqlc.arg(owner_id), sqlc.arg(person_id), TRUE)
ON CONFLICT (owner_id, person_id) DO UPDATE SET allowed = TRUE;

-- name: CloseAgentQuestionsAbout :exec
UPDATE mentions SET state = 'refused', excerpt = ''
WHERE owner_id = sqlc.arg(owner_id) AND person_id = sqlc.arg(person_id) AND by_kind = 'agent' AND state = 'asked';

-- name: MentionLevel :one
SELECT level FROM mention_settings WHERE owner_id = sqlc.arg(owner_id);

-- name: SetMentionLevel :exec
INSERT INTO mention_settings (owner_id, level, updated_at) VALUES (sqlc.arg(owner_id), sqlc.arg(level), sqlc.arg(updated_at))
ON CONFLICT (owner_id) DO UPDATE SET level = excluded.level, updated_at = excluded.updated_at;

-- name: MentionStanding :one
-- A word still waiting for the worker when the owner allowed the person
-- is settled like an earlier question, not a new invitation. A copy sent to an
-- address makes nobody known: its sender never learns who has the address. (A
-- stop link in an email to a @name is a row in share_invites that is no invite.)
SELECT CAST(COALESCE((
  SELECT CASE WHEN NOT a.allowed THEN 'ask' WHEN a.mention_seq > sqlc.arg(seq_at_save) THEN 'settled' ELSE 'known' END
  FROM mention_permissions a
  WHERE a.owner_id = sqlc.arg(owner_id) AND a.person_id = sqlc.arg(person_id)
), CASE WHEN EXISTS (
  SELECT 1 FROM share_people p WHERE p.owner_id = sqlc.arg(owner_id) AND p.person_id = sqlc.arg(person_id) AND p.state = 'in'
    AND p.mention_seq <= sqlc.arg(seq_at_save)
) OR EXISTS (
  SELECT 1 FROM copies c JOIN copy_recipients r ON r.copy_id = c.id
  WHERE c.owner_id = sqlc.arg(owner_id) AND r.person_id = sqlc.arg(person_id) AND r.state = 'accepted'
    AND r.mention_seq <= sqlc.arg(seq_at_save)
    AND NOT EXISTS (SELECT 1 FROM share_invites i WHERE i.copy_id = c.id AND (i.email_only = 1 OR i.expires_at > i.created_at))
) THEN 'known' ELSE 'ask' END) AS TEXT) AS standing;

-- name: CloseMentionQuestions :exec
UPDATE mentions SET state = 'refused', excerpt = ''
WHERE owner_id = sqlc.arg(owner_id) AND artifact_id = sqlc.arg(artifact_id) AND state = 'asked';

-- name: PurgeMentions :exec
DELETE FROM mentions WHERE owner_id = sqlc.arg(owner_id) AND artifact_id = sqlc.arg(artifact_id);

-- name: PurgeMentionAsks :exec
DELETE FROM mention_asks WHERE owner_id = sqlc.arg(owner_id) AND artifact_id = sqlc.arg(artifact_id);

-- name: AgentPostMentions :many
-- An explicit choice takes precedence over prior acceptances.
-- No lookup of a stranger's account on the post path. As in MentionStanding,
-- a copy sent to an address makes nobody known.
WITH accepted AS (
  SELECT person_id, mention_seq FROM share_people WHERE owner_id = sqlc.arg(owner_id) AND state = 'in'
  UNION ALL
  SELECT r.person_id, r.mention_seq FROM copies c JOIN copy_recipients r ON r.copy_id = c.id
    WHERE c.owner_id = sqlc.arg(owner_id) AND r.state = 'accepted'
    AND NOT EXISTS (SELECT 1 FROM share_invites i WHERE i.copy_id = c.id AND (i.email_only = 1 OR i.expires_at > i.created_at))
), eligible AS (
  SELECT a.person_id, a.mention_seq FROM accepted a WHERE NOT EXISTS (
    SELECT 1 FROM mention_permissions x WHERE x.owner_id = sqlc.arg(owner_id) AND x.person_id = a.person_id
  )
  UNION ALL
  SELECT person_id, mention_seq FROM mention_permissions WHERE owner_id = sqlc.arg(owner_id) AND allowed
), known AS (
  SELECT p.handle, p.owner_id, MIN(a.mention_seq) AS first_seq
  FROM eligible a JOIN share_profiles p ON p.owner_id = a.person_id
  GROUP BY p.handle, p.owner_id
)
SELECT sqlc.embed(m), CAST(COALESCE(k.owner_id, '') AS TEXT) AS recipient,
  CAST(COALESCE(d.state, '') AS TEXT) AS decision
FROM mention_asks m LEFT JOIN known k ON k.handle = m.handle_text AND k.first_seq <= m.name_seq
LEFT JOIN mentions d ON d.owner_id = m.owner_id AND d.artifact_id = m.artifact_id
  AND d.first_place = m.first_place AND d.by_kind = m.by_kind AND d.by_id = m.by_id AND d.handle_text = m.handle_text
WHERE m.owner_id = sqlc.arg(owner_id) AND m.artifact_id = sqlc.arg(artifact_id)
  AND m.first_place = sqlc.arg(first_place) AND m.by_kind = 'agent' AND m.by_id = sqlc.arg(by_id)
ORDER BY m.seq;
