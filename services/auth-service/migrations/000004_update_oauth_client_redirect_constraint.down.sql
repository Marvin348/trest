ALTER TABLE oauth_clients
DROP CONSTRAINT check_redirect_uris,
ADD CONSTRAINT check_redirect_uris CHECK (cardinality(redirect_uris) > 0);
