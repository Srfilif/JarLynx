-- LinkDrop Initial Migration
-- Version: 1.0
-- Description: Create core tables for users, sessions, links, events, and abuse reports

-- +goose Up
-- +goose StatementBegin
-- Enable UUID extension
CREATE EXTENSION IF NOT EXISTS "pgcrypto";

-- Users table
CREATE TABLE users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email_normalized TEXT UNIQUE NOT NULL,
    password_hash TEXT NOT NULL,
    email_verified_at TIMESTAMPTZ NULL,
    status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'suspended', 'deleted')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Index for email lookups
CREATE INDEX idx_users_email ON users(email_normalized);

-- Sessions table
CREATE TABLE sessions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash BYTEA UNIQUE NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    expires_at TIMESTAMPTZ NOT NULL,
    last_seen_at TIMESTAMPTZ NULL,
    revoked_at TIMESTAMPTZ NULL
);

-- Indexes for sessions
CREATE INDEX idx_sessions_user_id ON sessions(user_id);
CREATE INDEX idx_sessions_expires_at ON sessions(expires_at);
CREATE INDEX idx_sessions_token_hash ON sessions(token_hash);

-- Links table
CREATE TABLE links (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code TEXT UNIQUE NOT NULL,
    owner_user_id UUID NULL REFERENCES users(id) ON DELETE SET NULL,
    privacy_mode TEXT NOT NULL CHECK (privacy_mode IN ('quick', 'e2ee')),
    payload_ciphertext BYTEA NOT NULL,
    payload_nonce BYTEA NOT NULL DEFAULT '',
    encryption_key_version TEXT NULL,
    status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'disabled', 'expired', 'deleted')),
    expires_at TIMESTAMPTZ NULL,
    max_uses BIGINT NULL CHECK (max_uses IS NULL OR max_uses > 0),
    use_count BIGINT NOT NULL DEFAULT 0 CHECK (use_count >= 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at TIMESTAMPTZ NULL
);

-- Indexes for links
CREATE UNIQUE INDEX idx_links_code ON links(code);
CREATE INDEX idx_links_owner_created ON links(owner_user_id, created_at DESC) WHERE owner_user_id IS NOT NULL;
CREATE INDEX idx_links_status_expires ON links(status, expires_at) WHERE status IN ('active', 'disabled');
CREATE INDEX idx_links_expires_at ON links(expires_at) WHERE expires_at IS NOT NULL;

-- Link events table (minimal analytics)
CREATE TABLE link_events (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    link_id UUID NOT NULL REFERENCES links(id) ON DELETE CASCADE,
    event_type TEXT NOT NULL,
    occurred_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    country_code TEXT NULL,
    referrer_category TEXT NULL,
    device_category TEXT NULL
);

-- Indexes for link_events
CREATE INDEX idx_link_events_link_occurred ON link_events(link_id, occurred_at DESC);
CREATE INDEX idx_link_events_occurred ON link_events(occurred_at);

-- Link daily stats table (aggregated)
CREATE TABLE link_daily_stats (
    link_id UUID NOT NULL REFERENCES links(id) ON DELETE CASCADE,
    day DATE NOT NULL,
    click_count BIGINT NOT NULL DEFAULT 0,
    PRIMARY KEY (link_id, day)
);

