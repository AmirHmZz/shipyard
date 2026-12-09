DO $$ BEGIN
  IF EXISTS(SELECT FROM resources WHERE kind='ingress-address')
    OR EXISTS(SELECT FROM settings WHERE starts_with(key,'ingress:') AND value->>'mode'='active') THEN
    RAISE EXCEPTION 'per-address ingress cannot be downgraded after adoption';
  END IF;
END $$;
DELETE FROM jobs WHERE kind IN ('ingress-migration','ingress-discovery');
DELETE FROM settings WHERE starts_with(key,'ingress:');
ALTER TABLE domain_state DROP COLUMN ingress_address_id;
DROP INDEX ingress_address_unique;
