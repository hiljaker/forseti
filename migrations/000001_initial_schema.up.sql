CREATE EXTENSION IF NOT EXISTS citext;

CREATE TABLE organizations (
    id UUID PRIMARY KEY,
    name TEXT NOT NULL,
    slug TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'active',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT organizations_slug_key UNIQUE (slug),
    CONSTRAINT organizations_name_check CHECK (length(btrim(name)) > 0),
    CONSTRAINT organizations_slug_check CHECK (length(btrim(slug)) > 0),
    CONSTRAINT organizations_status_check CHECK (status IN ('active', 'suspended'))
);

CREATE TABLE users (
    id UUID PRIMARY KEY,
    organization_id UUID NOT NULL REFERENCES organizations (id),
    email CITEXT NOT NULL,
    password_hash TEXT NOT NULL,
    name TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'active',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT users_organization_email_key UNIQUE (organization_id, email),
    CONSTRAINT users_status_check CHECK (status IN ('active', 'disabled'))
);

CREATE INDEX users_organization_id_idx ON users (organization_id);

CREATE TABLE roles (
    id UUID PRIMARY KEY,
    name TEXT NOT NULL,
    CONSTRAINT roles_name_key UNIQUE (name),
    CONSTRAINT roles_name_check CHECK (name IN ('analyst', 'supervisor', 'admin'))
);

CREATE TABLE user_roles (
    user_id UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    role_id UUID NOT NULL REFERENCES roles (id) ON DELETE CASCADE,
    PRIMARY KEY (user_id, role_id)
);

INSERT INTO roles (id, name)
VALUES
    (gen_random_uuid(), 'analyst'),
    (gen_random_uuid(), 'supervisor'),
    (gen_random_uuid(), 'admin')
ON CONFLICT (name) DO NOTHING;

CREATE TABLE provider_accounts (
    id UUID PRIMARY KEY,
    organization_id UUID NOT NULL REFERENCES organizations (id),
    provider_code TEXT NOT NULL,
    name TEXT NOT NULL,
    external_account_ref TEXT NOT NULL,
    config JSONB NOT NULL DEFAULT '{}'::jsonb,
    status TEXT NOT NULL DEFAULT 'active',
    CONSTRAINT provider_accounts_ref_key UNIQUE (organization_id, provider_code, external_account_ref),
    CONSTRAINT provider_accounts_code_check CHECK (length(btrim(provider_code)) > 0),
    CONSTRAINT provider_accounts_external_ref_check CHECK (length(btrim(external_account_ref)) > 0),
    CONSTRAINT provider_accounts_status_check CHECK (status IN ('active', 'inactive'))
);

CREATE INDEX provider_accounts_organization_id_idx ON provider_accounts (organization_id);

CREATE TABLE bank_accounts (
    id UUID PRIMARY KEY,
    organization_id UUID NOT NULL REFERENCES organizations (id),
    bank_name TEXT NOT NULL,
    account_number_masked TEXT NOT NULL,
    currency CHAR(3) NOT NULL,
    status TEXT NOT NULL DEFAULT 'active',
    CONSTRAINT bank_accounts_currency_check CHECK (char_length(currency) = 3),
    CONSTRAINT bank_accounts_status_check CHECK (status IN ('active', 'inactive'))
);

CREATE INDEX bank_accounts_organization_id_idx ON bank_accounts (organization_id);
