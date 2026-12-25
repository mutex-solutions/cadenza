-- How an account's new pictures are stored. Keep in step with
-- schema/postgres/0045_picture_settings.sql.

-- sharp is 1 when PNG pictures are kept without loss, 0 when they are made
-- smaller; an account without a row makes them smaller.
CREATE TABLE picture_settings (
  owner_id   TEXT PRIMARY KEY,
  sharp      BIGINT NOT NULL,
  updated_at BIGINT NOT NULL
);
