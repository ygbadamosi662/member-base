ALTER TABLE membership_identifier_requirements
    ADD COLUMN IF NOT EXISTS custom_key VARCHAR(100);
