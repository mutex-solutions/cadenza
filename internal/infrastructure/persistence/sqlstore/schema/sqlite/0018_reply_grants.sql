-- The replies that need each grant given by attaching an artifact to a reply
-- (R16). A grant stays while any reply that added access still needs it;
-- taking back a reply removes its link and deletes the grant only when no
-- reply link remains. Keep in step with schema/postgres/0018_reply_grants.sql.

CREATE TABLE reply_grants (
  owner_id TEXT NOT NULL,
  reply_id TEXT NOT NULL,
  grant_id TEXT NOT NULL,
  PRIMARY KEY (owner_id, reply_id, grant_id)
);
CREATE INDEX reply_grants_grant ON reply_grants (owner_id, grant_id);

-- Existing reply grants named their creating reply on the grants row.
INSERT INTO reply_grants (owner_id, reply_id, grant_id)
SELECT owner_id, reply_id, id FROM grants WHERE origin = 'reply' AND reply_id <> '';
