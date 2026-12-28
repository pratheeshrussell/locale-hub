-- LocaleHub Initial Schema
-- Normalized draft localization storage + immutable published release snapshots.

CREATE EXTENSION IF NOT EXISTS pgcrypto;

-- ============================================================================
-- Users & Sessions
-- ============================================================================
CREATE TABLE users (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email         TEXT NOT NULL UNIQUE,
    name          TEXT NOT NULL,
    password_hash TEXT NOT NULL,
    global_role   TEXT NOT NULL DEFAULT 'user' CHECK (global_role IN ('super_admin', 'user')),
    is_active     BOOLEAN NOT NULL DEFAULT true,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE refresh_tokens (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash  CHAR(64) NOT NULL UNIQUE,
    expires_at  TIMESTAMPTZ NOT NULL,
    revoked_at  TIMESTAMPTZ,
    user_agent  TEXT NOT NULL DEFAULT '',
    ip_address  TEXT NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_refresh_tokens_user ON refresh_tokens(user_id);
CREATE INDEX idx_refresh_tokens_expires ON refresh_tokens(expires_at);

-- ============================================================================
-- Projects & RBAC
-- ============================================================================
CREATE TABLE projects (
    id                     UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name                   TEXT NOT NULL,
    slug                   TEXT NOT NULL UNIQUE,
    description            TEXT NOT NULL DEFAULT '',
    default_locale         TEXT NOT NULL,
    is_public_delivery     BOOLEAN NOT NULL DEFAULT true,
    latest_release_version INT NOT NULL DEFAULT 0 CHECK (latest_release_version >= 0),
    created_at             TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at             TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE project_members (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id UUID NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    user_id    UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    role       TEXT NOT NULL CHECK (role IN ('owner', 'editor', 'viewer')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (project_id, user_id)
);
CREATE INDEX idx_project_members_user ON project_members(user_id);

-- ============================================================================
-- Project Languages (BCP 47)
-- ============================================================================
CREATE TABLE project_locales (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id   UUID NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    code         TEXT NOT NULL,
    display_name TEXT NOT NULL,
    bcp47_tag    TEXT NOT NULL DEFAULT '',
    is_default   BOOLEAN NOT NULL DEFAULT false,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (project_id, code)
);
CREATE UNIQUE INDEX uq_project_locales_default
    ON project_locales(project_id) WHERE is_default = true;

-- ============================================================================
-- Draft Translation Keys & Values (Optimistic Concurrency + Isolation)
-- ============================================================================
CREATE TABLE translation_keys (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id  UUID NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    key         TEXT NOT NULL,
    namespace   TEXT NOT NULL DEFAULT '',
    description TEXT NOT NULL DEFAULT '',
    version     INT NOT NULL DEFAULT 1,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (project_id, key),
    UNIQUE (id, project_id)
);
CREATE INDEX idx_translation_keys_project_ns ON translation_keys(project_id, namespace, key);

CREATE TABLE translations (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id         UUID NOT NULL,
    translation_key_id UUID NOT NULL,
    locale_code        TEXT NOT NULL,
    value              JSONB NOT NULL
        CHECK (jsonb_typeof(value) IN ('string', 'number', 'boolean', 'array', 'null')),
    version            INT NOT NULL DEFAULT 1,
    updated_by         UUID REFERENCES users(id) ON DELETE SET NULL,
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (translation_key_id, locale_code),
    FOREIGN KEY (translation_key_id, project_id)
        REFERENCES translation_keys(id, project_id) ON DELETE CASCADE,
    FOREIGN KEY (project_id, locale_code)
        REFERENCES project_locales(project_id, code) ON DELETE CASCADE
);
CREATE INDEX idx_translations_project_locale ON translations(project_id, locale_code);
CREATE INDEX idx_translations_key_id ON translations(translation_key_id);

-- ============================================================================
-- Immutable Releases & Snapshots
-- ============================================================================
CREATE TABLE releases (
    id                    UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id            UUID NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    version               INT NOT NULL CHECK (version >= 1),
    description           TEXT NOT NULL DEFAULT '',
    changelog             TEXT NOT NULL DEFAULT '',
    published_by          UUID REFERENCES users(id) ON DELETE SET NULL,
    published_by_name     TEXT NOT NULL,
    restored_from_version INT,
    locales               TEXT[] NOT NULL,
    total_keys_count      INT NOT NULL DEFAULT 0,
    changed_keys_count    INT NOT NULL DEFAULT 0,
    added_keys_count      INT NOT NULL DEFAULT 0,
    modified_keys_count   INT NOT NULL DEFAULT 0,
    removed_keys_count    INT NOT NULL DEFAULT 0,
    metadata_hash         CHAR(64) NOT NULL,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT now(),
    published_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (project_id, version)
);
CREATE INDEX idx_releases_project_version_desc ON releases(project_id, version DESC);

CREATE TABLE release_translations (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    release_id   UUID NOT NULL REFERENCES releases(id) ON DELETE CASCADE,
    locale_code  TEXT NOT NULL,
    json_content TEXT NOT NULL,
    content_hash CHAR(64) NOT NULL,
    content_size INT NOT NULL,
    key_count    INT NOT NULL DEFAULT 0,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (release_id, locale_code)
);

-- Enforce immutability of published releases at the PostgreSQL engine level
CREATE OR REPLACE FUNCTION prevent_release_mutation() RETURNS trigger AS $$
BEGIN
    RAISE EXCEPTION 'Published releases and release snapshots are immutable'
        USING ERRCODE = 'restrict_violation';
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_releases_immutable
    BEFORE UPDATE ON releases
    FOR EACH ROW EXECUTE FUNCTION prevent_release_mutation();

CREATE TRIGGER trg_release_translations_immutable
    BEFORE UPDATE ON release_translations
    FOR EACH ROW EXECUTE FUNCTION prevent_release_mutation();

-- ============================================================================
-- Project-Scoped Read-Only Delivery API Keys
-- ============================================================================
CREATE TABLE project_api_keys (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id   UUID NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    name         TEXT NOT NULL,
    key_prefix   TEXT NOT NULL,
    key_hash     CHAR(64) NOT NULL UNIQUE,
    created_by   UUID REFERENCES users(id) ON DELETE SET NULL,
    last_used_at TIMESTAMPTZ,
    expires_at   TIMESTAMPTZ,
    revoked_at   TIMESTAMPTZ,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_project_api_keys_project ON project_api_keys(project_id);

-- ============================================================================
-- Audit Logs
-- ============================================================================
CREATE TABLE audit_logs (
    id            BIGSERIAL PRIMARY KEY,
    project_id    UUID REFERENCES projects(id) ON DELETE SET NULL,
    actor_type    TEXT NOT NULL CHECK (actor_type IN ('user', 'system')),
    actor_id      UUID,
    actor_label   TEXT NOT NULL,
    action        TEXT NOT NULL,
    resource_type TEXT NOT NULL,
    resource_id   TEXT NOT NULL DEFAULT '',
    metadata      JSONB NOT NULL DEFAULT '{}'::jsonb,
    ip_address    TEXT NOT NULL DEFAULT '',
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_audit_logs_project_created ON audit_logs(project_id, created_at DESC);
CREATE INDEX idx_audit_logs_created ON audit_logs(created_at DESC);
