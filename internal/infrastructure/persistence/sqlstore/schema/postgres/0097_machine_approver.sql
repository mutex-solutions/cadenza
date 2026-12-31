-- The phone or browser that approved the computer's pairing, as signin_devices
-- has it. Computers from before have no record of it and stay ''.
ALTER TABLE machines ADD COLUMN approved_by TEXT NOT NULL DEFAULT '';
