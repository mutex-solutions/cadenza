-- Each thread keeps its number of posts and of open questions, so lists of
-- hundreds of threads read them from the row instead of counting per row
-- (issue #31). Triggers keep them right whatever writes the posts and
-- questions. Keep in step with schema/postgres/0003_thread_counts.sql.
ALTER TABLE threads ADD COLUMN post_count BIGINT NOT NULL DEFAULT 0;
ALTER TABLE threads ADD COLUMN open_questions BIGINT NOT NULL DEFAULT 0;

UPDATE threads SET
  post_count = (SELECT COUNT(*) FROM posts p WHERE p.thread_id = threads.id),
  open_questions = (SELECT COUNT(*) FROM questions q WHERE q.thread_id = threads.id AND q.status = 'open');

-- Posts never move between threads, so the post triggers count inserts and
-- deletes only; a post whose thread_id changed would leave both counts wrong.
CREATE TRIGGER posts_count_insert AFTER INSERT ON posts BEGIN
  UPDATE threads SET post_count = post_count + 1 WHERE id = NEW.thread_id;
END;

CREATE TRIGGER posts_count_delete AFTER DELETE ON posts BEGIN
  UPDATE threads SET post_count = post_count - 1 WHERE id = OLD.thread_id;
END;

CREATE TRIGGER questions_count_insert AFTER INSERT ON questions WHEN NEW.status = 'open' BEGIN
  UPDATE threads SET open_questions = open_questions + 1 WHERE id = NEW.thread_id;
END;

CREATE TRIGGER questions_count_delete AFTER DELETE ON questions WHEN OLD.status = 'open' BEGIN
  UPDATE threads SET open_questions = open_questions - 1 WHERE id = OLD.thread_id;
END;

CREATE TRIGGER questions_count_update AFTER UPDATE OF status, thread_id ON questions
WHEN (OLD.status = 'open') <> (NEW.status = 'open') OR OLD.thread_id <> NEW.thread_id BEGIN
  UPDATE threads SET open_questions = open_questions - 1 WHERE id = OLD.thread_id AND OLD.status = 'open';
  UPDATE threads SET open_questions = open_questions + 1 WHERE id = NEW.thread_id AND NEW.status = 'open';
END;
