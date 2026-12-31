ALTER TABLE identifier_validation_tasks
    ADD COLUMN IF NOT EXISTS challenge_hash VARCHAR(128) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS challenge_expires_at TIMESTAMPTZ;
