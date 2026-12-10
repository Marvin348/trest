CREATE TABLE
    users (
        id UUID PRIMARY KEY DEFAULT gen_random_uuid (),
        email TEXT UNIQUE NOT NULL,
        created_at TIMESTAMPTZ NOT NULL DEFAULT NOW (),

        CONSTRAINT chk_users_email_not_empty CHECK (length(trim(email)) > 0),
        CONSTRAINT chk_users_email_lowercase CHECK (email = lower(email))
    );

CREATE TABLE
    user_credentials (
        user_id UUID  PRIMARY KEY,
        password_hash TEXT NOT NULL,
        updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW (),

        CONSTRAINT fk_user_credentials_user_id 
            FOREIGN KEY (user_id) 
            REFERENCES users (id) 
            ON DELETE CASCADE,

        CONSTRAINT credentials_password_not_empty 
            CHECK (length (password_hash) > 0)
    );

CREATE TABLE
    user_identities (
        user_id UUID NOT NULL,
        provider TEXT NOT NULL,
        provider_user_id TEXT NOT NULL,
        created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

        CONSTRAINT pk_user_identities 
        PRIMARY KEY (provider, provider_user_id),

        CONSTRAINT fk_user_identities_user_id
            FOREIGN KEY (user_id)
            REFERENCES users (id)
            ON DELETE CASCADE,

        CONSTRAINT chk_user_identities_provider_not_empty CHECK (length(trim(provider)) > 0),
        CONSTRAINT chk_user_identities_provider_user_id_not_empty CHECK (length(trim(provider_user_id)) > 0)
    );

CREATE INDEX idx_user_identities_user_id
    ON user_identities (user_id);