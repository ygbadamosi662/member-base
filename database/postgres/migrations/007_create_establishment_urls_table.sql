-- 007_create_establishment_urls_table.sql

CREATE TABLE IF NOT EXISTS membership_establishment_urls (
    id VARCHAR(255) PRIMARY KEY,
    membership_id VARCHAR(255) NOT NULL REFERENCES memberships(id),
    creator_id VARCHAR(255) NOT NULL REFERENCES creators(id),
    token_hash VARCHAR(64) NOT NULL UNIQUE,
    status VARCHAR(50) NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'disabled', 'revoked', 'superseded')),
    disabled_at TIMESTAMPTZ,
    revoked_at TIMESTAMPTZ,
    superseded_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Enforce at most one current (active or disabled) establishment URL per membership
CREATE UNIQUE INDEX IF NOT EXISTS idx_est_urls_one_current
    ON membership_establishment_urls (membership_id)
    WHERE status IN ('active', 'disabled');

CREATE INDEX IF NOT EXISTS idx_est_urls_membership ON membership_establishment_urls (membership_id, created_at DESC);
