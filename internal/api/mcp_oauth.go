package api

import (
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"mime"
	"net/http"
	"net/url"
	"strings"

	"github.com/jackc/pgx/v5"
	"shipyard/internal/db"
)

const (
	mcpResourceMetadata     = "/.well-known/oauth-protected-resource/mcp"
	mcpResourceMetadataRoot = "/.well-known/oauth-protected-resource"
	mcpOAuthAuthority       = "/.well-known/oauth-authorization-server"
	mcpOAuthAuthorize       = "/mcp/oauth/authorize"
	mcpOAuthToken           = "/mcp/oauth/token"
	mcpOAuthScope           = "mcp"
	// Match ChatGPT's published client metadata and RFC 9207 stable callback.
	mcpOAuthClient   = "https://chatgpt.com/oauth/client.json"
	mcpOAuthCallback = "https://chatgpt.com/connector_platform_oauth_redirect"
)

func (a *API) mcpOAuthIssuer(r *http.Request) string {
	issuer, err := url.Parse(a.canonicalOrigin(r.Context()))
	if err != nil || issuer.Scheme != "https" || issuer.Host != r.Host || issuer.User != nil ||
		(issuer.Path != "" && issuer.Path != "/") || issuer.RawQuery != "" || issuer.Fragment != "" {
		return ""
	}
	return "https://" + issuer.Host
}

func (a *API) requireMCPOAuthHTTPS(w http.ResponseWriter, r *http.Request) string {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	issuer := a.mcpOAuthIssuer(r)
	if issuer == "" || !a.mcpRequestHTTPS(r) {
		fail(w, http.StatusForbidden, "Use the Shipyard dashboard HTTPS URL")
		return ""
	}
	return issuer
}

func (a *API) mcpOAuthResource(w http.ResponseWriter, r *http.Request) {
	issuer := a.requireMCPOAuthHTTPS(w, r)
	if issuer == "" {
		return
	}
	respond(w, http.StatusOK, map[string]any{
		"resource": issuer + "/mcp", "resource_name": "Shipyard",
		"authorization_servers":    []string{issuer},
		"scopes_supported":         []string{mcpOAuthScope},
		"bearer_methods_supported": []string{"header"},
	})
}

func (a *API) mcpOAuthMetadata(w http.ResponseWriter, r *http.Request) {
	issuer := a.requireMCPOAuthHTTPS(w, r)
	if issuer == "" {
		return
	}
	respond(w, http.StatusOK, map[string]any{
		"issuer": issuer, "authorization_endpoint": issuer + mcpOAuthAuthorize, "token_endpoint": issuer + mcpOAuthToken,
		"authorization_response_iss_parameter_supported": true,
		"client_id_metadata_document_supported":          true,
		"response_types_supported":                       []string{"code"},
		"grant_types_supported":                          []string{"authorization_code", "refresh_token"},
		"token_endpoint_auth_methods_supported":          []string{"none"},
		"code_challenge_methods_supported":               []string{"S256"},
		"scopes_supported":                               []string{mcpOAuthScope},
	})
}

func mcpOAuthError(w http.ResponseWriter, status int, code string) {
	respond(w, status, map[string]string{"error": code})
}

func mcpOAuthUnique(params url.Values) bool {
	for _, values := range params {
		if len(values) != 1 {
			return false
		}
	}
	return true
}

func mcpOAuthPKCE(value string, min, max int) bool {
	return len(value) >= min && len(value) <= max &&
		strings.IndexFunc(value, func(r rune) bool {
			return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("-._~", r))
		}) == -1
}

func mcpOAuthValidClient(params url.Values) bool {
	return len(params["client_id"]) == 1 && params.Get("client_id") == mcpOAuthClient &&
		len(params["redirect_uri"]) == 1 && params.Get("redirect_uri") == mcpOAuthCallback
}

func mcpOAuthAuthorizationRequest(params url.Values, issuer string) (db.MCPOAuthRequest, string) {
	if !mcpOAuthUnique(params) || !mcpOAuthValidClient(params) {
		return db.MCPOAuthRequest{}, "invalid_request"
	}
	if params.Get("response_type") != "code" {
		return db.MCPOAuthRequest{}, "unsupported_response_type"
	}
	if scope := params.Get("scope"); scope != "" && scope != mcpOAuthScope {
		return db.MCPOAuthRequest{}, "invalid_scope"
	}
	resource := issuer + "/mcp"
	if params.Get("resource") != resource {
		return db.MCPOAuthRequest{}, "invalid_target"
	}
	challenge := params.Get("code_challenge")
	digest, err := base64.RawURLEncoding.Strict().DecodeString(challenge)
	if err != nil || len(challenge) != 43 || len(digest) != sha256.Size || params.Get("code_challenge_method") != "S256" ||
		params.Get("state") == "" || len(params.Get("state")) > 1024 || params.Get("response_mode") != "" && params.Get("response_mode") != "query" {
		return db.MCPOAuthRequest{}, "invalid_request"
	}
	return db.MCPOAuthRequest{Resource: resource, ClientID: mcpOAuthClient, RedirectURI: mcpOAuthCallback, PKCEChallenge: challenge}, ""
}

func mcpOAuthReturn(issuer, state, code, failure string) string {
	params := url.Values{"iss": {issuer}, "state": {state}}
	if failure == "" {
		params.Set("code", code)
	} else {
		params.Set("error", failure)
	}
	return mcpOAuthCallback + "?" + params.Encode()
}

