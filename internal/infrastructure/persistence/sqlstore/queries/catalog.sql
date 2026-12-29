-- name: CreateBlock :exec
INSERT INTO blocks (owner_id, name, version, source, definition, created_at)
VALUES (sqlc.arg(owner_id), sqlc.arg(name), sqlc.arg(version), sqlc.arg(source), sqlc.arg(definition), sqlc.arg(created_at));

-- name: CatalogHeads :many
SELECT * FROM catalog_heads WHERE owner_id = sqlc.arg(owner_id) ORDER BY used_at DESC, name;

-- name: CatalogHead :one
SELECT * FROM catalog_heads WHERE owner_id = sqlc.arg(owner_id) AND kind = sqlc.arg(kind) AND name = sqlc.arg(name);

-- name: PutCatalogHead :exec
INSERT INTO catalog_heads (owner_id,kind,name,use_version,waiting_version,used_at,deleted_at,created_at)
VALUES (sqlc.arg(owner_id), sqlc.arg(kind), sqlc.arg(name), sqlc.arg(use_version), sqlc.arg(waiting_version), sqlc.arg(used_at), sqlc.arg(deleted_at), sqlc.arg(created_at))
ON CONFLICT (owner_id,kind,name) DO UPDATE SET use_version=excluded.use_version,
waiting_version=excluded.waiting_version,used_at=excluded.used_at,deleted_at=excluded.deleted_at;

-- name: BlockVersions :many
SELECT version, source, created_at FROM blocks WHERE owner_id = sqlc.arg(owner_id) AND name = sqlc.arg(name) ORDER BY version DESC;

-- name: RememberBlockSelection :exec
UPDATE blocks SET source = 'agent-selected'
WHERE blocks.owner_id = sqlc.arg(owner_id) AND blocks.name = sqlc.arg(name) AND source = 'agent'
AND version > 1 AND version <> sqlc.arg(next_version)
AND version = (SELECT use_version FROM catalog_heads h WHERE h.owner_id = sqlc.arg(owner_id) AND h.kind = 'block' AND h.name = sqlc.arg(name));

-- name: TemplateVersions :many
SELECT version, source, created_at FROM templates WHERE owner_id = sqlc.arg(owner_id) AND name = sqlc.arg(name) ORDER BY version DESC;

-- name: TemplatesWithoutBlock :many
SELECT name, version FROM templates
WHERE owner_id = sqlc.arg(owner_id) AND definition LIKE sqlc.arg(uses) AND blocks NOT LIKE sqlc.arg(says) ORDER BY name, version;

-- name: SetTemplateBlocks :exec
UPDATE templates SET blocks = sqlc.arg(blocks)
WHERE owner_id = sqlc.arg(owner_id) AND name = sqlc.arg(name) AND version = sqlc.arg(version);

-- name: CatalogThreads :many
-- The artifacts that use a template or block, the newest use first.
SELECT t.id, t.title FROM catalog_uses u JOIN threads t ON t.id = u.thread_id AND t.owner_id = u.owner_id
WHERE u.owner_id = sqlc.arg(owner_id) AND u.name = sqlc.arg(name) ORDER BY u.used_at DESC, u.thread_id LIMIT CAST(sqlc.arg(max_rows) AS BIGINT);

-- name: GetBlock :one
SELECT * FROM blocks WHERE owner_id = sqlc.arg(owner_id) AND name = sqlc.arg(name) AND version = sqlc.arg(version);

-- name: MarkCatalogUsed :exec
INSERT INTO catalog_heads (owner_id, kind, name, use_version, used_at, created_at)
VALUES (sqlc.arg(owner_id), sqlc.arg(kind), sqlc.arg(name), 1, sqlc.arg(used_at), 0)
ON CONFLICT (owner_id, kind, name) DO UPDATE SET used_at = excluded.used_at;
