-- Which artifacts use a template or a block of the owner's, and when they last
-- did, so that its page finds the newest without reading everything posted.
-- Triggers keep it right whatever stores or purges a post. Rows of a deleted
-- artifact stay until its purge, so undoing the delete needs nothing here.
-- Keep in step with schema/sqlite/0080_catalog_uses.sql.
-- An old attachment may hold arbitrary text. Catalog names are at most 40
-- characters; longer values can exceed the PostgreSQL index entry limit.
CREATE TABLE catalog_uses (
  owner_id TEXT NOT NULL,
  name TEXT NOT NULL,
  thread_id TEXT NOT NULL,
  used_at BIGINT NOT NULL,
  PRIMARY KEY (thread_id, name)
);

-- The template, and the owner's blocks: one of those stands in the content as
-- "block":{"name":…}, a built-in one as "block":"text".
CREATE FUNCTION catalog_names(template TEXT, view TEXT, file TEXT) RETURNS SETOF TEXT LANGUAGE sql IMMUTABLE AS $$
  SELECT template WHERE length(template) BETWEEN 1 AND 40
  UNION
  SELECT m[1] FROM regexp_matches(view, '"block":\{"name":"([a-z0-9-]+)"', 'g') m WHERE length(m[1]) <= 40 AND view LIKE '%"block":{"name":"%'
  UNION
  SELECT m[1] FROM regexp_matches(file, '"block":\{"name":"([a-z0-9-]+)"', 'g') m WHERE length(m[1]) <= 40 AND file LIKE '%"block":{"name":"%'
$$;

INSERT INTO catalog_uses (owner_id, name, thread_id, used_at)
SELECT p.owner_id, u.name, p.thread_id, MAX(p.created_at)
FROM attachments a JOIN posts p ON p.id = a.post_id CROSS JOIN LATERAL catalog_names(a.template, a.view, a.file) AS u(name)
GROUP BY p.owner_id, p.thread_id, u.name;

CREATE INDEX catalog_uses_newest ON catalog_uses (owner_id, name, used_at DESC, thread_id);

CREATE FUNCTION attachments_uses() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  INSERT INTO catalog_uses AS c (owner_id, name, thread_id, used_at)
  SELECT p.owner_id, u.name, p.thread_id, p.created_at
  FROM posts p CROSS JOIN LATERAL catalog_names(NEW.template, NEW.view, NEW.file) AS u(name) WHERE p.id = NEW.post_id ORDER BY u.name
  ON CONFLICT (thread_id, name) DO UPDATE SET used_at = excluded.used_at WHERE excluded.used_at > c.used_at;
  RETURN NULL;
END $$;

CREATE TRIGGER attachments_use AFTER INSERT ON attachments
FOR EACH ROW WHEN (NEW.template <> '' OR NEW.view LIKE '%"block":{"name":"%' OR NEW.file LIKE '%"block":{"name":"%') EXECUTE FUNCTION attachments_uses();

-- Posts go only with their whole artifact.
CREATE FUNCTION posts_uses() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  DELETE FROM catalog_uses WHERE thread_id = OLD.thread_id;
  RETURN NULL;
END $$;

CREATE TRIGGER posts_forget_uses AFTER DELETE ON posts FOR EACH ROW EXECUTE FUNCTION posts_uses();
