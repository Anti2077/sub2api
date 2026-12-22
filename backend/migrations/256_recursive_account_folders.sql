-- Additive helpers and fail-closed legacy matching; no saved-rule rewrites. Existing rules have inherit_parent=false by default.
-- The empty independent rule is a container (matches nothing); an empty
-- inherited rule contributes no additional restriction to its parent's scope.
CREATE OR REPLACE FUNCTION account_folder_rules_empty(r JSONB)
RETURNS BOOLEAN LANGUAGE SQL IMMUTABLE PARALLEL SAFE AS $$
 SELECT COALESCE(jsonb_array_length(r->'platforms'),0)
      + COALESCE(jsonb_array_length(r->'types'),0)
      + COALESCE(jsonb_array_length(r->'statuses'),0)
      + COALESCE(jsonb_array_length(r->'tags'),0)
      + COALESCE(jsonb_array_length(r->'exclude_tags'),0)
      + COALESCE(jsonb_array_length(r->'runtime_states'),0)=0
    AND COALESCE(r->>'name','')=''
    AND COALESCE(r->>'tag_state','')=''
    AND NOT (r ? 'schedulable')
    AND COALESCE(r->>'expiry','')='';
$$;

-- Local condition evaluator, preserved from migration 255.
-- Additive function-only migration; no account or saved-rule rewrites.
CREATE OR REPLACE FUNCTION account_matches_smart_folder_local(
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
CREATE OR REPLACE FUNCTION account_matches_smart_folder_local(
 a_platform TEXT, a_type TEXT, a_status TEXT, a_name TEXT, a_extra JSONB,
 a_schedulable BOOLEAN, a_expires_at TIMESTAMPTZ, a_auto_pause BOOLEAN,
 a_rate_limit TIMESTAMPTZ, a_overload TIMESTAMPTZ, a_cooling TIMESTAMPTZ, rules JSONB
) RETURNS BOOLEAN LANGUAGE SQL STABLE PARALLEL SAFE AS $$
SELECT account_matches_smart_folder_local(a_platform,a_type,a_status,a_name,a_extra,a_schedulable,a_expires_at,rules - 'runtime_states')
 AND (COALESCE(jsonb_array_length(rules->'runtime_states'),0)=0
  OR ((rules->'runtime_states') ? 'cooling' AND a_cooling>NOW())
  OR ((rules->'runtime_states') ? 'rate_limited' AND a_rate_limit>NOW())
  OR ((rules->'runtime_states') ? 'overloaded' AND a_overload>NOW())
  OR ((rules->'runtime_states') ? 'expired' AND a_auto_pause AND a_expires_at<=NOW())) IS TRUE;
$$;

-- Old backends cannot resolve parent identity; fail closed for new semantics.
CREATE OR REPLACE FUNCTION account_matches_smart_folder(
 a_platform TEXT,a_type TEXT,a_status TEXT,a_name TEXT,a_extra JSONB,
 a_schedulable BOOLEAN,a_expires_at TIMESTAMPTZ,rules JSONB
) RETURNS BOOLEAN LANGUAGE SQL STABLE PARALLEL SAFE AS $$
 SELECT NOT COALESCE((rules->>'inherit_parent')::boolean,FALSE)
 AND NOT account_folder_rules_empty(rules)
 AND account_matches_smart_folder_local(a_platform,a_type,a_status,a_name,a_extra,
  a_schedulable,a_expires_at,rules);
$$;
CREATE OR REPLACE FUNCTION account_matches_smart_folder(
 a_platform TEXT,a_type TEXT,a_status TEXT,a_name TEXT,a_extra JSONB,
 a_schedulable BOOLEAN,a_expires_at TIMESTAMPTZ,a_auto_pause BOOLEAN,
 a_rate_limit TIMESTAMPTZ,a_overload TIMESTAMPTZ,a_cooling TIMESTAMPTZ,rules JSONB
) RETURNS BOOLEAN LANGUAGE SQL STABLE PARALLEL SAFE AS $$
 SELECT NOT COALESCE((rules->>'inherit_parent')::boolean,FALSE)
 AND NOT account_folder_rules_empty(rules)
 AND account_matches_smart_folder_local(a_platform,a_type,a_status,a_name,a_extra,
  a_schedulable,a_expires_at,a_auto_pause,a_rate_limit,a_overload,a_cooling,rules);
$$;

-- Called by both writes and preview. Serialize topology writes before querying
-- parents, including writes outside this repository. Retain the lock for delete.
CREATE OR REPLACE FUNCTION account_folder_validate_topology(p_id BIGINT, p_parent BIGINT, p_rules JSONB)
RETURNS VOID LANGUAGE plpgsql AS $$
DECLARE
 cursor_id BIGINT := p_parent;
 visited BIGINT[] := ARRAY[p_id];
 ancestor_depth INTEGER := 1;
 subtree_depth INTEGER;
BEGIN
 IF COALESCE((p_rules->>'inherit_parent')::boolean,FALSE) AND p_parent IS NULL THEN
  RAISE EXCEPTION 'Inherited folders require a parent'
   USING ERRCODE='23514', CONSTRAINT='account_folders_inherit_parent';
 END IF;
 WHILE cursor_id IS NOT NULL LOOP
  IF cursor_id=ANY(visited) THEN
   RAISE EXCEPTION 'Cannot move a folder under itself or a descendant'
    USING ERRCODE='23514', CONSTRAINT='account_folders_cycle';
  END IF;
  visited := visited || cursor_id;
  ancestor_depth := ancestor_depth+1;
  SELECT parent_id INTO cursor_id FROM account_folders WHERE id=cursor_id;
  IF NOT FOUND THEN
   RAISE EXCEPTION 'Parent folder does not exist'
    USING ERRCODE='23503', CONSTRAINT='account_folders_parent_id_fkey';
  END IF;
 END LOOP;
 WITH RECURSIVE descendants AS (
  SELECT p_id AS id, 1 AS depth, ARRAY[p_id] AS path
  UNION ALL
  SELECT f.id,d.depth+1,d.path||f.id FROM descendants d
  JOIN account_folders f ON f.parent_id=d.id
  WHERE NOT f.id=ANY(d.path)
 ) SELECT MAX(depth) INTO subtree_depth FROM descendants;
 IF ancestor_depth+subtree_depth-1>16 THEN
  RAISE EXCEPTION 'Folders support at most 16 levels, including the moved subtree'
   USING ERRCODE='23514', CONSTRAINT='account_folders_depth';
 END IF;
END;
$$;

CREATE OR REPLACE FUNCTION account_folder_guard_topology()
RETURNS TRIGGER LANGUAGE plpgsql AS $$
BEGIN
 PERFORM pg_advisory_xact_lock(246,1);
 IF TG_OP='DELETE' THEN RETURN OLD; END IF;
 PERFORM account_folder_validate_topology(NEW.id,NEW.parent_id,NEW.rules);
 RETURN NEW;
END;
$$;
DROP TRIGGER IF EXISTS account_folders_topology_guard ON account_folders;
CREATE TRIGGER account_folders_topology_guard BEFORE INSERT OR UPDATE OR DELETE
 ON account_folders FOR EACH ROW EXECUTE FUNCTION account_folder_guard_topology();

-- Candidate replacement makes edit/move preview evaluate its whole hypothetical
-- subtree. id=0 is reserved for an unsaved node. UNION (not UNION ALL) bounds the
-- descendant closure even if preexisting corrupt data contains a cycle.
CREATE OR REPLACE FUNCTION account_folder_rule_sets(
 candidate_id BIGINT DEFAULT NULL, candidate_parent BIGINT DEFAULT NULL,
 candidate_rules JSONB DEFAULT NULL
) RETURNS TABLE(root_id BIGINT, id BIGINT, rule_chain JSONB[])
LANGUAGE SQL STABLE AS $$
 WITH RECURSIVE nodes AS MATERIALIZED (
  SELECT f.id,f.parent_id,f.rules FROM account_folders f
   WHERE candidate_rules IS NULL OR f.id<>COALESCE(candidate_id,0)
  UNION ALL SELECT COALESCE(candidate_id,0),candidate_parent,candidate_rules
   WHERE candidate_rules IS NOT NULL
 ), chains AS (
  SELECT n.id,n.parent_id,n.rules AS current_rules,ARRAY[n.id] AS path,
   CASE WHEN account_folder_rules_empty(n.rules) AND COALESCE((n.rules->>'inherit_parent')::boolean,FALSE)
    THEN ARRAY[]::JSONB[] ELSE ARRAY[n.rules] END AS rule_chain
  FROM nodes n
  UNION ALL
  SELECT c.id,p.parent_id,p.rules,c.path||p.id,c.rule_chain ||
   CASE WHEN account_folder_rules_empty(p.rules) AND COALESCE((p.rules->>'inherit_parent')::boolean,FALSE)
    THEN ARRAY[]::JSONB[] ELSE ARRAY[p.rules] END
  FROM chains c JOIN nodes p ON p.id=c.parent_id
  WHERE COALESCE((c.current_rules->>'inherit_parent')::boolean,FALSE) AND NOT p.id=ANY(c.path)
 ), effective AS (
  SELECT c.id,c.rule_chain FROM chains c
   WHERE NOT COALESCE((c.current_rules->>'inherit_parent')::boolean,FALSE) OR c.parent_id IS NULL
 ), descendants AS (
  SELECT n.id AS root_id,n.id FROM nodes n
  UNION
  SELECT d.root_id,n.id FROM descendants d JOIN nodes n ON n.parent_id=d.id
 )
 SELECT d.root_id,e.id,e.rule_chain FROM descendants d JOIN effective e ON e.id=d.id;
$$;

CREATE OR REPLACE FUNCTION account_matches_smart_folder_chain(
 a_platform TEXT,a_type TEXT,a_status TEXT,a_name TEXT,a_extra JSONB,
 a_schedulable BOOLEAN,a_expires_at TIMESTAMPTZ,a_auto_pause_on_expired BOOLEAN,
 a_rate_limit_reset_at TIMESTAMPTZ,a_overload_until TIMESTAMPTZ,
 a_temp_unschedulable_until TIMESTAMPTZ,rule_chain JSONB[]
) RETURNS BOOLEAN LANGUAGE SQL STABLE PARALLEL SAFE AS $$
 SELECT COALESCE(cardinality(rule_chain),0)>0 AND NOT EXISTS (
  SELECT 1 FROM unnest(rule_chain) AS r WHERE account_folder_rules_empty(r)
   OR NOT COALESCE(account_matches_smart_folder_local(a_platform,a_type,a_status,a_name,a_extra,
    a_schedulable,a_expires_at,a_auto_pause_on_expired,a_rate_limit_reset_at,
    a_overload_until,a_temp_unschedulable_until,r),FALSE)
 );
$$;

CREATE OR REPLACE VIEW account_folder_scope_rules AS SELECT * FROM account_folder_rule_sets();

CREATE INDEX IF NOT EXISTS account_folders_parent_id_idx ON account_folders(parent_id);
