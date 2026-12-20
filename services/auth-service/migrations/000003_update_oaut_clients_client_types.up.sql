ALTER TABLE oauth_clients
ADD COLUMN client_types TEXT NOT NULL DEFAULT 'oauth',
ADD CONSTRAINT chk_client_types
    CHECK (client_types IN ('oauth', 'introspection'));
