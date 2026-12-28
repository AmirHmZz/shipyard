package db

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/bcrypt"

	"shipyard/internal/model"
)

var ErrAuthProfile = errors.New("invalid Basic Auth profile")

const authProfileColumns = "id,name,usernames,version,applied_version"

type ProxyAuthProfile struct {
	Version int
	Hashes  map[string]string
}

func (s *Store) AuthProfiles(ctx context.Context, appID string) ([]model.AuthProfile, error) {
	rows, err := s.Pool.Query(ctx, "SELECT "+authProfileColumns+" FROM application_auth_profiles WHERE app_id=$1 ORDER BY lower(name),id", appID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	profiles := []model.AuthProfile{}
	for rows.Next() {
		var profile model.AuthProfile
		if err = rows.Scan(&profile.ID, &profile.Name, &profile.Usernames, &profile.Version, &profile.AppliedVersion); err != nil {
			return nil, err
		}
		profiles = append(profiles, profile)
	}
	return profiles, rows.Err()
}

func (s *Store) SaveAuthProfile(ctx context.Context, appID, id string, input model.AuthProfileInput) (model.AuthProfile, error) {
	var profile model.AuthProfile
	if err := input.Validate(); err != nil {
		return profile, fmt.Errorf("%w: %s", ErrAuthProfile, err)
	}
	create := id == ""
	if create {
		id = uuid.NewString()
	}
	hashes := make(map[string]string, len(input.Users))
	usernames := make([]string, 0, len(input.Users))
	for _, user := range input.Users {
		usernames = append(usernames, user.Username)
		if user.Password == "" {
			continue
		}
		hash, err := bcrypt.GenerateFromPassword([]byte(user.Password), model.AuthPasswordCost)
		if err != nil {
			return profile, err
		}
		hashes[user.Username] = string(hash)
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return profile, err
	}
	defer tx.Rollback(ctx)
	if err = lockResourceTree(ctx, tx); err != nil {
		return profile, err
	}
	app, err := scanResource(tx.QueryRow(ctx, "SELECT "+resourceColumns+" FROM resources WHERE id=$1 AND kind='application'", appID))
	if err != nil {
		return profile, err
	}
	if model.IsDeleting(app) {
		return profile, ErrDeleting
	}
	spec, err := model.Decode[model.App](app)
	if err != nil {
		return profile, err
	}
	if spec.IsJob() {
		return profile, fmt.Errorf("%w: Jobs cannot have public routes", ErrAuthProfile)
	}
	if !create {
		var encrypted []byte
		var version int
		err = tx.QueryRow(ctx, "SELECT password_hashes,version FROM application_auth_profiles WHERE app_id=$1 AND id=$2", appID, id).Scan(&encrypted, &version)
		if err != nil {
			return profile, err
		}
		if version != input.Version {
			return profile, fmt.Errorf("%w: profile changed, refresh and try again", ErrConflict)
		}
		previous, err := s.openAuthProfile(id, encrypted)
		if err != nil {
			return profile, err
		}
		for _, username := range usernames {
			if hashes[username] == "" {
				hashes[username] = previous[username]
			}
		}
	}
	for _, username := range usernames {
		if hashes[username] == "" {
			return profile, fmt.Errorf("%w: enter a password for every new username", ErrAuthProfile)
		}
	}
	data, err := json.Marshal(hashes)
	if err != nil {
		return profile, err
	}
	encrypted, err := s.Vault.Seal(data, "auth-profile:"+id)
	if err != nil {
		return profile, err
	}
	name := strings.TrimSpace(input.Name)
	var row pgx.Row
	if create {
		row = tx.QueryRow(ctx, `INSERT INTO application_auth_profiles(id,app_id,name,usernames,password_hashes)
VALUES($1,$2,$3,$4,$5) RETURNING `+authProfileColumns, id, appID, name, usernames, encrypted)
	} else {
		row = tx.QueryRow(ctx, `UPDATE application_auth_profiles SET name=$3,usernames=$4,password_hashes=$5,version=version+1
WHERE id=$1 AND app_id=$2 RETURNING `+authProfileColumns, id, appID, name, usernames, encrypted)
	}
	if err = row.Scan(&profile.ID, &profile.Name, &profile.Usernames, &profile.Version, &profile.AppliedVersion); err != nil {
		return profile, err
	}
	if !create && spec.ServerID != "" {
		if _, err = tx.Exec(ctx, "INSERT INTO jobs(id,kind,resource_id) VALUES($1,'proxy',$2)", uuid.NewString(), spec.ServerID); err != nil {
			return profile, err
		}
	}
	return profile, tx.Commit(ctx)
}

func (s *Store) DeleteAuthProfile(ctx context.Context, appID, id string) error {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err = lockResourceTree(ctx, tx); err != nil {
		return err
	}
	var applied int
	if err = tx.QueryRow(ctx, "SELECT applied_version FROM application_auth_profiles WHERE app_id=$1 AND id=$2", appID, id).Scan(&applied); err != nil {
		return err
	}
	var used bool
	if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM resources
WHERE kind='route' AND parent_id=$1 AND data->'authRules' @> jsonb_build_array(jsonb_build_object('profileId',$2::text)))`, appID, id).Scan(&used); err != nil {
		return err
	}
	if applied != 0 || used {
		return fmt.Errorf("%w: remove this profile from its routes and wait for proxy sync before deleting it", ErrConflict)
	}
	if _, err = tx.Exec(ctx, "DELETE FROM application_auth_profiles WHERE app_id=$1 AND id=$2", appID, id); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func checkRouteAuthProfiles(ctx context.Context, tx pgx.Tx, appID string, route model.Route) error {
	if err := route.ValidateAuthRules(); err != nil {
		return fmt.Errorf("%w: %s", ErrAuthProfile, err)
	}
	for _, rule := range route.AuthRules {
		var exists bool
		if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM application_auth_profiles WHERE id=$1 AND app_id=$2)", rule.ProfileID, appID).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return fmt.Errorf("%w: choose a profile belonging to this application", ErrAuthProfile)
		}
	}
	return nil
}

func (s *Store) openAuthProfile(id string, encrypted []byte) (map[string]string, error) {
	data, err := s.Vault.Open(encrypted, "auth-profile:"+id)
	if err != nil {
		return nil, err
	}
	var hashes map[string]string
	err = json.Unmarshal(data, &hashes)
	return hashes, err
}

func (s *Store) ProxyAuthProfiles(ctx context.Context, appID string, ids []string) (map[string]ProxyAuthProfile, error) {
	rows, err := s.Pool.Query(ctx, "SELECT id,version,password_hashes FROM application_auth_profiles WHERE app_id=$1 AND id=ANY($2)", appID, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	profiles := map[string]ProxyAuthProfile{}
	for rows.Next() {
		var id string
		var profile ProxyAuthProfile
		var encrypted []byte
		if err = rows.Scan(&id, &profile.Version, &encrypted); err != nil {
			return nil, err
		}
		profile.Hashes, err = s.openAuthProfile(id, encrypted)
		if err != nil {
			return nil, fmt.Errorf("could not read Basic Auth profile %s: %w", id, err)
		}
		profiles[id] = profile
	}
	return profiles, rows.Err()
}

func (s *Store) RecordAppliedAuthProfiles(ctx context.Context, server string, versions map[string]int) error {
	ids, applied := make([]string, 0, len(versions)), make([]int32, 0, len(versions))
	for id, version := range versions {
		ids, applied = append(ids, id), append(applied, int32(version))
	}
	_, err := s.Pool.Exec(ctx, `WITH desired AS (SELECT * FROM unnest($2::text[],$3::int[]) AS v(id,version))
UPDATE application_auth_profiles p SET
    applied_version=COALESCE((SELECT v.version FROM desired v WHERE v.id=p.id),0),
    applied_server_id=CASE WHEN p.id=ANY($2) THEN $1 ELSE '' END
WHERE p.applied_server_id=$1 OR p.id=ANY($2)`, server, ids, applied)
	return err
}
