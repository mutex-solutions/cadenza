CREATE TABLE catalog_heads (
  owner_id TEXT NOT NULL,
  kind TEXT NOT NULL,
  name TEXT NOT NULL,
  use_version BIGINT NOT NULL,
  waiting_version BIGINT NOT NULL DEFAULT 0,
  used_at BIGINT NOT NULL DEFAULT 0,
  deleted_at BIGINT NOT NULL DEFAULT 0,
  created_at BIGINT NOT NULL,
  PRIMARY KEY (owner_id, kind, name)
);
INSERT INTO catalog_heads (owner_id, kind, name, use_version, created_at)
SELECT owner_id, 'template', name, MAX(version), MIN(created_at) FROM templates GROUP BY owner_id, name;
