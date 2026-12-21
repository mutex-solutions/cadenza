-- A post that is only a question (a decision, or one block that asks) says
-- so, and each thread counts them next to its posts: a library row whose
-- posts are all questions is told apart from the row alone. Posts written
-- before this count as work. Keep in step with
-- schema/sqlite/0030_question_posts.sql.
ALTER TABLE posts ADD COLUMN question BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE threads ADD COLUMN question_posts BIGINT NOT NULL DEFAULT 0;

CREATE OR REPLACE FUNCTION threads_count_posts() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF TG_OP = 'INSERT' THEN
    UPDATE threads SET post_count = post_count + 1,
      question_posts = question_posts + CASE WHEN NEW.question THEN 1 ELSE 0 END
    WHERE id = NEW.thread_id;
  ELSE
    UPDATE threads SET post_count = post_count - 1,
      question_posts = question_posts - CASE WHEN OLD.question THEN 1 ELSE 0 END
    WHERE id = OLD.thread_id;
  END IF;
  RETURN NULL;
END $$;
