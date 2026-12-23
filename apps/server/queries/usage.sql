-- name: UsageTrend :many
SELECT stat_date,
       sum(call_count)::bigint AS call_count, sum(fail_count)::bigint AS fail_count,
       sum(prompt_tokens)::bigint AS prompt_tokens, sum(completion_tokens)::bigint AS completion_tokens,
       sum(total_tokens)::bigint AS total_tokens, sum(cost)::float8 AS cost
FROM usage_daily_stat
WHERE workspace_id = @workspace_id AND stat_date >= @from_date::date AND stat_date <= @to_date::date
  AND (sqlc.narg('scene_id')::bigint IS NULL OR scene_id = sqlc.narg('scene_id')::bigint)
GROUP BY stat_date
ORDER BY stat_date;

-- name: UsageRank :many
SELECT (CASE @dim::text
          WHEN 'scene' THEN scene_id WHEN 'version' THEN version_id
          WHEN 'model' THEN model_id WHEN 'clientIp' THEN 0 ELSE api_key_id END)::bigint AS key_id,
       (CASE WHEN @dim::text = 'clientIp' THEN client_ip ELSE '' END)::text AS key_text,
       sum(call_count)::bigint AS call_count, sum(fail_count)::bigint AS fail_count,
       sum(prompt_tokens)::bigint AS prompt_tokens, sum(completion_tokens)::bigint AS completion_tokens,
       sum(total_tokens)::bigint AS total_tokens, sum(cost)::float8 AS cost
FROM usage_daily_stat
WHERE workspace_id = @workspace_id AND stat_date >= @from_date::date AND stat_date <= @to_date::date
GROUP BY 1, 2
ORDER BY (CASE WHEN @sort::text = 'cost' THEN sum(cost) ELSE 0 END) DESC, total_tokens DESC, call_count DESC
LIMIT @lim;

-- name: SceneLabels :many
SELECT id, scene_code, name FROM scene WHERE workspace_id = $1 AND id = ANY($2::bigint[]);

-- name: VersionLabels :many
SELECT v.id, v.version_no, s.scene_code, s.name AS scene_name, v.remark FROM scene_version v JOIN scene s ON s.id = v.scene_id
WHERE v.workspace_id = $1 AND v.id = ANY($2::bigint[]);

-- name: ApiKeyLabels :many
SELECT id, name FROM api_key WHERE workspace_id = $1 AND id = ANY($2::bigint[]);

-- name: ModelLabels :many
SELECT m.id, m.name, p.name AS provider_name FROM model m JOIN provider p ON p.id = m.provider_id WHERE m.id = ANY($1::bigint[]);
