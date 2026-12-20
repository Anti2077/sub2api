-- Additive function-only migration; no account or saved-rule rewrites.
CREATE OR REPLACE FUNCTION account_matches_smart_folder(
    a_platform TEXT, a_type TEXT, a_status TEXT, a_name TEXT, a_extra JSONB,
    a_schedulable BOOLEAN, a_expires_at TIMESTAMPTZ, rules JSONB
) RETURNS BOOLEAN LANGUAGE SQL STABLE PARALLEL SAFE AS $$
WITH labels AS (
    SELECT CASE WHEN jsonb_typeof(a_extra->'account_tags')='array'
                THEN a_extra->'account_tags' ELSE '[]'::jsonb END AS tags
)
SELECT
    COALESCE(jsonb_array_length(rules->'runtime_states'),0)=0
    AND (COALESCE(jsonb_array_length(rules->'platforms'),0)=0 OR (rules->'platforms') ? a_platform)
    AND (COALESCE(jsonb_array_length(rules->'types'),0)=0 OR (rules->'types') ? a_type)
    AND (COALESCE(jsonb_array_length(rules->'statuses'),0)=0 OR (rules->'statuses') ? a_status)
    AND (COALESCE(rules->>'name','')='' OR STRPOS(LOWER(a_name),LOWER(rules->>'name'))>0)
    AND (NOT (rules ? 'schedulable') OR a_schedulable=(rules->>'schedulable')::boolean)
    AND (CASE COALESCE(rules->>'tag_state','')
        WHEN 'tagged' THEN jsonb_array_length(labels.tags)>0
        WHEN 'untagged' THEN jsonb_array_length(labels.tags)=0 ELSE TRUE END)
    AND (COALESCE(jsonb_array_length(rules->'tags'),0)=0 OR CASE WHEN rules->>'tag_match'='any'
        THEN labels.tags ?| ARRAY(SELECT jsonb_array_elements_text(rules->'tags'))
        ELSE labels.tags @> (rules->'tags') END)
    AND NOT (labels.tags ?| ARRAY(SELECT jsonb_array_elements_text(COALESCE(rules->'exclude_tags','[]'::jsonb))))
    AND (CASE COALESCE(rules->>'expiry','')
        WHEN 'expired' THEN a_expires_at <= NOW()
        WHEN 'expiring_7d' THEN a_expires_at > NOW() AND a_expires_at <= NOW()+INTERVAL '7 days'
        WHEN 'never' THEN a_expires_at IS NULL ELSE TRUE END)
FROM labels;
$$;


-- Keep the historical matcher signature for old applications. Runtime conditions
-- are evaluated by the new overload; legacy callers fail closed for new runtime
-- rules during an application rollback, rather than silently widening a folder.
CREATE OR REPLACE FUNCTION account_matches_smart_folder(
 a_platform TEXT, a_type TEXT, a_status TEXT, a_name TEXT, a_extra JSONB,
 a_schedulable BOOLEAN, a_expires_at TIMESTAMPTZ, a_auto_pause BOOLEAN,
 a_rate_limit TIMESTAMPTZ, a_overload TIMESTAMPTZ, a_cooling TIMESTAMPTZ, rules JSONB
) RETURNS BOOLEAN LANGUAGE SQL STABLE PARALLEL SAFE AS $$
SELECT account_matches_smart_folder(a_platform,a_type,a_status,a_name,a_extra,a_schedulable,a_expires_at,rules - 'runtime_states')
 AND (COALESCE(jsonb_array_length(rules->'runtime_states'),0)=0
  OR ((rules->'runtime_states') ? 'cooling' AND a_cooling>NOW())
  OR ((rules->'runtime_states') ? 'rate_limited' AND a_rate_limit>NOW())
  OR ((rules->'runtime_states') ? 'overloaded' AND a_overload>NOW())
  OR ((rules->'runtime_states') ? 'expired' AND a_auto_pause AND a_expires_at<=NOW())) IS TRUE;
$$;
