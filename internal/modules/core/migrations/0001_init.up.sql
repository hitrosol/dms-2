CREATE EXTENSION IF NOT EXISTS citext;

-- Identity
CREATE TABLE core_persons (
    id          BIGSERIAL PRIMARY KEY,
    full_name   VARCHAR(255) NOT NULL,
    email       CITEXT NOT NULL UNIQUE,
    phone       VARCHAR(50),
    avatar_url  TEXT,
    lang        VARCHAR(10) NOT NULL DEFAULT 'id',
    timezone    VARCHAR(50) NOT NULL DEFAULT 'Asia/Jakarta',
    active      BOOLEAN NOT NULL DEFAULT TRUE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_core_persons_active ON core_persons(active);

CREATE TABLE core_users (
    id                   BIGSERIAL PRIMARY KEY,
    person_id            BIGINT NOT NULL UNIQUE REFERENCES core_persons(id) ON DELETE RESTRICT,
    username             VARCHAR(64) NOT NULL UNIQUE,
    password_hash        VARCHAR(255) NOT NULL,
    active               BOOLEAN NOT NULL DEFAULT TRUE,
    must_change_password BOOLEAN NOT NULL DEFAULT FALSE,
    last_login_at        TIMESTAMPTZ,
    failed_attempts      INT NOT NULL DEFAULT 0,
    locked_until         TIMESTAMPTZ,
    created_at           TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at           TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_core_users_active ON core_users(active);

-- Sessions
CREATE TABLE core_sessions (
    id            BYTEA PRIMARY KEY,
    user_id       BIGINT NOT NULL REFERENCES core_users(id) ON DELETE CASCADE,
    user_agent    TEXT,
    ip_address    INET,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    last_seen_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    expires_at    TIMESTAMPTZ NOT NULL,
    revoked_at    TIMESTAMPTZ
);
CREATE INDEX idx_core_sessions_user ON core_sessions(user_id);
CREATE INDEX idx_core_sessions_active ON core_sessions(expires_at) WHERE revoked_at IS NULL;

-- RBAC
CREATE TABLE core_groups (
    id          BIGSERIAL PRIMARY KEY,
    code        VARCHAR(100) NOT NULL UNIQUE,
    name        VARCHAR(255) NOT NULL,
    description TEXT,
    is_system   BOOLEAN NOT NULL DEFAULT FALSE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE core_user_groups (
    user_id    BIGINT NOT NULL REFERENCES core_users(id) ON DELETE CASCADE,
    group_id   BIGINT NOT NULL REFERENCES core_groups(id) ON DELETE CASCADE,
    granted_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    granted_by BIGINT REFERENCES core_users(id) ON DELETE SET NULL,
    PRIMARY KEY (user_id, group_id)
);
CREATE INDEX idx_core_user_groups_group ON core_user_groups(group_id);

CREATE TABLE core_group_implications (
    group_id          BIGINT NOT NULL REFERENCES core_groups(id) ON DELETE CASCADE,
    implied_group_id  BIGINT NOT NULL REFERENCES core_groups(id) ON DELETE CASCADE,
    PRIMARY KEY (group_id, implied_group_id),
    CHECK (group_id <> implied_group_id)
);
CREATE INDEX idx_core_group_implications_implied
    ON core_group_implications(implied_group_id);

CREATE TABLE core_permissions (
    code        VARCHAR(200) PRIMARY KEY,
    module      VARCHAR(50) NOT NULL,
    resource    VARCHAR(100) NOT NULL,
    action      VARCHAR(100) NOT NULL,
    description TEXT,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_core_permissions_module ON core_permissions(module);

CREATE TABLE core_group_permissions (
    group_id        BIGINT NOT NULL REFERENCES core_groups(id) ON DELETE CASCADE,
    permission_code VARCHAR(200) NOT NULL REFERENCES core_permissions(code) ON DELETE CASCADE,
    granted_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (group_id, permission_code)
);
CREATE INDEX idx_core_group_permissions_perm
    ON core_group_permissions(permission_code);

-- Menus
CREATE TABLE core_menus (
    id         BIGSERIAL PRIMARY KEY,
    module     VARCHAR(50) NOT NULL REFERENCES core_modules(name) ON DELETE CASCADE,
    code       VARCHAR(200) NOT NULL,
    parent_id  BIGINT REFERENCES core_menus(id) ON DELETE CASCADE,
    label      VARCHAR(255) NOT NULL,
    icon       VARCHAR(100),
    route      VARCHAR(500),
    sequence   INT NOT NULL DEFAULT 100,
    is_app     BOOLEAN NOT NULL DEFAULT FALSE,
    active     BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (module, code)
);
CREATE INDEX idx_core_menus_parent ON core_menus(parent_id, sequence);

CREATE TABLE core_menu_groups (
    menu_id  BIGINT NOT NULL REFERENCES core_menus(id) ON DELETE CASCADE,
    group_id BIGINT NOT NULL REFERENCES core_groups(id) ON DELETE CASCADE,
    PRIMARY KEY (menu_id, group_id)
);

CREATE TABLE core_menu_permissions (
    menu_id         BIGINT NOT NULL REFERENCES core_menus(id) ON DELETE CASCADE,
    permission_code VARCHAR(200) NOT NULL REFERENCES core_permissions(code) ON DELETE CASCADE,
    PRIMARY KEY (menu_id, permission_code)
);

-- Settings
CREATE TABLE core_settings (
    key         VARCHAR(200) PRIMARY KEY,
    module      VARCHAR(50) NOT NULL,
    value       TEXT NOT NULL,
    value_type  VARCHAR(20) NOT NULL DEFAULT 'string',
    description TEXT,
    is_public   BOOLEAN NOT NULL DEFAULT FALSE,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_by  BIGINT REFERENCES core_users(id) ON DELETE SET NULL,
    CHECK (value_type IN ('string','int','bool','json'))
);
CREATE INDEX idx_core_settings_module ON core_settings(module);

-- Audit log (partitioned by month)
CREATE TABLE core_audit_log (
    id            BIGSERIAL,
    occurred_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    user_id       BIGINT REFERENCES core_users(id) ON DELETE SET NULL,
    module        VARCHAR(50) NOT NULL,
    action        VARCHAR(100) NOT NULL,
    resource_type VARCHAR(100),
    resource_id   VARCHAR(100),
    ip_address    INET,
    user_agent    TEXT,
    metadata      JSONB,
    success       BOOLEAN NOT NULL DEFAULT TRUE,
    error_message TEXT,
    PRIMARY KEY (id, occurred_at)
) PARTITION BY RANGE (occurred_at);

CREATE INDEX idx_core_audit_user_time
    ON core_audit_log(user_id, occurred_at DESC);
CREATE INDEX idx_core_audit_module_action
    ON core_audit_log(module, action, occurred_at DESC);
CREATE INDEX idx_core_audit_resource
    ON core_audit_log(resource_type, resource_id);
