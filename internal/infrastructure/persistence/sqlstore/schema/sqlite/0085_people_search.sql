-- The people field looks for people by the words of their handle and name, made
-- by internal/pkg/searchtext, each after a space (makePeopleWords).
-- Keep in step with schema/postgres/0085_people_search.sql.
ALTER TABLE share_profiles ADD COLUMN search_words TEXT NOT NULL DEFAULT '';
UPDATE share_profiles SET search_words = COALESCE((SELECT m.words FROM made_people_words m WHERE m.owner_id = share_profiles.owner_id), '');
DROP TABLE IF EXISTS made_people_words;

-- Who blocked somebody is asked on every read of what they share.
CREATE INDEX share_blocks_person ON share_blocks (person_id);
