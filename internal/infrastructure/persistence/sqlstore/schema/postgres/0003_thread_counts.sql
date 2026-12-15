-- Each thread keeps its number of posts and of open questions, so lists of
-- hundreds of threads read them from the row instead of counting per row
-- (issue #31). Triggers keep them right whatever writes the posts and
-- questions. Keep in step with schema/sqlite/0003_thread_counts.sql.
ALTER TABLE threads ADD COLUMN post_count BIGINT NOT NULL DEFAULT 0;
ALTER TABLE threads ADD COLUMN open_questions BIGINT NOT NULL DEFAULT 0;

UPDATE threads SET
  post_count = (SELECT COUNT(*) FROM posts p WHERE p.thread_id = threads.id),
  open_questions = (SELECT COUNT(*) FROM questions q WHERE q.thread_id = threads.id AND q.status = 'open');

-- Posts never move between threads, so the post triggers count inserts and
-- deletes only; a post whose thread_id changed would leave both counts wrong.
CREATE FUNCTION threads_count_posts() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF TG_OP = 'INSERT' THEN
    UPDATE threads SET post_count = post_count + 1 WHERE id = NEW.thread_id;
  ELSE
    UPDATE threads SET post_count = post_count - 1 WHERE id = OLD.thread_id;
  END IF;
  RETURN NULL;
END $$;

CREATE TRIGGER posts_count AFTER INSERT OR DELETE ON posts
FOR EACH ROW EXECUTE FUNCTION threads_count_posts();

CREATE FUNCTION threads_count_open_questions() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF TG_OP IN ('UPDATE', 'DELETE') AND OLD.status = 'open' THEN
    UPDATE threads SET open_questions = open_questions - 1 WHERE id = OLD.thread_id;
  END IF;
  IF TG_OP IN ('INSERT', 'UPDATE') AND NEW.status = 'open' THEN
    UPDATE threads SET open_questions = open_questions + 1 WHERE id = NEW.thread_id;
  END IF;
  RETURN NULL;
END $$;

-- Only the changes that move a count fire it, as on SQLite: saving a closed
-- question again, or an open one as open, touches no thread.
CREATE TRIGGER questions_count_insert AFTER INSERT ON questions
FOR EACH ROW WHEN (NEW.status = 'open') EXECUTE FUNCTION threads_count_open_questions();

CREATE TRIGGER questions_count_delete AFTER DELETE ON questions
FOR EACH ROW WHEN (OLD.status = 'open') EXECUTE FUNCTION threads_count_open_questions();

CREATE TRIGGER questions_count_update AFTER UPDATE OF status, thread_id ON questions
FOR EACH ROW WHEN ((OLD.status = 'open') <> (NEW.status = 'open') OR OLD.thread_id <> NEW.thread_id)
EXECUTE FUNCTION threads_count_open_questions();