func (a *API) mcpOAuthStart(w http.ResponseWriter, r *http.Request) {
	issuer := a.requireMCPOAuthHTTPS(w, r)
	if issuer == "" {
		return
	}
	params, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil || len(r.URL.RawQuery) > 8192 || !mcpOAuthValidClient(params) {
		mcpOAuthError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	if _, failure := mcpOAuthAuthorizationRequest(params, issuer); failure != "" {
		http.Redirect(w, r, mcpOAuthReturn(issuer, params.Get("state"), "", failure), http.StatusSeeOther)
		return
	}
	consent := url.Values{}
	for _, key := range []string{"client_id", "redirect_uri", "response_type", "resource", "scope", "state", "code_challenge", "code_challenge_method"} {
		consent.Set(key, params.Get(key))
	}
	location := "/settings?" + url.Values{"tab": {"mcp"}, "mcpOAuth": {consent.Encode()}}.Encode()
	http.Redirect(w, r, location, http.StatusSeeOther)
}

func (a *API) mcpOAuthConsent(w http.ResponseWriter, r *http.Request) {
	issuer := a.requireMCPOAuthHTTPS(w, r)
	if issuer == "" {
		return
	}
	var input struct {
		Request            string                   `json:"request"`
		Approve            bool                     `json:"approve"`
		ProjectIDs         []string                 `json:"projectIds"`
		ProjectPermissions db.MCPProjectPermissions `json:"projectPermissions"`
	}
	if !decode(w, r, &input) {
		return
	}
	params, err := url.ParseQuery(input.Request)
	if err != nil || len(input.Request) > 8192 {
		fail(w, http.StatusBadRequest, "Invalid ChatGPT authorization request")
		return
	}
	request, failure := mcpOAuthAuthorizationRequest(params, issuer)
	if failure != "" {
		fail(w, http.StatusBadRequest, "Invalid ChatGPT authorization request")
		return
	}
	code := ""
	if !input.Approve {
		failure = "access_denied"
	} else {
		if !validateMCPProjects(w, input.ProjectIDs) || !validateMCPPermissions(w, input.ProjectIDs, input.ProjectPermissions) {
			return
		}
		code, err = a.Store.AuthorizeMCPOAuth(r.Context(), user(r).ID, input.ProjectIDs, input.ProjectPermissions, request)
		if err != nil {
			a.mcpTokenError(w, err)
			return
		}
	}
	respond(w, http.StatusOK, map[string]string{"redirectUrl": mcpOAuthReturn(issuer, params.Get("state"), code, failure)})
}

func (a *API) mcpOAuthExchange(w http.ResponseWriter, r *http.Request) {
	issuer := a.requireMCPOAuthHTTPS(w, r)
	if issuer == "" {
		return
	}
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	r.Body = http.MaxBytesReader(w, r.Body, 8192)
	if err != nil || mediaType != "application/x-www-form-urlencoded" || r.ParseForm() != nil || !mcpOAuthUnique(r.PostForm) {
		mcpOAuthError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	params := r.PostForm
	if params.Get("client_id") != mcpOAuthClient || params.Has("client_secret") || params.Has("client_assertion") || r.Header.Get("Authorization") != "" {
		mcpOAuthError(w, http.StatusBadRequest, "invalid_client")
		return
	}
	request := db.MCPOAuthRequest{Resource: issuer + "/mcp", ClientID: mcpOAuthClient}
	grant := params.Get("grant_type")
	refreshing := grant == "refresh_token"
	if resource := params.Get("resource"); resource != request.Resource && !(refreshing && resource == "") {
		mcpOAuthError(w, http.StatusBadRequest, "invalid_target")
		return
	}
	var secret string
	switch grant {
	case "authorization_code":
		verifier := params.Get("code_verifier")
		if params.Get("redirect_uri") != mcpOAuthCallback || !mcpOAuthPKCE(verifier, 43, 128) {
			mcpOAuthError(w, http.StatusBadRequest, "invalid_grant")
			return
		}
		digest := sha256.Sum256([]byte(verifier))
		request.PKCEChallenge = base64.RawURLEncoding.EncodeToString(digest[:])
		request.RedirectURI = mcpOAuthCallback
		secret = params.Get("code")
	case "refresh_token":
		if scope := params.Get("scope"); scope != "" && scope != mcpOAuthScope {
			mcpOAuthError(w, http.StatusBadRequest, "invalid_scope")
			return
		}
		secret = params.Get("refresh_token")
	default:
		mcpOAuthError(w, http.StatusBadRequest, "unsupported_grant_type")
		return
	}
	if !mcpOAuthPKCE(secret, 43, 43) {
		mcpOAuthError(w, http.StatusBadRequest, "invalid_grant")
		return
	}
	tokens, err := a.Store.ExchangeMCPOAuth(r.Context(), request, secret, refreshing)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		mcpOAuthError(w, http.StatusBadRequest, "invalid_grant")
	case err != nil:
		a.Logger.Error("MCP OAuth exchange failed", "error", err)
		mcpOAuthError(w, http.StatusServiceUnavailable, "temporarily_unavailable")
	default:
		w.Header().Set("Pragma", "no-cache")
		respond(w, http.StatusOK, struct {
			db.MCPOAuthTokens
			TokenType string `json:"token_type"`
			Scope     string `json:"scope"`
		}{tokens, "Bearer", mcpOAuthScope})
	}
}
