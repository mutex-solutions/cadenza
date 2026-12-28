-- Which artifacts use a template or a block of the owner's, and when they last
-- did, so that its page finds the newest without reading everything posted.
-- Triggers keep it right whatever stores or purges a post. Rows of a deleted
-- artifact stay until its purge, so undoing the delete needs nothing here.
-- Keep in step with schema/postgres/0080_catalog_uses.sql.
-- An old attachment may hold arbitrary text. Catalog names are at most 40
-- characters; longer values can exceed the PostgreSQL index entry limit.
CREATE TABLE catalog_uses (
  owner_id TEXT NOT NULL,
  name TEXT NOT NULL,
  thread_id TEXT NOT NULL,
  used_at BIGINT NOT NULL,
  PRIMARY KEY (thread_id, name)
) WITHOUT ROWID;

-- A block of the owner's stands in the content as "block":{"name":…}, a
-- built-in one as "block":"text".
INSERT INTO catalog_uses (owner_id, name, thread_id, used_at)
SELECT p.owner_id, u.name, p.thread_id, MAX(p.created_at) FROM posts p JOIN (
  SELECT post_id, template AS name FROM attachments WHERE template <> ''
  UNION ALL
  SELECT a.post_id, json_extract(j.value, '$.name') FROM attachments a, json_tree(CASE
    WHEN a.view LIKE '%"block":{"name":"%' AND json_valid(a.view) THEN a.view ELSE '{}' END) j WHERE j.key = 'block' AND j.type = 'object'
  UNION ALL
  SELECT a.post_id, json_extract(j.value, '$.name') FROM attachments a, json_tree(CASE
    WHEN a.file LIKE '%"block":{"name":"%' AND json_valid(a.file) THEN a.file ELSE '{}' END) j WHERE j.key = 'block' AND j.type = 'object'
) u ON u.post_id = p.id WHERE length(u.name) BETWEEN 1 AND 40 GROUP BY p.owner_id, p.thread_id, u.name;

CREATE INDEX catalog_uses_newest ON catalog_uses (owner_id, name, used_at DESC, thread_id);

CREATE TRIGGER attachments_use_template AFTER INSERT ON attachments WHEN length(NEW.template) BETWEEN 1 AND 40 BEGIN
  INSERT INTO catalog_uses (owner_id, name, thread_id, used_at)
  SELECT owner_id, NEW.template, thread_id, created_at FROM posts WHERE id = NEW.post_id
  ON CONFLICT (thread_id, name) DO UPDATE SET used_at = excluded.used_at WHERE excluded.used_at > used_at;
END;

CREATE TRIGGER attachments_use_blocks AFTER INSERT ON attachments
WHEN NEW.view LIKE '%"block":{"name":"%' OR NEW.file LIKE '%"block":{"name":"%' BEGIN
  INSERT INTO catalog_uses (owner_id, name, thread_id, used_at)
  SELECT DISTINCT p.owner_id, json_extract(j.value, '$.name'), p.thread_id, p.created_at FROM posts p, json_tree(json_array(
    json(CASE WHEN json_valid(NEW.view) THEN NEW.view ELSE '{}' END),
    json(CASE WHEN json_valid(NEW.file) THEN NEW.file ELSE '{}' END))) j
  WHERE p.id = NEW.post_id AND j.key = 'block' AND j.type = 'object' AND length(json_extract(j.value, '$.name')) BETWEEN 1 AND 40
  ON CONFLICT (thread_id, name) DO UPDATE SET used_at = excluded.used_at WHERE excluded.used_at > used_at;
END;

-- Posts go only with their whole artifact.
CREATE TRIGGER posts_forget_uses AFTER DELETE ON posts BEGIN
  DELETE FROM catalog_uses WHERE thread_id = OLD.thread_id;
END;
