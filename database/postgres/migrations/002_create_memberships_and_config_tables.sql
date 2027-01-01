-- 002_create_memberships_and_config_tables.sql

CREATE TABLE IF NOT EXISTS memberships (
    id VARCHAR(255) PRIMARY KEY,
    creator_id VARCHAR(255) NOT NULL REFERENCES creators(id),
    name VARCHAR(255) NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    contact_identifier_key VARCHAR(255),
    contact_notification_channel VARCHAR(50),
    active_terms_version VARCHAR(100),
    config_version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS membership_identifier_requirements (
    id VARCHAR(255) PRIMARY KEY,
    membership_id VARCHAR(255) NOT NULL REFERENCES memberships(id),
    identifier_key VARCHAR(255) NOT NULL,
    category VARCHAR(100) NOT NULL,
    country_code VARCHAR(8),
    document_type VARCHAR(100),
    custom_key VARCHAR(100),
    allowed_country_codes JSONB NOT NULL DEFAULT '[]'::jsonb,
    validators JSONB NOT NULL DEFAULT '[]'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (membership_id, identifier_key)
);

CREATE TABLE IF NOT EXISTS membership_dependencies (
    id VARCHAR(255) PRIMARY KEY,
    membership_id VARCHAR(255) NOT NULL REFERENCES memberships(id),
    dependency_membership_id VARCHAR(255) NOT NULL REFERENCES memberships(id),
    selected_authenticators JSONB NOT NULL DEFAULT '[]'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (membership_id, dependency_membership_id),
    CHECK (membership_id <> dependency_membership_id)
);

CREATE TABLE IF NOT EXISTS membership_terms_versions (
    id VARCHAR(255) PRIMARY KEY,
    membership_id VARCHAR(255) NOT NULL REFERENCES memberships(id),
    version VARCHAR(100) NOT NULL,
    title VARCHAR(255) NOT NULL,
    content_url TEXT NOT NULL DEFAULT '',
    content_hash VARCHAR(128) NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (membership_id, version)
);

CREATE TABLE IF NOT EXISTS membership_authenticator_requirements (
    id VARCHAR(255) PRIMARY KEY,
    membership_id VARCHAR(255) NOT NULL REFERENCES memberships(id),
    identifier_key VARCHAR(255) NOT NULL,
    authenticator_type VARCHAR(100) NOT NULL,
    config JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (membership_id, identifier_key, authenticator_type)
);

CREATE TABLE IF NOT EXISTS membership_credential_issuance_configs (
    id VARCHAR(255) PRIMARY KEY,
    membership_id VARCHAR(255) NOT NULL UNIQUE REFERENCES memberships(id),
    credential_type VARCHAR(100) NOT NULL,
    expiration_seconds BIGINT NOT NULL CHECK (expiration_seconds > 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
