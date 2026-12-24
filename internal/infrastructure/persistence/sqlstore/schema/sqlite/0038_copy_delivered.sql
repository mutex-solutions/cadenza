-- Whether the sender sees a copy as delivered, kept from when it arrived, so
-- a later answer never changes it. Copies from before keep what their sender
-- sees now, and an opening counts only while the person always accepts from
-- the sender, as it was shown. Keep in step with
-- schema/postgres/0038_copy_delivered.sql.
ALTER TABLE copy_recipients ADD COLUMN delivered BIGINT NOT NULL DEFAULT 0;
UPDATE copy_recipients SET delivered = 1 WHERE state = 'accepted' AND prev_state = ''
  OR EXISTS (SELECT 1 FROM copies c JOIN share_contacts k ON k.person_id = c.owner_id
    WHERE c.id = copy_recipients.copy_id AND k.owner_id = copy_recipients.person_id);
UPDATE copy_recipients SET opened_at = 0 WHERE NOT EXISTS (SELECT 1 FROM copies c JOIN share_contacts k ON k.person_id = c.owner_id
  WHERE c.id = copy_recipients.copy_id AND k.owner_id = copy_recipients.person_id);
