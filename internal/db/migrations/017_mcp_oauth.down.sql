DELETE FROM mcp_tokens WHERE id IN (SELECT token_id FROM mcp_oauth_grants);
DROP TABLE mcp_oauth_refresh_tokens, mcp_oauth_grants;
ALTER TABLE mcp_tokens ALTER COLUMN token_hash SET NOT NULL;
