CREATE TABLE
    oauth_clients (
        id UUID PRIMARY KEY DEFAULT gen_random_uuid (),
        name TEXT NOT NULL,
        secret_hash TEXT,
        redirect_uris TEXT[] NOT NULL DEFAULT '{}',
        scopes TEXT[] NOT NULL DEFAULT '{}',
        grant_types TEXT[] NOT NULL DEFAULT '{}',
        response_types TEXT[] NOT NULL DEFAULT '{}',
        is_public BOOLEAN NOT NULL DEFAULT FALSE,
        created_at TIMESTAMPTZ NOT NULL DEFAULT NOW (),

        CONSTRAINT check_client_secret CHECK (
            (is_public = TRUE AND secret_hash IS NULL) OR
            (is_public = FALSE AND secret_hash IS NOT NULL)
        ),

        CONSTRAINT check_client_name CHECK (
            TRIM(name) <> ''
        ),

        CONSTRAINT check_redirect_uris CHECK (
            cardinality(redirect_uris) > 0
        )
    );