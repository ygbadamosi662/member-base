ALTER TABLE membership_identifier_requirements
    ADD COLUMN IF NOT EXISTS allowed_country_codes JSONB NOT NULL DEFAULT '[]'::jsonb;

ALTER TABLE member_identifiers
    ADD COLUMN IF NOT EXISTS country_code VARCHAR(8) NOT NULL DEFAULT '';
