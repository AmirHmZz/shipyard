CREATE TABLE application_auth_profiles (
    id text PRIMARY KEY,
    app_id text NOT NULL REFERENCES resources(id) ON DELETE CASCADE,
    name text NOT NULL,
    usernames jsonb NOT NULL,
    password_hashes bytea NOT NULL,
    version integer NOT NULL DEFAULT 1,
    applied_version integer NOT NULL DEFAULT 0,
    applied_server_id text NOT NULL DEFAULT ''
);

CREATE INDEX application_auth_profiles_app_idx ON application_auth_profiles(app_id);
CREATE INDEX application_auth_profiles_applied_server_idx ON application_auth_profiles(applied_server_id) WHERE applied_server_id <> '';
