ALTER TABLE oauth_clients
DROP CONSTRAINT check_redirect_uris,
ADD CONSTRAINT check_redirect_uris CHECK (
    (client_types = 'oauth' AND cardinality(redirect_uris) > 0) OR
    (client_types = 'introspection' AND cardinality(redirect_uris) = 0)
);
