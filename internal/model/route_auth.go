package model

import (
	"errors"
	"fmt"
	"regexp"
	"regexp/syntax"
	"strings"

	"github.com/google/uuid"
)

type RouteAuthRule struct {
	Path      string `json:"path"`
	Match     string `json:"match"`
	ProfileID string `json:"profileId"`
}

type AuthProfile struct {
	ID             string   `json:"id"`
	Name           string   `json:"name"`
	Usernames      []string `json:"usernames"`
	Version        int      `json:"version"`
	AppliedVersion int      `json:"appliedVersion"`
}

type AuthProfileInput struct {
	Name    string            `json:"name"`
	Users   []AuthProfileUser `json:"users"`
	Version int               `json:"version"`
}

type AuthProfileUser struct {
	Username string `json:"username"`
	Password string `json:"password,omitempty"`
}

var AuthUsername = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,63}$`)

// HAProxy checks Basic Auth for every protected HTTP request.
const AuthPasswordCost = 8

func (p AuthProfileInput) Validate() error {
	if strings.TrimSpace(p.Name) == "" || len(p.Name) > 120 || len(p.Users) < 1 || len(p.Users) > 16 {
		return errors.New("enter a profile name and 1–16 users")
	}
	seen := map[string]bool{}
	for i, user := range p.Users {
		if !AuthUsername.MatchString(user.Username) || seen[user.Username] {
			return fmt.Errorf("user %d needs a unique username with letters, numbers, dots, underscores or hyphens", i+1)
		}
		seen[user.Username] = true
		if len(user.Password) > 72 || strings.ContainsRune(user.Password, 0) {
			return fmt.Errorf("password %d must be at most 72 bytes and contain no NUL characters", i+1)
		}
	}
	return nil
}

var authRegexCharacters = regexp.MustCompile(`^[A-Za-z0-9/._~^$|()\[\]\\*+?{},:-]+$`)

func (r Route) ValidateAuthRules() error {
	if len(r.AuthRules) == 0 {
		return nil
	}
	if r.Protocol != "https" || r.TLS != "terminate" {
		return errors.New("Basic Auth requires an HTTPS route with TLS termination")
	}
	if len(r.AuthRules) > 16 {
		return errors.New("an HTTPS route supports at most 16 Basic Auth rules")
	}
	for i, rule := range r.AuthRules {
		id, err := uuid.Parse(rule.ProfileID)
		if err != nil || id.String() != rule.ProfileID {
			return fmt.Errorf("Basic Auth rule %d needs a valid profile", i+1)
		}
		if err = rule.validatePath(); err != nil {
			return fmt.Errorf("Basic Auth rule %d: %w", i+1, err)
		}
	}
	return nil
}

func (r RouteAuthRule) validatePath() error {
	if len(r.Path) > 256 {
		return errors.New("path must be at most 256 bytes")
	}
	switch r.Match {
	case "exact", "subtree":
		if !validLiteralRoutePath(r.Path, r.Match) {
			return errors.New("invalid path")
		}
	case "regex":
		_, err := r.PathRegex()
		return err
	default:
		return errors.New("select exact, subtree or regex matching")
	}
	return nil
}

func (r RouteAuthRule) PathRegex() (string, error) {
	if len(r.Path) > 256 || !strings.HasPrefix(r.Path, "^/") || !authRegexCharacters.MatchString(r.Path) || strings.Contains(r.Path, "(?") {
		return "", errors.New("regex must start with ^/ and use plain groups without inline flags")
	}
	parsed, err := syntax.Parse(r.Path, syntax.Perl)
	if err != nil {
		return "", errors.New("invalid path regex")
	}
	options, repeats := authRegexCost(parsed)
	if options > 16 || repeats > 1 {
		return "", errors.New("regex can use up to 16 alternatives and one repeated character per alternative")
	}
	// Render the tree checked above, including the simplifications made by the parser.
	return `\A(?:` + strings.ReplaceAll(parsed.String(), "'", `\x27`) + `)`, nil
}

// Bound backtracking in HAProxy's PCRE engine independently of Go's parser.
// A repetition can only apply to one character and cannot follow another one.
func authRegexCost(re *syntax.Regexp) (options, repeats int) {
	switch re.Op {
	case syntax.OpCapture:
		return authRegexCost(re.Sub[0])
	case syntax.OpAlternate, syntax.OpConcat:
		options = 1
		if re.Op == syntax.OpAlternate {
			options = 0
		}
		for _, child := range re.Sub {
			choices, count := authRegexCost(child)
			if re.Op == syntax.OpAlternate {
				options += choices
				repeats = max(repeats, count)
			} else {
				options *= choices
				repeats += count
			}
			if options > 16 || repeats > 1 {
				break
			}
		}
		return options, repeats
	case syntax.OpQuest:
		choices, count := authRegexCost(re.Sub[0])
		return choices + 1, count
	case syntax.OpStar, syntax.OpPlus, syntax.OpRepeat:
		child := re.Sub[0]
		if re.Min > 64 || re.Max > 64 || child.Op != syntax.OpCharClass && child.Op != syntax.OpAnyCharNotNL && (child.Op != syntax.OpLiteral || len(child.Rune) != 1) {
			return 1, 2
		}
		return 1, 1
	default:
		return 1, 0
	}
}