-- Abuse reports table
CREATE TABLE abuse_reports (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    link_id UUID NULL REFERENCES links(id) ON DELETE SET NULL,
    category TEXT NOT NULL CHECK (category IN ('phishing', 'malware', 'spam', 'illegal', 'other')),
    reporter_contact TEXT NULL,
    description TEXT NULL,
    status TEXT NOT NULL DEFAULT 'received' CHECK (status IN ('received', 'investigating', 'resolved', 'dismissed')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    resolved_at TIMESTAMPTZ NULL
);

-- Index for abuse reports
CREATE INDEX idx_abuse_reports_link ON abuse_reports(link_id);
CREATE INDEX idx_abuse_reports_status ON abuse_reports(status);

-- Email verification tokens
CREATE TABLE email_verification_tokens (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash BYTEA UNIQUE NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    used_at TIMESTAMPTZ NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_email_verification_user ON email_verification_tokens(user_id);
CREATE INDEX idx_email_verification_expires ON email_verification_tokens(expires_at);

-- Password reset tokens
CREATE TABLE password_reset_tokens (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash BYTEA UNIQUE NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    used_at TIMESTAMPTZ NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_password_reset_user ON password_reset_tokens(user_id);
CREATE INDEX idx_password_reset_expires ON password_reset_tokens(expires_at);

-- User vaults (for E2EE key management)
CREATE TABLE user_vaults (
    user_id UUID PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    vault_format_version INTEGER NOT NULL DEFAULT 1,
    wrapped_vault_key BYTEA NOT NULL,
    wrap_nonce BYTEA NOT NULL,
    kdf_algorithm TEXT NOT NULL DEFAULT 'argon2id',
    kdf_salt BYTEA NOT NULL,
    kdf_parameters JSONB NOT NULL DEFAULT '{"memory": 65536, "iterations": 3, "parallelism": 4, "key_length": 32}',
    recovery_wrapped_key BYTEA NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Function to update updated_at timestamp
CREATE OR REPLACE FUNCTION update_updated_at_column()
RETURNS TRIGGER AS $$
BEGIN
    NEW.updated_at = NOW();
    RETURN NEW;
END;
$$ language 'plpgsql';

-- Triggers for updated_at
CREATE TRIGGER update_users_updated_at BEFORE UPDATE ON users
    FOR EACH ROW EXECUTE FUNCTION update_updated_at_column();

CREATE TRIGGER update_links_updated_at BEFORE UPDATE ON links
    FOR EACH ROW EXECUTE FUNCTION update_updated_at_column();

CREATE TRIGGER update_user_vaults_updated_at BEFORE UPDATE ON user_vaults
    FOR EACH ROW EXECUTE FUNCTION update_updated_at_column();

-- Comments for documentation
COMMENT ON TABLE users IS 'User accounts';
COMMENT ON TABLE sessions IS 'Authentication sessions (token hashed)';
COMMENT ON TABLE links IS 'Short links (Quick Link or E2EE)';
COMMENT ON TABLE link_events IS 'Minimal analytics events (no PII)';
COMMENT ON TABLE link_daily_stats IS 'Aggregated daily click counts';
COMMENT ON TABLE abuse_reports IS 'User-submitted abuse reports';
COMMENT ON TABLE email_verification_tokens IS 'Email verification tokens (hashed)';
COMMENT ON TABLE password_reset_tokens IS 'Password reset tokens (hashed)';
COMMENT ON TABLE user_vaults IS 'Encrypted vault keys for E2EE link management';

COMMENT ON COLUMN links.payload_ciphertext IS 'Encrypted payload: Quick Link = destination URL; E2EE = private data object';
COMMENT ON COLUMN links.payload_nonce IS 'Nonce for E2EE ciphertext (empty for Quick Links)';
COMMENT ON COLUMN links.encryption_key_version IS 'Key version for Quick Link encryption (e.g., v1, v2)';
COMMENT ON COLUMN links.privacy_mode IS 'quick = server-encrypted at rest; e2ee = client-encrypted end-to-end';

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TRIGGER IF EXISTS update_user_vaults_updated_at ON user_vaults;
DROP TRIGGER IF EXISTS update_links_updated_at ON links;
DROP TRIGGER IF EXISTS update_users_updated_at ON users;
DROP FUNCTION IF EXISTS update_updated_at_column();
DROP TABLE IF EXISTS user_vaults;
DROP TABLE IF EXISTS password_reset_tokens;
DROP TABLE IF EXISTS email_verification_tokens;
DROP TABLE IF EXISTS abuse_reports;
DROP TABLE IF EXISTS link_daily_stats;
DROP TABLE IF EXISTS link_events;
DROP TABLE IF EXISTS sessions;
DROP TABLE IF EXISTS links;
DROP TABLE IF EXISTS users;
-- +goose StatementEnd