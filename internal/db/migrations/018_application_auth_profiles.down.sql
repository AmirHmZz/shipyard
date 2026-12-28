DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM resources WHERE kind='route' AND jsonb_typeof(data->'authRules')='array' AND data->'authRules'<>'[]'::jsonb)
       OR EXISTS (SELECT 1 FROM application_auth_profiles WHERE applied_version>0) THEN
        RAISE EXCEPTION 'Remove all HTTPS Basic Auth rules and wait for proxy sync before downgrading';
    END IF;
END $$;

DROP TABLE application_auth_profiles;
