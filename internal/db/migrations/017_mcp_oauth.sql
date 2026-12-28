ALTER TABLE mcp_tokens ALTER COLUMN token_hash DROP NOT NULL;

CREATE TABLE mcp_oauth_grants (
 token_id text PRIMARY KEY REFERENCES mcp_tokens(id) ON DELETE CASCADE,
 resource text NOT NULL,
 client_id text NOT NULL,
 redirect_uri text NOT NULL,
 code_hash text UNIQUE,
 code_challenge text NOT NULL,
 code_expires_at timestamptz NOT NULL,
 access_expires_at timestamptz
);

CREATE TABLE mcp_oauth_refresh_tokens (
 token_hash text PRIMARY KEY,
 token_id text NOT NULL REFERENCES mcp_oauth_grants(token_id) ON DELETE CASCADE,
 used_at timestamptz
);
CREATE INDEX mcp_oauth_refresh_tokens_grant ON mcp_oauth_refresh_tokens(token_id);
