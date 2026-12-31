-- 005_create_members_and_establishment_tables.sql

CREATE TABLE IF NOT EXISTS members (
    id VARCHAR(255) PRIMARY KEY,
    membership_id VARCHAR(255) NOT NULL REFERENCES memberships(id),
    creator_id VARCHAR(255) NOT NULL REFERENCES creators(id),
    establishment_state VARCHAR(50) NOT NULL DEFAULT 'pending' CHECK (establishment_state IN ('pending', 'established')),
    status VARCHAR(50) NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'suspended', 'revoked')),
    established_at TIMESTAMPTZ,
    suspended_at TIMESTAMPTZ,
    revoked_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_members_membership_active ON members (membership_id, created_at DESC) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_members_creator_active ON members (creator_id, created_at DESC) WHERE deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS member_identifiers (
    id VARCHAR(255) PRIMARY KEY,
    membership_id VARCHAR(255) NOT NULL REFERENCES memberships(id),
    member_id VARCHAR(255) NOT NULL REFERENCES members(id),
    identifier_key VARCHAR(255) NOT NULL,
    category VARCHAR(100) NOT NULL,
    country_code VARCHAR(8) NOT NULL DEFAULT '',
    normalized_value TEXT NOT NULL,
    display_value TEXT NOT NULL,
    state VARCHAR(50) NOT NULL CHECK (state IN ('pending', 'current', 'historical')),
    version INT NOT NULL DEFAULT 1,
    supersedes_id VARCHAR(255),
    replaced_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    -- Membership-scoped uniqueness across pending, current, and historical identifiers
    UNIQUE (membership_id, identifier_key, normalized_value)
);

-- At most one current identifier per (member, identifier_key)
CREATE UNIQUE INDEX IF NOT EXISTS idx_member_identifiers_one_current
    ON member_identifiers (member_id, identifier_key)
    WHERE state = 'current';

CREATE INDEX IF NOT EXISTS idx_member_identifiers_member ON member_identifiers (member_id, identifier_key);

CREATE TABLE IF NOT EXISTS identifier_validation_tasks (
    id VARCHAR(255) PRIMARY KEY,
    membership_id VARCHAR(255) NOT NULL REFERENCES memberships(id),
    member_id VARCHAR(255) NOT NULL REFERENCES members(id),
    member_identifier_id VARCHAR(255) NOT NULL REFERENCES member_identifiers(id) ON DELETE CASCADE,
    identifier_key VARCHAR(255) NOT NULL,
    bound_normalized_value TEXT NOT NULL,
    validator_type VARCHAR(100) NOT NULL,
    status VARCHAR(50) NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'in_progress', 'succeeded', 'failed', 'temporary_failure', 'requires_revalidation')),
    attempt_count INT NOT NULL DEFAULT 0,
    last_error_code VARCHAR(100) NOT NULL DEFAULT '',
    last_error_message TEXT NOT NULL DEFAULT '',
    challenge_hash VARCHAR(128) NOT NULL DEFAULT '',
    challenge_expires_at TIMESTAMPTZ,
    validated_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (member_identifier_id, validator_type)
);

CREATE INDEX IF NOT EXISTS idx_val_tasks_member ON identifier_validation_tasks (member_id, identifier_key);

CREATE TABLE IF NOT EXISTS member_authenticator_enrollments (
    id VARCHAR(255) PRIMARY KEY,
    membership_id VARCHAR(255) NOT NULL REFERENCES memberships(id),
    member_id VARCHAR(255) NOT NULL REFERENCES members(id),
    identifier_key VARCHAR(255) NOT NULL,
    authenticator_type VARCHAR(100) NOT NULL,
    status VARCHAR(50) NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'enrolled', 'superseded', 'revoked')),
    secret_material TEXT NOT NULL DEFAULT '',
    external_subject VARCHAR(255) NOT NULL DEFAULT '',
    version INT NOT NULL DEFAULT 1,
    enrolled_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- At most one active enrolled authenticator per (member, identifier_key, authenticator_type)
CREATE UNIQUE INDEX IF NOT EXISTS idx_member_auth_one_enrolled
    ON member_authenticator_enrollments (member_id, identifier_key, authenticator_type)
    WHERE status = 'enrolled';

CREATE INDEX IF NOT EXISTS idx_member_auth_member ON member_authenticator_enrollments (member_id);

CREATE TABLE IF NOT EXISTS member_terms_acceptances (
    id VARCHAR(255) PRIMARY KEY,
    membership_id VARCHAR(255) NOT NULL REFERENCES memberships(id),
    member_id VARCHAR(255) NOT NULL REFERENCES members(id),
    terms_version VARCHAR(100) NOT NULL,
    accepted_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (member_id, terms_version)
);

CREATE TABLE IF NOT EXISTS member_reestablishment_tokens (
    id VARCHAR(255) PRIMARY KEY,
    membership_id VARCHAR(255) NOT NULL REFERENCES memberships(id),
    member_id VARCHAR(255) NOT NULL REFERENCES members(id),
    token_hash VARCHAR(64) NOT NULL UNIQUE,
    status VARCHAR(50) NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'revoked')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    revoked_at TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_reest_one_active_per_member
    ON member_reestablishment_tokens (member_id)
    WHERE status = 'active';
