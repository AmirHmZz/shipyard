CREATE UNIQUE INDEX ingress_address_unique
  ON resources(parent_id, (data->>'address')) WHERE kind='ingress-address';

ALTER TABLE domain_state ADD COLUMN ingress_address_id text;

INSERT INTO settings(key,value)
SELECT 'ingress:'||id, jsonb_build_object(
  'mode','pending',
  'teams', COALESCE((SELECT jsonb_agg(id ORDER BY id) FROM resources WHERE kind='team'), '[]'::jsonb)
) FROM resources WHERE kind='server' AND data->>'deleting' IS DISTINCT FROM 'true';

INSERT INTO jobs(id,kind,resource_id,dedupe)
SELECT gen_random_uuid()::text,'ingress-migration',id,'ingress-migration:'||id
FROM resources WHERE kind='server' AND data->>'deleting' IS DISTINCT FROM 'true';
