CREATE TABLE blocks (
  owner_id   TEXT NOT NULL,
  name       TEXT NOT NULL,
  version    BIGINT NOT NULL,
  source     TEXT NOT NULL,
  definition TEXT NOT NULL,
  created_at BIGINT NOT NULL,
  PRIMARY KEY (owner_id, name, version)
);
