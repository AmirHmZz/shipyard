package api

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/google/uuid"
	"shipyard/internal/db"
	"shipyard/internal/secure"
	"shipyard/internal/testcontract"
)

func TestMCPOAuthConnection(t *testing.T) {
	a, _ := testAPI(t)
	handler := a.Router()
	ctx := t.Context()
	owner, team, project, other, env, app, hiddenEnv, hiddenApp := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString(),
		uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := a.Store.Pool.Exec(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec("INSERT INTO users(id,email,name,password,admin) VALUES($1,'oauth@example.test','OAuth user','none',true)", owner)
	exec("INSERT INTO sessions(token,user_id,csrf,expires_at) VALUES($1,$2,'test-csrf',now()+interval '1 hour')", secure.Hash("oauth-cookie"), owner)
	exec(`INSERT INTO resources(id,kind,name,team_id,parent_id) VALUES
		($1,'team','Ops','',''),($2,'project','Shared',$1,$1),($3,'project','Private',$1,$1),
		($4,'environment','Production',$1,$2),($5,'application','Visible',$1,$4),
		($6,'environment','Production',$1,$3),($7,'application','Hidden',$1,$6)`, team, project, other, env, app, hiddenEnv, hiddenApp)
	legacy, legacySecret, err := a.Store.IssueMCPToken(ctx, owner, "Codex", []string{project}, 30)
	if err != nil {
		t.Fatal(err)
	}
	const settings = "/api/v1/settings/mcp-oauth/authorize"
	resource := a.Origin + "/mcp"
	send := func(method, target, contentType, body, bearer, csrf string, want int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequestWithContext(ctx, method, target, strings.NewReader(body))
		req.Header.Set("Accept", "application/json, text/event-stream")
		req.Header.Set("Content-Type", contentType)
		if bearer != "" {
			req.Header.Set("Authorization", "Bearer "+bearer)
		}
		if csrf != "" {
			req.AddCookie(&http.Cookie{Name: "shipyard_session", Value: "oauth-cookie"})
			req.Header.Set("X-CSRF-Token", csrf)
		}
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, req)
		if res.Code != want {
			t.Fatalf("%s %s: got %d want %d: %s", method, req.URL.Path, res.Code, want, res.Body)
		}
		if req.URL.Path == settings && want == 200 {
			testcontract.Response(t, req, res.Result(), res.Body.Bytes())
		}
		return res
	}
	const list = `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`
	anon := send("POST", resource, "application/json", list, "", "", 401)
	if !strings.Contains(anon.Header().Get("WWW-Authenticate"), a.Origin+mcpResourceMetadata) ||
		strings.Contains(anon.Body.String(), "list_applications") {
		t.Fatal("anonymous client did not receive an OAuth discovery challenge")
	}
	protected := send("GET", a.Origin+mcpResourceMetadata, "", "", "", "", 200)
	if !strings.Contains(protected.Body.String(), resource) {
		t.Fatal("protected resource metadata omits the canonical MCP URL")
	}
	metadata := send("GET", a.Origin+mcpOAuthAuthority, "", "", "", "", 200).Body.String()
	for _, field := range []string{"client_id_metadata_document_supported", "authorization_response_iss_parameter_supported", "S256", mcpOAuthToken} {
		if !strings.Contains(metadata, field) {
			t.Fatalf("authorization metadata missing %s", field)
		}
	}
	send("GET", "http://shipyard.test"+mcpResourceMetadata, "", "", "", "", 403)
	send("POST", resource, "application/json", list, legacySecret, "", 200)

	verifier := secure.Token()
	digest := sha256.Sum256([]byte(verifier))
	params := url.Values{
		"client_id": {mcpOAuthClient}, "redirect_uri": {mcpOAuthCallback}, "resource": {resource}, "response_type": {"code"},
		"state": {"original-state"}, "code_challenge": {base64.RawURLEncoding.EncodeToString(digest[:])},
		"code_challenge_method": {"S256"}, "scope": {mcpOAuthScope},
	}
	params.Set("redirect_uri", "https://example.test/invalid-callback")
	badStart := send("GET", a.Origin+mcpOAuthAuthorize+"?"+params.Encode(), "", "", "", "", 400)
	if badStart.Header().Get("Location") != "" {
		t.Fatal("unregistered callback received a redirect")
	}
	params.Set("redirect_uri", mcpOAuthCallback)
	start := send("GET", a.Origin+mcpOAuthAuthorize+"?"+params.Encode(), "", "", "", "", 303)
	location, err := start.Result().Location()
	if err != nil || location.Path != "/settings" || location.Query().Get("mcpOAuth") == "" {
		t.Fatalf("invalid consent location: %v, %v", location, err)
	}
	consent := func(approve bool, csrf string, want int) *url.URL {
		t.Helper()
		payload, err := json.Marshal(map[string]any{
			"request": location.Query().Get("mcpOAuth"), "approve": approve,
			"projectIds": []string{project}, "projectPermissions": db.MCPProjectPermissions{project: {db.MCPConfigure}},
		})
		if err != nil {
			t.Fatal(err)
		}
		res := send("POST", a.Origin+settings, "application/json", string(payload), "", csrf, want)
		if want != 200 {
			return nil
		}
		var data struct{ RedirectURL string }
		if err := json.Unmarshal(res.Body.Bytes(), &data); err != nil {
			t.Fatal(err)
		}
		callback, err := url.Parse(data.RedirectURL)
		if err != nil || callback.Scheme+"://"+callback.Host+callback.Path != mcpOAuthCallback ||
			callback.Query().Get("iss") != a.Origin || callback.Query().Get("state") != "original-state" {
			t.Fatalf("invalid callback: %v", err)
		}
		return callback
	}
	consent(true, "", 401)
	consent(true, "wrong-csrf", 403)
	if denied := consent(false, "test-csrf", 200).Query(); denied.Get("error") != "access_denied" || denied.Has("code") {
		t.Fatal("denied consent issued an authorization code")
	}
	code := consent(true, "test-csrf", 200).Query().Get("code")
	exchange := func(form url.Values, want int) db.MCPOAuthTokens {
		t.Helper()
		res := send("POST", a.Origin+mcpOAuthToken, "application/x-www-form-urlencoded", form.Encode(), "", "", want)
		var tokens db.MCPOAuthTokens
		if want == 200 {
			if err := json.Unmarshal(res.Body.Bytes(), &tokens); err != nil || tokens.AccessToken == "" || tokens.RefreshToken == "" ||
				tokens.ExpiresIn <= 0 || tokens.ExpiresIn > 3600 || res.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("invalid OAuth token response: %v", err)
			}
		}
		return tokens
	}
	form := url.Values{
		"client_id": {mcpOAuthClient}, "redirect_uri": {mcpOAuthCallback}, "resource": {resource}, "grant_type": {"authorization_code"},
		"code": {code}, "code_verifier": {secure.Token()},
	}
	exchange(form, 400)
	form.Set("code_verifier", verifier)
	form.Set("resource", "https://foreign.test/mcp")
	exchange(form, 400)
	form.Set("resource", resource)
	tokens := exchange(form, 200)
	exchange(form, 400)
	send("POST", resource, "application/json", list, tokens.AccessToken, "", 200)
	send("POST", "https://foreign.test/mcp", "application/json", list, tokens.AccessToken, "", 401)
	const listApps = `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"list_applications","arguments":{}}}`
	visible := send("POST", resource, "application/json", listApps, tokens.AccessToken, "", 200).Body.String()
	if !strings.Contains(visible, app) || strings.Contains(visible, hiddenApp) {
		t.Fatal("OAuth project selection did not restrict the tool response")
	}
	grants, err := a.Store.MCPTokens(ctx, owner)
	if err != nil || len(grants) != 2 || !grants[0].OAuth || grants[1].ID != legacy.ID || grants[1].OAuth {
		t.Fatalf("unexpected OAuth and manual token inventory: %v", err)
	}
	write := db.MCPWriteAccess{Hash: db.MCPOAuthAccessHash(resource, tokens.AccessToken), TargetID: app, Kind: "application", Permission: db.MCPConfigure}
	if _, err := db.MCPWritePrincipal(ctx, a.Store.Pool, write); err != nil {
		t.Fatalf("OAuth token lost its selected write grant: %v", err)
	}
	exec("UPDATE mcp_oauth_grants SET access_expires_at=now()-interval '1 second' WHERE token_id=$1", grants[0].ID)
	send("POST", resource, "application/json", list, tokens.AccessToken, "", 401)
	if _, err := db.MCPWritePrincipal(ctx, a.Store.Pool, write); err == nil {
		t.Fatal("write authorization accepted an expired OAuth access token")
	}
	refresh := url.Values{"client_id": {mcpOAuthClient}, "grant_type": {"refresh_token"}, "refresh_token": {tokens.RefreshToken}, "resource": {resource}}
	rotated := exchange(refresh, 200)
	send("POST", resource, "application/json", list, tokens.AccessToken, "", 401)
	send("POST", resource, "application/json", list, rotated.AccessToken, "", 200)
	exchange(refresh, 400)
	send("POST", resource, "application/json", list, rotated.AccessToken, "", 401)
	refresh.Set("refresh_token", rotated.RefreshToken)
	exchange(refresh, 400)

	form.Set("code", consent(true, "test-csrf", 200).Query().Get("code"))
	second := exchange(form, 200)
	secondID, err := a.Store.MCPTokenID(ctx, db.MCPOAuthAccessHash(resource, second.AccessToken))
	if err != nil {
		t.Fatal(err)
	}
	send("DELETE", a.Origin+"/api/v1/settings/mcp-tokens/"+secondID, "application/json", "", "", "test-csrf", 200)
	send("POST", resource, "application/json", list, second.AccessToken, "", 401)
	refresh.Set("refresh_token", second.RefreshToken)
	exchange(refresh, 400)
	send("POST", resource, "application/json", list, legacySecret, "", 200)
}
