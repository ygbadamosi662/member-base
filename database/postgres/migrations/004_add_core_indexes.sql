-- 004_add_core_indexes.sql

CREATE INDEX IF NOT EXISTS idx_creators_active ON creators (id) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_creator_credentials_creator ON creator_credentials (creator_id);
CREATE INDEX IF NOT EXISTS idx_memberships_creator_active ON memberships (creator_id, created_at DESC) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_membership_id_reqs_membership ON membership_identifier_requirements (membership_id);
CREATE INDEX IF NOT EXISTS idx_membership_deps_membership ON membership_dependencies (membership_id);
CREATE INDEX IF NOT EXISTS idx_membership_terms_membership ON membership_terms_versions (membership_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_membership_auth_reqs_membership ON membership_authenticator_requirements (membership_id);
CREATE INDEX IF NOT EXISTS idx_audit_events_creator_time ON audit_events (creator_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_audit_events_membership_time ON audit_events (membership_id, created_at DESC);
