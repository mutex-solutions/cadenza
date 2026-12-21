-- The owner's uploads, canvases and drafts remember the phone or browser
-- they came from (a signed-in or an approved device) and the name it had
-- then, so the library can group them by client without looking the device
-- up. Ones made before this have none. Keep in step with
-- schema/postgres/0031_item_client.sql.
ALTER TABLE threads ADD COLUMN client_id TEXT NOT NULL DEFAULT '';
ALTER TABLE threads ADD COLUMN client_name TEXT NOT NULL DEFAULT '';
ALTER TABLE drafts ADD COLUMN client_id TEXT NOT NULL DEFAULT '';
ALTER TABLE drafts ADD COLUMN client_name TEXT NOT NULL DEFAULT '';

-- The counts group by client too: the index keeps holding all they read.
DROP INDEX threads_owner_counts;
CREATE INDEX threads_owner_counts ON threads (owner_id, machine_id, client_name, author, status, open_questions, session_id, search_key, id);
