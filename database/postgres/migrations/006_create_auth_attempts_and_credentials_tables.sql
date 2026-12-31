-- 006_create_auth_attempts_and_credentials_tables.sql

CREATE TABLE IF NOT EXISTS member_authentication_attempts (
    id VARCHAR(255) PRIMARY KEY,
    membership_id VARCHAR(255) NOT NULL REFERENCES memberships(id),
    member_id VARCHAR(255) NOT NULL REFERENCES members(id),
    identifier_key VARCHAR(255) NOT NULL,
    status VARCHAR(50) NOT NULL DEFAULT 'in_progress' CHECK (status IN ('in_progress', 'succeeded', 'failed', 'expired', 'cancelled')),
    expires_at TIMESTAMPTZ NOT NULL,
    completed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_auth_attempts_member ON member_authentication_attempts (member_id, created_at DESC);

CREATE TABLE IF NOT EXISTS member_authentication_tasks (
    id VARCHAR(255) PRIMARY KEY,
    attempt_id VARCHAR(255) NOT NULL REFERENCES member_authentication_attempts(id) ON DELETE CASCADE,
    membership_id VARCHAR(255) NOT NULL REFERENCES memberships(id),
    member_id VARCHAR(255) NOT NULL REFERENCES members(id),
    dependency_membership_id VARCHAR(255) NOT NULL DEFAULT '',
    identifier_key VARCHAR(255) NOT NULL,
    authenticator_type VARCHAR(100) NOT NULL,
    status VARCHAR(50) NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'in_progress', 'succeeded', 'failed', 'expired', 'cancelled')),
    challenge_hash VARCHAR(64) NOT NULL DEFAULT '',
    challenge_expires_at TIMESTAMPTZ,
    attempt_count INT NOT NULL DEFAULT 0,
    last_error_code VARCHAR(100) NOT NULL DEFAULT '',
    succeeded_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (attempt_id, dependency_membership_id, identifier_key, authenticator_type)
);

CREATE INDEX IF NOT EXISTS idx_auth_tasks_attempt ON member_authentication_tasks (attempt_id);

CREATE TABLE IF NOT EXISTS member_access_credentials (
    id VARCHAR(255) PRIMARY KEY,
    membership_id VARCHAR(255) NOT NULL REFERENCES memberships(id),
    member_id VARCHAR(255) NOT NULL REFERENCES members(id),
    credential_type VARCHAR(100) NOT NULL DEFAULT 'opaque_access_token',
    token_hash VARCHAR(64) NOT NULL UNIQUE,
    issued_config_version BIGINT NOT NULL DEFAULT 1,
    expires_at TIMESTAMPTZ NOT NULL,
    revoked_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_member_creds_member ON member_access_credentials (member_id, created_at DESC);
