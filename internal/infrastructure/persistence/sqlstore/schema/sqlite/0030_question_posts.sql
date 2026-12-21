-- A post that is only a question (a decision, or one block that asks) says
-- so, and each thread counts them next to its posts: a library row whose
-- posts are all questions is told apart from the row alone. Posts written
-- before this count as work. Keep in step with
-- schema/postgres/0030_question_posts.sql.
ALTER TABLE posts ADD COLUMN question BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE threads ADD COLUMN question_posts BIGINT NOT NULL DEFAULT 0;

DROP TRIGGER posts_count_insert;
DROP TRIGGER posts_count_delete;

CREATE TRIGGER posts_count_insert AFTER INSERT ON posts BEGIN
  UPDATE threads SET post_count = post_count + 1,
    question_posts = question_posts + CASE WHEN NEW.question THEN 1 ELSE 0 END
  WHERE id = NEW.thread_id;
END;

CREATE TRIGGER posts_count_delete AFTER DELETE ON posts BEGIN
  UPDATE threads SET post_count = post_count - 1,
    question_posts = question_posts - CASE WHEN OLD.question THEN 1 ELSE 0 END
  WHERE id = OLD.thread_id;
END;
