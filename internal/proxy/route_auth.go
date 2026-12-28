package proxy

import (
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"shipyard/internal/model"
)

var proxyPasswordHash = regexp.MustCompile(`^\$2[ab]\$[0-9]{2}\$[./A-Za-z0-9]{53}$`)

func renderAuthUserlists(cfg *strings.Builder, bindings []Binding) error {
	seen := map[string]bool{}
	for _, binding := range bindings {
		if binding.Unavailable || len(binding.Targets) == 0 {
			continue
		}
		for _, rule := range binding.Route.AuthRules {
			users := binding.AuthProfiles[rule.ProfileID]
			if seen[rule.ProfileID] || len(users) == 0 {
				continue
			}
			seen[rule.ProfileID] = true
			fmt.Fprintf(cfg, "userlist auth_%s\n", rule.ProfileID)
			for _, username := range slices.Sorted(maps.Keys(users)) {
				hash := users[username]
				if !model.AuthUsername.MatchString(username) || !proxyPasswordHash.MatchString(hash) {
					return errors.New("invalid stored Basic Auth credentials")
				}
				fmt.Fprintf(cfg, "  user %s password '%s'\n", username, hash)
			}
			cfg.WriteByte('\n')
		}
	}
	return nil
}

func renderAuthActions(cfg *strings.Builder, b Binding) error {
	if len(b.Route.AuthRules) == 0 {
		return nil
	}
	const path = "var(txn.shipyard_auth_path)"
	const alias = "var(txn.shipyard_auth_alias)"
	// Match the decoded path. Reject forms that different upstream routers may
	// interpret as different path segments rather than falling through to public content.
	cfg.WriteString(`  http-request set-var(txn.shipyard_auth_path) path,url_dec
  acl auth_safe_path var(txn.shipyard_auth_path) -m reg -- '\A/[A-Za-z0-9/._~!$&\x27()*+,=:@-]{0,4095}\z'
  acl auth_ambiguous_path var(txn.shipyard_auth_path) -m reg -- '//|(^|/)\.{1,2}(/|$)'
  acl auth_ambiguous_path path -m reg -i -- '%(2f|00)'
  http-request deny deny_status 400 if !auth_safe_path || auth_ambiguous_path
  acl auth_trailing_slash var(txn.shipyard_auth_path) -m end -- /
  http-request set-var(txn.shipyard_auth_alias) var(txn.shipyard_auth_path),regsub(/$,,) if auth_trailing_slash !{ var(txn.shipyard_auth_path) -m str / }
  http-request set-var(txn.shipyard_auth_alias) var(txn.shipyard_auth_path),regsub($,/,) unless auth_trailing_slash
`)
	for i, rule := range b.Route.AuthRules {
		acl := fmt.Sprintf("auth_path_%d", i)
		if rule.Match == "regex" {
			pattern, err := rule.PathRegex()
			if err != nil {
				return err
			}
			fmt.Fprintf(cfg, "  acl %s %s -m reg -i -- '%s'\n", acl, path, pattern)
			fmt.Fprintf(cfg, "  acl %s %s -m reg -i -- '%s'\n", acl, alias, pattern)
		} else {
			if rule.Match == "exact" || rule.Path != "/" {
				fmt.Fprintf(cfg, "  acl %s %s -m str -i -- %s\n", acl, path, rule.Path)
			}
			if rule.Match == "exact" {
				fmt.Fprintf(cfg, "  acl %s %s -m str -i -- %s\n", acl, alias, rule.Path)
			}
			if rule.Match == "subtree" {
				fmt.Fprintf(cfg, "  acl %s %s -m beg -i -- %s/\n", acl, path, strings.TrimSuffix(rule.Path, "/"))
			}
		}
		fmt.Fprintf(cfg, "  http-request set-var(txn.shipyard_auth_rule) int(%d) if %s !{ var(txn.shipyard_auth_rule) -m found }\n", i, acl)
		condition := fmt.Sprintf("{ var(txn.shipyard_auth_rule) -m int eq %d }", i)
		if len(b.AuthProfiles[rule.ProfileID]) == 0 {
			fmt.Fprintf(cfg, "  http-request deny deny_status 503 if %s\n", condition)
		} else {
			fmt.Fprintf(cfg, "  http-request auth realm auth_%s if %s !{ http_auth(auth_%s) }\n", rule.ProfileID, condition, rule.ProfileID)
		}
	}
	cfg.WriteString("  http-request del-header Authorization if { var(txn.shipyard_auth_rule) -m found }\n")
	return nil
}
