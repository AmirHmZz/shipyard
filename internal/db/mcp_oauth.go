package db

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"shipyard/internal/secure"
)

type MCPOAuthRequest struct {
	Resource      string
	ClientID      string
	RedirectURI   string
	PKCEChallenge string
}

type MCPOAuthTokens struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int    `json:"expires_in"`
}

const MCPOAuthAccessPrefix = "syd_oauth_"

func MCPOAuthAccessHash(resource, accessToken string) string {
	return secure.Hash(resource + "\x00" + accessToken)
}

func (s *Store) AuthorizeMCPOAuth(ctx context.Context, owner string, projects []string, permissions MCPProjectPermissions, request MCPOAuthRequest) (string, error) {
	if permissions == nil {
		permissions = MCPProjectPermissions{}
	}
	code := secure.Token()
	token := MCPToken{ID: uuid.NewString(), Name: "ChatGPT", OwnerID: &owner, ProjectIDs: projects, ProjectPermissions: permissions}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer tx.Rollback(ctx)
	if err := insertMCPToken(ctx, tx, &token, nil, 30); err != nil {
		return "", err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO mcp_oauth_grants(token_id,resource,client_id,redirect_uri,code_hash,code_challenge,code_expires_at)
		VALUES($1,$2,$3,$4,$5,$6,now()+interval '5 minutes')`,
		token.ID, request.Resource, request.ClientID, request.RedirectURI, secure.Hash(code), request.PKCEChallenge); err != nil {
		return "", err
	}
	if err := auditMCPTokenProjects(ctx, tx, owner, "mcp.oauth_authorized", token.ID, projects, permissions); err != nil {
		return "", err
	}
	if err := tx.Commit(ctx); err != nil {
		return "", err
	}
	return code, nil
}

// ExchangeMCPOAuth consumes an authorization code or rotates a refresh token.
// The parent lock serializes exchange, refresh, scope edits, and revocation.
func (s *Store) ExchangeMCPOAuth(ctx context.Context, request MCPOAuthRequest, secret string, refreshing bool) (MCPOAuthTokens, error) {
	var tokens MCPOAuthTokens
	hash := secure.Hash(secret)
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return tokens, err
	}
	defer tx.Rollback(ctx)
	var id string
	var expires time.Time
	err = tx.QueryRow(ctx, `SELECT token.id, token.expires_at FROM mcp_tokens token
		JOIN users u ON u.id=token.owner_id
		WHERE token.id=CASE WHEN $2 THEN (SELECT token_id FROM mcp_oauth_refresh_tokens WHERE token_hash=$1)
			ELSE (SELECT token_id FROM mcp_oauth_grants WHERE code_hash=$1) END
		AND NOT u.disabled AND token.revoked_at IS NULL AND token.expires_at>clock_timestamp()
		AND EXISTS (SELECT 1 FROM mcp_token_projects scope JOIN resources p ON p.id=scope.project_id
			WHERE scope.token_id=token.id AND `+mcpReadableProject+`)
		FOR UPDATE OF token`, hash, refreshing).Scan(&id, &expires)
	if err != nil {
		return tokens, err
	}
	err = tx.QueryRow(ctx, `SELECT token_id FROM mcp_oauth_grants
		WHERE token_id=$1 AND client_id=$2 AND resource=$3 AND ($4 OR
			(code_hash=$5 AND code_expires_at>clock_timestamp() AND redirect_uri=$6 AND code_challenge=$7))`,
		id, request.ClientID, request.Resource, refreshing, hash, request.RedirectURI, request.PKCEChallenge).Scan(&id)
	if err != nil {
		return tokens, err
	}
	if refreshing {
		used, err := tx.Exec(ctx, `UPDATE mcp_oauth_refresh_tokens SET used_at=now()
			WHERE token_id=$1 AND token_hash=$2 AND used_at IS NULL`, id, hash)
		if err != nil {
			return tokens, err
		}
		if used.RowsAffected() == 0 {
			if _, err := tx.Exec(ctx, `UPDATE mcp_tokens SET revoked_at=now() WHERE id=$1`, id); err != nil {
				return tokens, err
			}
			if _, err := tx.Exec(ctx, `INSERT INTO audit(user_id,action,resource_id)
				SELECT owner_id,'mcp.oauth_refresh_reused',id FROM mcp_tokens WHERE id=$1`, id); err != nil {
				return tokens, err
			}
			if err := tx.Commit(ctx); err != nil {
				return tokens, err
			}
			return tokens, pgx.ErrNoRows
		}
	}
	tokens.AccessToken = MCPOAuthAccessPrefix + secure.Token()
	tokens.RefreshToken = secure.Token()
	if err := tx.QueryRow(ctx, `UPDATE mcp_oauth_grants SET code_hash=NULL,access_expires_at=LEAST($2::timestamptz,now()+interval '1 hour')
		WHERE token_id=$1 RETURNING GREATEST(0, floor(EXTRACT(epoch FROM access_expires_at-now())))::int`,
		id, expires).Scan(&tokens.ExpiresIn); err != nil {
		return MCPOAuthTokens{}, err
	}
	if _, err := tx.Exec(ctx, `UPDATE mcp_tokens SET token_hash=$2 WHERE id=$1`,
		id, MCPOAuthAccessHash(request.Resource, tokens.AccessToken)); err != nil {
		return MCPOAuthTokens{}, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO mcp_oauth_refresh_tokens(token_hash,token_id) VALUES($1,$2)`,
		secure.Hash(tokens.RefreshToken), id); err != nil {
		return MCPOAuthTokens{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return MCPOAuthTokens{}, err
	}
	return tokens, nil
}
