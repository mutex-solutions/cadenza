-- A send that finished the copy an earlier one had left unconfirmed: asked
-- again under its own id, send_id, it finds that copy, sent_id. Keep in step
-- with schema/postgres/0065_sent_took_up.sql.
CREATE TABLE sent_took_up (
  owner_id TEXT NOT NULL,
  send_id  TEXT NOT NULL,
  sent_id  TEXT NOT NULL,
  PRIMARY KEY (owner_id, send_id)
);
